package pipeline

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/curation"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/reattach"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// DayBoundaryAsOf returns an as_of source for Deps.AsOf: the most recent midnight in loc of c's time, Unix ms UTC
// (§10.0: as_of is the injected clock's value at the most recent day-boundary tick). It stands in for the daemon's
// tick source until MP delivers it (wake from sleep and app launch as ticks); the pipeline itself never calls it
// and never computes as_of.
func DayBoundaryAsOf(c clock.Clock, loc *time.Location) func() int64 {
	return func() int64 {
		now := c.Now().In(loc)
		y, m, d := now.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, loc).UnixMilli()
	}
}

// LocalDayBoundaryAsOf is DayBoundaryAsOf at local midnight (time.Local), the app's day boundary.
func LocalDayBoundaryAsOf(c clock.Clock) func() int64 { return DayBoundaryAsOf(c, time.Local) }

// ruleVersions is L1Context.RuleVersions: every adapter id, engine name and rule name of the catalogue with its
// version. A name two rules (or a rule and an adapter) share with different versions is refused, so a lookup is never ambiguous.
func ruleVersions(specs []engine.Spec, adapters map[string]int) (map[string]int, error) {
	out := make(map[string]int, len(adapters)+2*len(specs))
	add := func(name string, v int) error {
		if old, ok := out[name]; ok && old != v {
			return fmt.Errorf("pipeline: version name %q is both @%d and @%d", name, old, v)
		}
		out[name] = v
		return nil
	}
	maps.Copy(out, adapters)
	for i := range specs {
		for _, r := range specs[i].Rules {
			if err := add(r.Name(), r.Version()); err != nil {
				return nil, err
			}
		}
	}
	// An engine name only fills a gap: an engine and its score rule may share a name at different versions
	// (engine freshness@1, rule freshness@3), and the rule's version is the one a lookup means.
	for i := range specs {
		if _, ok := out[specs[i].Name]; !ok {
			out[specs[i].Name] = specs[i].Version
		}
	}
	return out, nil
}

// fileState and docState are what the dirty set compares of a snapshot before and after a run.
type fileState struct {
	content core.ContentOID
	status  store.FileStatus
}

type docState struct {
	path    core.RepoPath
	content core.ContentOID
}

// snapState is one snapshot's effective files and documents.
type snapState struct {
	files map[core.RepoPath]fileState
	docs  map[core.DocUID]docState
}

// capture reads the effective files and documents of key. A snapshot the index does not hold gives nil: a run
// derives it in full.
func capture(ctx context.Context, st *passes, key store.SnapshotKey) (*snapState, error) {
	s := &snapState{files: map[core.RepoPath]fileState{}, docs: map[core.DocUID]docState{}}
	for f, err := range st.overlays.EffectiveFiles(ctx, key) {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("pipeline: files of %s: %w", key.ViewID(), err)
		}
		s.files[f.Path] = fileState{content: f.Content, status: f.Status}
	}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := st.docs.SnapshotDocuments(ctx, key, page)
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("pipeline: documents of %s: %w", key.ViewID(), err)
		}
		for i := range rows {
			s.docs[rows[i].Doc] = docState{path: rows[i].Path, content: rows[i].Content}
		}
		if next == "" {
			return s, nil
		}
		page.Cursor = next
	}
}

// changed is the dirty batch between two states of one snapshot: the files and documents added, removed or
// changed (the runner adds their one-hop neighbours).
func changed(before, after *snapState) *derive.DirtySet {
	return derive.NewDirtySet(diff(before.docs, after.docs, core.DocUID.Compare), diff(before.files, after.files, core.RepoPath.Compare))
}

// diff returns the keys whose value differs between a and b, or that only one of them holds, sorted.
func diff[K comparable, V comparable](a, b map[K]V, compare func(K, K) int) []K {
	var out []K
	for _, k := range slices.SortedFunc(maps.Keys(b), compare) {
		if v, ok := a[k]; !ok || v != b[k] {
			out = append(out, k)
		}
	}
	for _, k := range slices.SortedFunc(maps.Keys(a), compare) {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	return out
}

// captureBefore records the state of the snapshots a run that is not deriving in full will visit: the named
// worktree's for a scoped job, every snapshot otherwise. The caller holds p.mu.
func (p *Pipeline) captureBefore(ctx context.Context, st *passes, j *Job, pl plan) (map[store.SnapshotKey]*snapState, error) {
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return nil, err
	}
	out := map[store.SnapshotKey]*snapState{}
	for i := range snaps {
		k := snaps[i].Key
		if pl.scoped && j.Worktree != "" && !namesWorktree(k, j.Worktree) {
			continue
		}
		s, err := capture(ctx, st, k)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out[k] = s
		}
	}
	return out, nil
}

// env is the base derive environment of one snapshot.
func (p *Pipeline) env(ctx context.Context, st *passes, key, def store.SnapshotKey) (derive.Env, error) {
	x, err := p.extractor(ctx, st, key)
	if err != nil {
		return derive.Env{}, err
	}
	env := derive.Env{
		RepoID: p.d.RepoID, Key: key, Default: def,
		L1:    engine.L1Context{SnapshotView: key.ViewID(), RuleVersions: p.versions},
		Index: st.index, Contents: st.contents, Documents: st.docs, Overlays: st.overlays, Links: st.links.Effective(),
		Graph: st.graph, Scores: st.scores, Findings: st.findings,
		Extractor: x, SymbolHistory: st.symbols, WatchHistory: st.watches, Files: p.d.Files, IndexDB: st.db, FullOverlays: p.storeAll,
	}
	if b, ok := p.d.Source.(repo.Blamer); ok {
		env.Blamer = b
	}
	if m := p.sym.indexedMatch(); m != nil {
		env.Extractor = &srcGate{Extractor: x, overlays: st.overlays, key: key, indexed: m}
	}
	return env, nil
}

// srcGate hides, from derive, the source files whose symbols no tier has indexed yet (stages.go): their content rows
// are not stored, so an engine that wrote rows about their bytes (the decisions engine writes the decisions of source
// comments with the content id) would fail on the missing row, and the run would publish nothing. They are reported
// as not available, the way an unreadable file is; the tier that indexes them derives again with them.
type srcGate struct {
	derive.Extractor
	overlays store.OverlayReader
	key      store.SnapshotKey
	indexed  func(*store.SnapshotFile) bool
}

func (g *srcGate) hidden(ctx context.Context, path core.RepoPath) bool {
	f, err := g.overlays.EffectiveFile(ctx, g.key, path)
	return err == nil && !g.indexed(&f)
}

// Output implements derive.Extractor.
func (g *srcGate) Output(ctx context.Context, oid core.ContentOID, path core.RepoPath) (adapter.Output, repo.Availability, error) {
	if g.hidden(ctx, path) {
		return adapter.Output{}, repo.BlobUnavailable, nil
	}
	return g.Extractor.Output(ctx, oid, path)
}

// Bytes implements derive.Extractor.
func (g *srcGate) Bytes(ctx context.Context, oid core.ContentOID, path core.RepoPath) ([]byte, repo.Availability, error) {
	if g.hidden(ctx, path) {
		return nil, repo.BlobUnavailable, nil
	}
	return g.Extractor.Bytes(ctx, oid, path)
}

// extractor returns the snapshot's re-extractor, one per worktree root (a worktree snapshot reads its uncommitted
// files there; the others have none), kept with the passes so its cache outlives a run.
func (p *Pipeline) extractor(ctx context.Context, st *passes, key store.SnapshotKey) (derive.Extractor, error) {
	var wt string
	switch key.Kind {
	case store.SnapshotWorktree:
		wt = key.Name
	case store.SnapshotFolder: // a plain folder's snapshot reads its files in the folder itself
		f, err := p.d.Source.Facts(ctx)
		if err != nil {
			return nil, fmt.Errorf("pipeline: facts: %w", err)
		}
		wt = f.WorktreeRoot
	case store.SnapshotBranch, store.SnapshotCommit: // no checkout of their own
	}
	if x, ok := st.extractors[wt]; ok {
		return x, nil
	}
	x, err := derive.NewExtractor(&derive.ExtractorDeps{Source: p.d.Source, Selector: p.d.Selector, Worktree: wt, Logger: p.log})
	if err != nil {
		return nil, fmt.Errorf("pipeline: extractor: %w", err)
	}
	st.extractors[wt] = x
	return x, nil
}

// deriveL1 runs the L1 engines over one target: in full when full is set or the target is new to the run's
// before-state (an overlay seeded from its base when baseCurrent says the base's L1 rows are current: seedFromBase),
// otherwise over what the run changed.
func (p *Pipeline) deriveL1(ctx context.Context, st *passes, key, def store.SnapshotKey, full, baseCurrent bool,
	before map[store.SnapshotKey]*snapState,
) error {
	env, err := p.env(ctx, st, key, def)
	if err != nil {
		return err
	}
	in := &derive.Input{Env: env, Mode: derive.Full, Layers: derive.OnlyL1, Progress: p.checkStep(engine.L1)}
	if b, ok := before[key]; ok && !full {
		after, err := capture(ctx, st, key)
		if err != nil {
			return err
		}
		if after != nil {
			in.Mode, in.Batch = derive.Dirty, changed(b, after)
		}
	} else {
		var batch *derive.DirtySet
		if baseCurrent {
			batch, err = p.seedFromBase(ctx, st, key, def)
		}
		if err != nil {
			return err
		}
		if batch != nil {
			in.Mode, in.Batch = derive.Dirty, batch
		}
	}
	rep, err := p.runner.Run(ctx, in)
	if err != nil {
		return fmt.Errorf("pipeline: derive L1 of %s: %w", key.ViewID(), err)
	}
	p.log.DebugContext(ctx, "pipeline: derive L1 done", "snapshot", key.ViewID(), "incremental", in.Mode == derive.Dirty,
		"docs_derived", rep.DocsDerived)
	p.noteFailures(ctx, key, engine.L1, &rep)
	p.count(func(c *Counters) { c.DeriveL1++ })
	return nil
}

// seedFromBase makes an overlay that is not derived incrementally from its own last state start from its base's L1
// rows instead (records/index.SeedOverlayL1, fp-40b), and returns the dirty batch that derives the rest: the files
// and documents in which the overlay differs from its base. It returns nil, and the overlay derives in full, for the
// default snapshot, a run that stores overlays in full (the reference), a base whose last L1 derive left engines
// out (its rows are not a complete derive), and a snapshot that does not overlay the default. The caller seeds only
// from a base whose rows are current (deriveL1's baseCurrent): one derived earlier in the same pass (deriveOrder puts
// it first), or one no failed run has touched since its last derive (needFull unset).
//
// A cold run, the run after a failure and a run under new engine versions seed too (fx-01): each derives the default
// in full first, under this pipeline's engines, so the seed plus the difference is invariant 7's "the overlay was
// the base, then changed", and equals a full derive of the overlay (decisions/fx-01-seed-on-full-runs.md).
func (p *Pipeline) seedFromBase(ctx context.Context, st *passes, key, def store.SnapshotKey) (*derive.DirtySet, error) {
	if p.storeAll || key == def || def.Kind == "" || p.incompleteL1(def) {
		return nil, nil
	}
	base, err := capture(ctx, st, def)
	if err != nil || base == nil {
		return nil, err
	}
	own, err := capture(ctx, st, key)
	if err != nil || own == nil {
		return nil, err
	}
	ok, err := recindex.SeedOverlayL1(ctx, st.db, p.d.RepoID.String(), key, def)
	if err != nil {
		return nil, fmt.Errorf("pipeline: seed %s from its base: %w", key.ViewID(), err)
	}
	if !ok {
		return nil, nil
	}
	return changed(base, own), nil
}

// incompleteL1 says whether key's latest L1 derive could not run every engine.
func (p *Pipeline) incompleteL1(key store.SnapshotKey) bool {
	p.incMu.Lock()
	defer p.incMu.Unlock()
	return len(p.incomplete[key.ViewID()][engine.L1]) > 0
}

// noteFailures records the engines a derive pass could not run (derive.Deps.Isolate): the run goes on and publishes
// the rest, their columns are not computed for the snapshot, and the next tier or run tries them again.
func (p *Pipeline) noteFailures(ctx context.Context, key store.SnapshotKey, layer engine.Layer, rep *derive.Report) {
	p.setIncomplete(key, layer, rep)
	if len(rep.Failed) == 0 && len(rep.Skipped) == 0 {
		return
	}
	p.notComputed = slices.Compact(slices.Sorted(slices.Values(slices.Concat(p.notComputed, rep.NotComputed))))
	names := make([]string, 0, len(rep.Failed))
	for _, f := range rep.Failed {
		names = append(names, f.Name)
	}
	p.log.WarnContext(ctx, "pipeline: engines not computed for this snapshot; published without them",
		"snapshot", key.ViewID(), "failed", names, "skipped", rep.Skipped)
	p.count(func(c *Counters) { c.EngineFailures += int64(len(rep.Failed) + len(rep.Skipped)) })
}

// setIncomplete records the engines one layer of the snapshot's derive could not run; none clears the layer.
func (p *Pipeline) setIncomplete(key store.SnapshotKey, layer engine.Layer, rep *derive.Report) {
	names := make([]string, 0, len(rep.Failed)+len(rep.Skipped))
	for _, f := range rep.Failed {
		names = append(names, f.Name)
	}
	names = append(names, rep.Skipped...)
	p.incMu.Lock()
	defer p.incMu.Unlock()
	view := key.ViewID()
	if len(names) == 0 {
		if m := p.incomplete[view]; m != nil {
			delete(m, layer)
			if len(m) == 0 {
				delete(p.incomplete, view)
			}
		}
		return
	}
	if p.incomplete == nil {
		p.incomplete = map[string]map[engine.Layer][]string{}
	}
	if p.incomplete[view] == nil {
		p.incomplete[view] = map[engine.Layer][]string{}
	}
	p.incomplete[view][layer] = names
}

// ChecksIncomplete are the snapshots whose latest derive could not run every engine, by snapshot view id
// (store.SnapshotKey.ViewID), each with the engines not computed (failed first, then those skipped because an input
// failed), L1 before L2. A snapshot is listed until a later derive of it runs them all. Safe to call during a run.
func (p *Pipeline) ChecksIncomplete() map[string][]string {
	p.incMu.Lock()
	defer p.incMu.Unlock()
	out := make(map[string][]string, len(p.incomplete))
	for view, m := range p.incomplete {
		out[view] = slices.Concat(m[engine.L1], m[engine.L2])
	}
	return out
}

// l2Frame is what every L2 pass of a run shares: the injected as_of, the ledger snapshot and reattach's ties.
type l2Frame struct {
	asOf int64
	led  *ledgerview.Snapshot
	ties []reattach.Tie
	// cur is the corrections file's entries (.plumb/curation.json), read once per run.
	cur []curation.Entry
}

// deriveL2 runs the L2 engines over one target with the run's frame.
func (p *Pipeline) deriveL2(ctx context.Context, st *passes, key, def store.SnapshotKey, f *l2Frame) error {
	env, err := p.env(ctx, st, key, def)
	if err != nil {
		return err
	}
	view := key.ViewID()
	p.setSettling(view, true)
	defer p.setSettling(view, false)
	in := &derive.Input{Env: env, Layers: derive.OnlyL2, AsOf: f.asOf, Ledger: f.led, ReattachTies: f.ties, Curation: f.cur, NotComputed: p.notComputed, Progress: p.checkStep(engine.L2),
		Publishing: func() { p.setSettling(view, false) }}
	rep, err := p.runner.Run(ctx, in)
	if err != nil {
		return fmt.Errorf("pipeline: derive L2 of %s: %w", key.ViewID(), err)
	}
	if rep.Findings.Swapped && p.d.Settled != nil {
		p.d.Settled(Settled{Snapshot: key, Added: rep.Findings.Added, Removed: rep.Findings.Removed, Changed: rep.Findings.Changed})
	}
	p.noteFailures(ctx, key, engine.L2, &rep)
	p.count(func(c *Counters) { c.DeriveL2++ })
	return nil
}

// deriveOrder puts the default snapshot (already first in targets), the active worktree's snapshot and the user's
// recent picks ahead of the rest, and says how many are such priority snapshots. The others keep their order.
func (p *Pipeline) deriveOrder(ctx context.Context, targets []store.Snapshot, def store.SnapshotKey) (out []store.Snapshot, priority int) {
	out = slices.Clone(targets)
	active, err := p.activeWorktree(ctx)
	if err != nil {
		active = ""
	}
	rank := func(s *store.Snapshot) int {
		switch {
		case s.Key == def:
			return 0
		case active != "" && s.Key.Kind == store.SnapshotWorktree && resolved(s.Key.Name) == active:
			return 1
		case p.bg.isPicked(s.Key): // the user picked it lately (ix-02): it is a priority snapshot too
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b store.Snapshot) int { return rank(&a) - rank(&b) })
	for i := range out {
		if rank(&out[i]) < 2 {
			priority = i + 1
		}
	}
	return out, priority
}

// deriveAndPublish derives the targets one snapshot at a time (L1, then L2) and publishes as each finishes, so the
// default snapshot's Today and findings are readable as soon as its own L1 and L2 are done and the other snapshots
// follow, instead of every reader waiting for the last worktree. The default snapshot goes first (the other
// snapshots' derive reads its results), then the active worktree, then the rest. withL1 false runs L2 only (the
// L2 triggers).
//
// A snapshot publishes only after its own L2 unit committed, so a publish never exposes a half-rewritten snapshot
// (the unit of rewrite is the snapshot's engine rows); the snapshots after it are not touched until they run. The
// publish of the priority snapshots is at once, the others are paced like the staged publishes (at most one per
// batchPublishEvery), so hundreds of worktrees cost a few publishes, not hundreds; the last publish always runs. A
// failure part-way leaves the earlier snapshots published (complete) and the run failed, so the next run derives in
// full (needFull).
func (p *Pipeline) deriveAndPublish(ctx context.Context, st *passes, targets []store.Snapshot, def store.SnapshotKey, full bool,
	before map[store.SnapshotKey]*snapState, withL1 bool,
) error {
	if p.catalogueErr != nil {
		return fmt.Errorf("pipeline: derive: %w", p.catalogueErr)
	}
	p.notComputed = nil
	order, priority := p.deriveOrder(ctx, targets, def)
	others := true
	if p.d.Background {
		order, priority = p.deferBackground(order, priority, full)
		// the others stage is the background's (DeriveBackground reports it): a full run derives none of them
		others = !full
	}
	return p.deriveSnapshots(ctx, st, order, priority, def, full, before, withL1, others)
}

// deferBackground is the part of a run's derive order the run derives itself when Deps.Background is set: a full
// run derives the priority snapshots and queues the rest for DeriveBackground (replacing the queue: they all need a
// full derive now); any other run leaves the queued snapshots to it (their derive is a full one, so no dirty set of
// this run is lost) and derives the rest as before.
func (p *Pipeline) deferBackground(order []store.Snapshot, priority int, full bool) ([]store.Snapshot, int) {
	if full {
		later := make([]store.SnapshotKey, 0, len(order)-priority)
		for i := range order[priority:] {
			later = append(later, order[priority+i].Key)
		}
		p.bg.set(later)
		return order[:priority], priority
	}
	out := order[:0:0]
	n := 0
	for i := range order {
		if p.bg.isPending(order[i].Key) {
			continue
		}
		if i < priority {
			n++
		}
		out = append(out, order[i])
	}
	return out, n
}

// deriveSnapshots derives order one snapshot at a time and publishes as each finishes (see deriveAndPublish); the
// first priority snapshots publish at once.
func (p *Pipeline) deriveSnapshots(ctx context.Context, st *passes, order []store.Snapshot, priority int, def store.SnapshotKey, full bool,
	before map[store.SnapshotKey]*snapState, withL1, others bool,
) error {
	var frame *l2Frame
	// start is reattach and the L2 frame; it runs once, after the first snapshot's L1 (L2 runs it whenever L2
	// does, cheap and idempotent, so L2 sees the same ties as in a cold run).
	start := func() error {
		res, err := p.reattach(ctx, st, p.d.Clock.Now())
		if err != nil {
			return err
		}
		led, err := p.snapshots.Snapshot(ctx, p.d.RepoID)
		if err != nil {
			return fmt.Errorf("pipeline: ledger snapshot: %w", err)
		}
		// The shared .plumb/annotations.json is an input too; the ledger wins on conflict (§9.5).
		led = annotations.WithFile(ctx, p.d.Source, led, p.log)
		frame = &l2Frame{asOf: p.d.AsOf(), led: led, ties: res.Ties, cur: p.readCuration(ctx)}
		return nil
	}
	// The activity stages (activity.go): checking is the default snapshot, whose findings a reader sees first; others
	// are the rest (the active worktree and the other branches), counted as each one finishes. Only the reporting
	// is here; the order and the publishes are the run's own.
	show, label := p.deriveStages, SnapshotLabel(def)
	rest := max(len(order)-1, 0)
	checkingDone := false
	// baseDone: the default's L1 ran in this pass, so an overlay after it may seed from its rows even when the last
	// run failed (needFull); a pass without it (a background derive) trusts them only when no run failed since.
	baseDone := false
	l1n, l2n := p.checkCounts()
	if !withL1 {
		l1n = 0
	}
	if show {
		p.stage(Stage{ID: StageChecking, Status: StageRunning, Subject: label, Total: int64(l1n + l2n)})
		p.checkCB = nil
		defer func() { p.checkCB = nil }()
	}
	// finishFirst ends the checking stage and tells the findings of the first snapshot are readable: they are, once
	// it has published, so the two never disagree.
	finishFirst := func() {
		if !show || checkingDone || len(order) == 0 {
			return
		}
		checkingDone = true
		p.stage(Stage{ID: StageChecking, Status: StageDone, Subject: label, Done: int64(l1n + l2n), Total: int64(l1n + l2n)})
		p.note(Note{Kind: NotePublished, Subject: label})
	}
	last := time.Now()
	for i := range order {
		key := order[i].Key
		// What one snapshot's L1 could not compute is that snapshot's only: the next snapshot derives over its own
		// files and must not skip engines for another snapshot's failure (b2-36).
		p.notComputed = nil
		if show {
			p.report(PhaseDerive, int64(i)*deriveUnit, int64(len(order))*deriveUnit) // the bar counts the snapshots derived, a part of a snapshot at a time
			p.checkCB = func(layer engine.Layer, done, _ int) {
				d := done
				if layer == engine.L2 {
					d += l1n
				}
				if i == 0 {
					p.stage(Stage{ID: StageChecking, Status: StageRunning, Subject: label, Done: int64(d), Total: int64(l1n + l2n)})
				}
				// The bar moves with the checks of this snapshot, not only when the whole snapshot is done: it sat at
				// "0 of 2" for minutes while the first snapshot's 41 checks ran.
				if n := l1n + l2n; n > 0 {
					p.report(PhaseDerive, int64(i)*deriveUnit+int64(min(d, n))*deriveUnit/int64(n), int64(len(order))*deriveUnit)
				}
			}
			if i > 0 && others {
				p.stage(Stage{ID: StageOthers, Status: StageRunning, Done: int64(i - 1), Total: int64(rest), Count: int64(rest), Current: SnapshotLabel(key)})
			}
		}
		if withL1 {
			if err := p.deriveL1(ctx, st, key, def, full, baseDone || !p.needFull, before); err != nil {
				return err
			}
			baseDone = baseDone || key == def
		}
		if frame == nil {
			if err := start(); err != nil {
				return err
			}
		}
		if err := p.deriveL2(ctx, st, key, def, frame); err != nil {
			return err
		}
		if i < len(order)-1 && (i < priority || time.Since(last) >= batchPublishEvery) {
			if err := p.publish(ctx, st); err != nil {
				return err
			}
			last = time.Now()
			if i < priority {
				p.log.InfoContext(ctx, "pipeline: snapshot published", "snapshot", key.ViewID(),
					"not_computed", len(p.ChecksIncomplete()[key.ViewID()]))
			}
			if i == 0 {
				finishFirst()
			}
		}
		if show && others && i > 0 && rest > 0 {
			p.stage(Stage{ID: StageOthers, Status: StageRunning, Done: int64(i), Total: int64(rest), Count: int64(rest)})
		}
	}
	if frame == nil { // no targets: reattach still runs
		if err := start(); err != nil {
			return err
		}
	}
	if err := p.publish(ctx, st); err != nil {
		return err
	}
	if show {
		finishFirst()
		if !checkingDone { // no targets at all
			p.stage(Stage{ID: StageChecking, Status: StageDone, Subject: label})
		}
		if rest > 0 && others {
			p.stage(Stage{ID: StageOthers, Status: StageDone, Done: int64(rest), Total: int64(rest), Count: int64(rest)})
		}
		p.report(PhaseDerive, int64(len(order))*deriveUnit, int64(len(order))*deriveUnit)
	}
	return nil
}

// checkCounts are the checks (engines) of the first and second pass, for the checking stage's "6 of 14".
func (p *Pipeline) checkCounts() (l1, l2 int) {
	if p.runner == nil {
		return 0, 0
	}
	for _, s := range p.runner.Specs() {
		if s.Layer == engine.L1 {
			l1++
		} else {
			l2++
		}
	}
	return l1, l2
}

// publish bumps the repository's generation (§8.6 S7). It runs when a snapshot's derive is done (deriveAndPublish) or a stage of a progressive run is complete.
func (p *Pipeline) publish(ctx context.Context, st *passes) error {
	if err := st.index.Update(ctx, func(tx store.IndexTx) error { return tx.BumpGeneration() }); err != nil {
		return fmt.Errorf("pipeline: publish: %w", err)
	}
	p.count(func(c *Counters) { c.Publishes++ })
	return nil
}

// DeriveL2 re-runs re-attachment, the L2 engines over every snapshot and the publish, for the triggers that change
// L2 without a repository change: a committed ledger write and a day-boundary tick (§10.0; the daemon calls it, MP
// wires the triggers). When this pipeline has not published since it was created, or its last run failed, the L1
// state is not known to be complete, so it runs a cold (deep) job instead.
func (p *Pipeline) DeriveL2(ctx context.Context) error {
	p.mu.Lock()
	if p.needFull {
		p.mu.Unlock()
		p.log.InfoContext(ctx, "pipeline: L2 trigger before a complete run; running a cold job instead")
		return p.Cold(ctx)
	}
	defer p.mu.Unlock()
	err := p.l2Only(ctx)
	p.count(func(c *Counters) {
		if err != nil {
			c.Failed++
		} else {
			c.Runs++
		}
	})
	if err != nil {
		p.needFull = true
	}
	return err
}

func (p *Pipeline) l2Only(ctx context.Context) error {
	st, err := p.passes(ctx)
	if err != nil {
		return err
	}
	snaps, err := listSnapshots(ctx, st.index)
	if err != nil {
		return err
	}
	def := defaultOf(snaps)
	var defKey store.SnapshotKey
	if def != nil {
		defKey = def.Key
	}
	targets := p.targets(snaps, def, &Job{}, plan{})
	p.deriveStages = false // an L2 refresh is not a new index run: it shows no stages
	return p.deriveAndPublish(ctx, st, targets, defKey, false, nil, false)
}

// Generation returns the repository's stored generation: the number of publishes.
func (p *Pipeline) Generation(ctx context.Context) (int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st, err := p.passes(ctx)
	if err != nil {
		return 0, err
	}
	rec, err := st.index.Repository(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("pipeline: repository row: %w", err)
	}
	return rec.Generation, nil
}

// checkStep is derive.Input.Progress for one pass of a snapshot: it feeds the run's checkCB (set by deriveAndPublish
// while it reports stages), or nothing.
func (p *Pipeline) checkStep(layer engine.Layer) func(done, total int) {
	if p.checkCB == nil {
		return nil
	}
	cb := p.checkCB
	return func(done, total int) { cb(layer, done, total) }
}

// DocsDerived is how many documents the L1 passes derived, by snapshot view id (store.SnapshotKey.ViewID), since the
// pipeline was made: an incremental overlay counts its difference from its base and their neighbours, a full derive
// every document (fp-40b; the benchmark's measure of derive work).
func (p *Pipeline) DocsDerived() map[string]int64 { return p.runner.DocsDerived() }

// deriveUnit scales the derive phase's counts so a snapshot can be part done. The numbers only place a progress bar;
// the app does not show them (they are parts of the check, not files).
const deriveUnit = 1000

// readCuration reads the corrections file (.plumb/curation.json) of the main worktree: the matching engines apply
// it over their guesses (ac-06). A file that is missing, unreadable or not valid gives no corrections, so Plumb falls
// back to its own guesses and says why in the log.
func (p *Pipeline) readCuration(ctx context.Context) []curation.Entry {
	data, ok, err := curation.Read(ctx, p.d.Source)
	if err != nil {
		p.log.WarnContext(ctx, "curation: corrections file not read; using Plumb's own guesses", "path", curation.Path, "err", err)
		return nil
	}
	if !ok {
		return nil
	}
	f, err := curation.Parse(data)
	if err != nil {
		p.log.WarnContext(ctx, "curation: corrections file not used", "path", curation.Path, "err", err)
		return nil
	}
	if f.Skipped > 0 {
		p.log.WarnContext(ctx, "curation: corrections left out (not valid)", "path", curation.Path, "skipped", f.Skipped)
	}
	return f.Entries
}
