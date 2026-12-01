package daemon

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/indexer/pathfilter"
	"plumb.app/backend/internal/indexer/snapshots"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	svcsettings "plumb.app/backend/internal/service/settings"
	"plumb.app/backend/internal/store"
)

// The service settings (design/plans/daemon-settings.md, seam 32). The daemon owns them: the service scope's user
// layer is <data>/settings.json, a repository's is its ledger row (the home of its other per-repository settings,
// next to watching paused), the environment and -setting flags come from Config, and <data>/policy.json is the
// reserved organisation policy layer, which Plumb never writes. Resolved repository values are cached on each
// RepoRuntime, where the indexer reads them at the start of every run (snapshots.Policy, pathfilter).

var _ svcsettings.Host = (*Daemon)(nil)

// ErrNeverIndexed means scopes.index asked for a snapshot the repository's settings say is never indexed.
var ErrNeverIndexed = errors.New("daemon: the repository's settings say this is never indexed")

// serviceFile is settings.json's shape.
type serviceFile struct {
	Version int            `json:"version"`
	Service map[string]any `json:"service"`
}

// policyFile is policy.json's shape: values per scope; each locks its key.
type policyFile struct {
	Service map[string]any `json:"service"`
	Repo    map[string]any `json:"repo"`
}

// settingsState is the daemon's part of the settings: the serialised updates and the periodic check.
type settingsState struct {
	mu sync.Mutex // serialises updates (read, plan, write, apply)
	// access caches each repository's agents.access value (repo id -> string); an update of that repository drops it.
	access sync.Map
	wake   chan struct{} // the periodic check re-reads its interval
	stop   chan struct{}
	done   chan struct{}
}

func (d *Daemon) readServiceUser() (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(d.dataDir, datadir.SettingsName))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("daemon: read settings: %w", err)
	}
	var f serviceFile
	if err := json.Unmarshal(b, &f); err != nil {
		d.log.Warn("daemon: settings.json is not valid; using the defaults", "error", err)
		return map[string]any{}, nil
	}
	return cs.Normalise(f.Service), nil
}

func (d *Daemon) readPolicy(scope cs.Scope) map[string]any {
	b, err := os.ReadFile(filepath.Join(d.dataDir, datadir.PolicyName))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			d.log.Warn("daemon: policy.json unreadable; no policy applied", "error", err)
		}
		return nil
	}
	var f policyFile
	if err := json.Unmarshal(b, &f); err != nil {
		d.log.Warn("daemon: policy.json is not valid; no policy applied", "error", err)
		return nil
	}
	if scope == cs.ScopeService {
		return cs.Normalise(f.Service)
	}
	return cs.Normalise(f.Repo)
}

func (d *Daemon) readRepoUser(ctx context.Context, id string) (map[string]any, error) {
	rid, err := ids.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", kit.ErrRepoMissing, id)
	}
	rs, err := d.judg.RepositorySettings(ctx, rid)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("%w: %s", kit.ErrRepoMissing, id)
	}
	if err != nil {
		return nil, err
	}
	if len(rs.Values) == 0 {
		return map[string]any{}, nil
	}
	var m map[string]any
	if err := json.Unmarshal(rs.Values, &m); err != nil {
		d.log.Warn("daemon: stored repository settings are not valid; using the defaults", "repo", id, "error", err)
		return map[string]any{}, nil
	}
	return cs.Normalise(m), nil
}

// layers are the layers of scope above the user's: environment, flags, policy.
func (d *Daemon) upperLayers(scope cs.Scope) []cs.Layer {
	environ := os.Environ
	if d.cfg.Environ != nil {
		environ = d.cfg.Environ
	}
	env, err := cs.EnvLayer(scope, environ())
	if err != nil {
		d.log.Warn("daemon: environment settings ignored", "error", err)
	}
	flags, err := cs.FlagLayer(scope, d.cfg.SettingFlags)
	if err != nil {
		d.log.Warn("daemon: -setting flags ignored", "error", err)
	}
	return []cs.Layer{env, flags, {Source: cs.SourcePolicy, Values: d.readPolicy(scope)}}
}

func (d *Daemon) view(scope cs.Scope, repoID string, user map[string]any) cs.View {
	layers := append([]cs.Layer{{Source: cs.SourceUser, Values: user}}, d.upperLayers(scope)...)
	v := cs.View{Scope: scope, RepoID: repoID, Revision: cs.Revision(user), Values: cs.Resolve(scope, layers...)}
	if scope == cs.ScopeService {
		v.IndexLocation = d.dataDir
	}
	return v
}

func (d *Daemon) readUser(ctx context.Context, scope cs.Scope, repoID string) (map[string]any, error) {
	if scope == cs.ScopeService {
		return d.readServiceUser()
	}
	return d.readRepoUser(ctx, repoID)
}

// Settings implements svcsettings.Host.
func (d *Daemon) Settings(ctx context.Context, scope cs.Scope, repoID string) (cs.View, error) {
	user, err := d.readUser(ctx, scope, repoID)
	if err != nil {
		return cs.View{}, err
	}
	return d.view(scope, repoID, user), nil
}

// UpdateSettings implements svcsettings.Host: plan, store, apply, start the re-index, publish.
func (d *Daemon) UpdateSettings(ctx context.Context, scope cs.Scope, repoID string, changes []cs.Change, ifRevision string) (cs.Outcome, error) {
	d.settings.mu.Lock()
	defer d.settings.mu.Unlock()
	user, err := d.readUser(ctx, scope, repoID)
	if err != nil {
		return cs.Outcome{}, err
	}
	before := d.view(scope, repoID, user)
	next, err := cs.Plan(scope, user, before.Values, changes, ifRevision)
	if err != nil {
		return cs.Outcome{}, err
	}
	b, err := json.Marshal(next, json.Deterministic(true))
	if err != nil {
		return cs.Outcome{}, err
	}
	if scope == cs.ScopeService {
		out, err := json.Marshal(serviceFile{Version: 1, Service: next}, json.Deterministic(true))
		if err != nil {
			return cs.Outcome{}, err
		}
		if err := datadir.WriteSettings(d.dataDir, out); err != nil {
			return cs.Outcome{}, err
		}
	} else {
		rid, _ := ids.Parse(repoID) // readRepoUser parsed it
		if err := d.judg.UpdateJudgments(ctx, actor.LocalOwner(), func(tx store.JudgmentTx) error {
			return tx.SetRepositorySettings(rid, b)
		}); err != nil {
			return cs.Outcome{}, fmt.Errorf("daemon: store repository settings: %w", err)
		}
	}
	after := d.view(scope, repoID, next)
	o := cs.Outcome{View: after}
	o.Changed, o.Reindex = cs.Diff(before.Values, after.Values)
	if scope == cs.ScopeService {
		d.applyService(after.Values)
	} else if rt := d.runtimeOf(repoID); rt != nil {
		rt.applySettings(cs.Map(after.Values))
		if len(o.Reindex) > 0 {
			o.JobID, err = rt.reindexFor(ctx, o.Reindex)
			switch {
			case errors.Is(err, ErrQueueFull):
				// The change is stored; its re-index runs as soon as the queue has room, never dropped.
				d.log.InfoContext(ctx, "daemon: re-index after a settings change waits for the queue", "repo", repoID)
				rt.reindexWhenRoom(o.Reindex)
			case err != nil:
				d.log.WarnContext(ctx, "daemon: re-index after a settings change not started", "repo", repoID, "error", err)
			}
		}
	}
	if scope != cs.ScopeService {
		d.settings.access.Delete(repoID)
	}
	d.events.Publish(ctx, kit.Event{
		Topic: gen.TopicSettingsChanged, Key: svcsettings.TopicKey, Kind: gen.EventKindSettingsUpdatedV1,
		Data: svcsettings.View(&after, d.clk.Now()),
	})
	return o, nil
}

func (d *Daemon) runtimeOf(repoID string) *RepoRuntime {
	rid, err := ids.Parse(repoID)
	if err != nil {
		return nil
	}
	return d.Runtime(rid)
}

// applyService applies the service scope's values live: AI on or off, the log level and the periodic check's
// interval.
func (d *Daemon) applyService(vs []cs.Value) {
	m := cs.Map(vs)
	d.applyAISettings(m)
	if d.cfg.LogLevel != nil {
		d.cfg.LogLevel.Set(logLevel(cs.String(m, cs.ServiceLogLevel)))
	}
	select {
	case d.settings.wake <- struct{}{}:
	default:
	}
}

func logLevel(s string) slog.Level {
	switch s {
	case cs.LogDebug:
		return slog.LevelDebug
	case cs.LogWarn:
		return slog.LevelWarn
	case cs.LogError:
		return slog.LevelError
	}
	return slog.LevelInfo
}

// startSettings applies the stored service settings and starts the periodic check (every check interval, a fast
// reconcile of each repository whose watching is not paused: the safety net under live updates, §10.1).
func (d *Daemon) startSettings(ctx context.Context) {
	d.settings.wake = make(chan struct{}, 1)
	d.settings.stop = make(chan struct{})
	d.settings.done = make(chan struct{})
	v, err := d.Settings(ctx, cs.ScopeService, "")
	if err != nil {
		d.log.WarnContext(ctx, "daemon: service settings unreadable; using the defaults", "error", err)
		v = d.view(cs.ScopeService, "", nil)
	}
	d.applyService(v.Values)
	go d.periodic()
}

func (d *Daemon) interval() time.Duration {
	v, err := d.Settings(context.Background(), cs.ScopeService, "")
	if err != nil {
		return change.FastReconcileEvery
	}
	if n := cs.Int(cs.Map(v.Values), cs.ServiceCheckInterval); n > 0 {
		return time.Duration(n) * time.Minute
	}
	return change.FastReconcileEvery
}

func (d *Daemon) periodic() {
	defer close(d.settings.done)
	t := time.NewTimer(d.interval())
	defer t.Stop()
	for {
		select {
		case <-d.settings.stop:
			return
		case <-d.settings.wake:
			t.Reset(d.interval())
		case <-t.C:
			d.mu.Lock()
			rts := make([]*RepoRuntime, 0, len(d.repos))
			for _, rt := range d.repos {
				rts = append(rts, rt)
			}
			d.mu.Unlock()
			for _, rt := range rts {
				rt.mu.Lock()
				busy := rt.pending > 0
				rt.mu.Unlock()
				if busy || rt.Status().State == kit.StatePaused {
					continue
				}
				if _, err := rt.Enqueue(context.Background(), change.Job{Kind: change.Fast, Lane: change.P2, Periodic: true}, nil); err != nil {
					d.log.Debug("daemon: periodic check not queued", "repo", rt.id.String(), "error", err)
				}
			}
			t.Reset(d.interval())
		}
	}
}

func (d *Daemon) stopSettings() {
	if d.settings.stop == nil {
		return
	}
	close(d.settings.stop)
	<-d.settings.done
}

// IndexScope implements svcsettings.Host: the pick is kept for this run of the daemon and a P1 job brings the
// snapshot in (decisions/b2-31-service-settings.md).
func (d *Daemon) IndexScope(ctx context.Context, repoID string, key store.SnapshotKey) (string, error) {
	rt, err := d.liveRuntime(ctx, repoID)
	if err != nil {
		return "", err
	}
	if !snapshots.PolicyFrom(rt.values()).OnDemand {
		return "", gen.NewApplicationError(gen.PlumbCodeForbidden, "error.settings.never_indexed",
			"this repository's settings say branches and worktrees like this one are never indexed", false, nil)
	}
	rt.pick(key)
	return rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P1}, nil)
}

// CheckNow implements svcsettings.Host: a fast reconcile of the whole repository.
func (d *Daemon) CheckNow(ctx context.Context, repoID string) (string, error) {
	rt, err := d.liveRuntime(ctx, repoID)
	if err != nil {
		return "", err
	}
	return rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P1}, nil)
}

func (d *Daemon) liveRuntime(ctx context.Context, repoID string) (*RepoRuntime, error) {
	if _, err := d.Repo(ctx, repoID); err != nil {
		return nil, err
	}
	rt := d.runtimeOf(repoID)
	if rt == nil {
		return nil, fmt.Errorf("%w: %s", kit.ErrRepoMissing, repoID)
	}
	return rt, nil
}

// RemoveRepo implements svcsettings.Host: the runtime stops, the ledger row goes (with its settings and watching
// state) and Repos/<id>/ is deleted. Judgments stay in the ledger (they are the user's), and the ledger keeps a
// tombstone of the row, so re-adding the same folder (or the folder moved, found by its locator) gives back this id
// and re-attaches them (registry.Add, an-05); the folder is never touched.
func (d *Daemon) RemoveRepo(ctx context.Context, repoID string) (int64, error) {
	rt, err := d.liveRuntime(ctx, repoID)
	if err != nil {
		return 0, err
	}
	d.mu.Lock()
	delete(d.repos, rt.id)
	d.mu.Unlock()
	if err := rt.close(); err != nil {
		d.log.WarnContext(ctx, "daemon: repository runtime did not close cleanly", "repo", repoID, "error", err)
	}
	if err := d.reg.Remove(ctx, actor.LocalOwner(), rt.id); err != nil {
		return 0, err
	}
	n, err := d.files.RemoveIndex(rt.id)
	if err != nil {
		return n, err
	}
	d.log.InfoContext(ctx, "daemon: repository removed; its index deleted", "repo", repoID, "bytes", n)
	return n, nil
}

// values are the repository's resolved settings (core/settings), as the indexer reads them.
func (rt *RepoRuntime) values() map[string]any {
	rt.setMu.Lock()
	defer rt.setMu.Unlock()
	if rt.setValues == nil {
		return cs.Map(cs.Resolve(cs.ScopeRepo))
	}
	return rt.setValues
}

func (rt *RepoRuntime) applySettings(m map[string]any) {
	rt.setMu.Lock()
	rt.setValues = m
	rt.setMu.Unlock()
}

func (rt *RepoRuntime) loadSettings(ctx context.Context) {
	v, err := rt.d.Settings(ctx, cs.ScopeRepo, rt.id.String())
	if err != nil {
		rt.log.WarnContext(ctx, "daemon: repository settings unreadable; using the defaults", "error", err)
		return
	}
	rt.applySettings(cs.Map(v.Values))
}

func (rt *RepoRuntime) pick(key store.SnapshotKey) {
	rt.setMu.Lock()
	defer rt.setMu.Unlock()
	if !slices.Contains(rt.picks, key) {
		rt.picks = append(rt.picks, key)
	}
}

// policy is the snapshot policy the pipeline asks for at every run.
func (rt *RepoRuntime) policy(context.Context) *snapshots.Policy {
	p := snapshots.PolicyFrom(rt.values())
	rt.setMu.Lock()
	p.Picks = slices.Clone(rt.picks)
	rt.setMu.Unlock()
	return p
}

// filter is the file filter the pipeline asks for at every run, over the main worktree's .plumbignore files.
func (rt *RepoRuntime) filter() *pathfilter.Filter {
	return pathfilter.New(rt.Record().RootPath, pathfilter.RulesFrom(rt.values()))
}

// reindexFor starts the index work a settings change needs: files settings change what every snapshot holds, so
// the repository is reconciled deeply; snapshot policy settings only change which snapshots exist, which a fast
// whole-repository run settles.
// reindexWhenRoom runs the re-index for keys once the queue has room. Changes made while one is waiting join it,
// so several quick changes cost one re-index. It gives up only when the runtime closes (the next start re-reads
// the settings and indexes with them).
func (rt *RepoRuntime) reindexWhenRoom(keys []string) {
	rt.mu.Lock()
	waiting := rt.reindexWait != nil
	if !waiting {
		rt.reindexWait = map[string]bool{}
	}
	for _, k := range keys {
		rt.reindexWait[k] = true
	}
	rt.mu.Unlock()
	if waiting {
		return
	}
	go func() {
		for {
			rt.mu.Lock()
			changed := rt.changed // taken before trying, so a job finishing in between still wakes us
			pending := make([]string, 0, len(rt.reindexWait))
			for k := range rt.reindexWait {
				pending = append(pending, k)
			}
			rt.mu.Unlock()
			slices.Sort(pending)
			_, err := rt.reindexFor(rt.ctx, pending)
			if !errors.Is(err, ErrQueueFull) {
				if err != nil && !errors.Is(err, ErrClosed) {
					rt.log.WarnContext(rt.ctx, "daemon: re-index after a settings change not started", "error", err)
				}
				rt.mu.Lock()
				for _, k := range pending {
					delete(rt.reindexWait, k)
				}
				more := len(rt.reindexWait) > 0 && err == nil // a change that came in meanwhile gets its own run
				if !more {
					rt.reindexWait = nil
				}
				rt.mu.Unlock()
				if !more {
					return
				}
				continue
			}
			select {
			case <-changed:
			case <-rt.ctx.Done():
				return
			}
		}
	}()
}

func (rt *RepoRuntime) reindexFor(ctx context.Context, keys []string) (string, error) {
	for _, k := range keys {
		if k == cs.FilesSkipFolders || k == cs.FilesMaxKnowledge || k == cs.FilesMaxSource {
			return rt.Reconcile(ctx)
		}
	}
	return rt.Enqueue(ctx, change.Job{Kind: change.Fast, Lane: change.P2}, nil)
}
