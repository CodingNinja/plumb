package settings

import (
	"context"
	"fmt"
	"strings"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Host is what the runtime serves for these ops (the daemon implements it; kit.Runtime stays as it is). A runtime
// without it answers unavailable.
type Host interface {
	// Settings resolves the service's settings (repoID "") or one repository's.
	Settings(ctx context.Context, scope cs.Scope, repoID string) (cs.View, error)
	// UpdateSettings validates, stores and applies changes, starts the re-index they need and publishes
	// settings.changed.
	UpdateSettings(ctx context.Context, scope cs.Scope, repoID string, changes []cs.Change, ifRevision string) (cs.Outcome, error)
	// IndexScope indexes one branch or worktree snapshot the settings leave out, at once.
	IndexScope(ctx context.Context, repoID string, key store.SnapshotKey) (jobID string, err error)
	// RemoveRepo unregisters the repository and deletes Plumb's data for it (never the folder).
	RemoveRepo(ctx context.Context, repoID string) (deletedBytes int64, err error)
	// CheckNow queues a fast reconcile (Check for changes now).
	CheckNow(ctx context.Context, repoID string) (jobID string, err error)
}

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodSettingsSchema, schemaOp),
		op(gen.MethodSettingsGet, getOp),
		op(gen.MethodSettingsUpdate, updateOp),
		op(gen.MethodScopesIndex, indexOp),
		op(gen.MethodReposRemove, removeOp),
		func() kit.Contribution {
			return kit.Topic{Pack: kit.CorePack, Version: version, Topic: gen.TopicSettingsChanged, Source: changedTopic}
		},
	}
}

func host(rt kit.Runtime) (Host, error) {
	h, ok := kit.As[Host](rt)
	if !ok {
		return nil, gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.unavailable", "settings are not served here", false, nil)
	}
	return h, nil
}

func schemaOp(_ context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SettingsSchemaParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	return SchemaResult(call.Runtime.Clock().Now()), nil
}

func target(scope gen.SettingScope, repoID string) (cs.Scope, error) {
	switch {
	case scope == gen.SettingScopeRepo && repoID == "":
		return "", invalid("repo_id", "scope repo needs repo_id")
	case scope == gen.SettingScopeService && repoID != "":
		return "", invalid("repo_id", "scope service takes no repo_id")
	}
	return cs.Scope(scope), nil
}

func invalid(path, msg string) error {
	return &gen.RPCError{
		Code: int64(gen.ErrorCodeInvalidParams), Message: msg,
		Data: &gen.ErrorData{PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "error.settings.invalid", Details: map[string]string{"path": path}},
	}
}

func getOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SettingsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	scope, err := target(p.Scope, p.RepoID)
	if err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	v, err := h.Settings(ctx, scope, p.RepoID)
	if err != nil {
		return nil, MapError(err)
	}
	return View(&v, call.Runtime.Clock().Now()), nil
}

func updateOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SettingsUpdateParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	scope, err := target(p.Scope, p.RepoID)
	if err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	out, err := h.UpdateSettings(ctx, scope, p.RepoID, Changes(p.Changes), p.IfRevision)
	if err != nil {
		return nil, MapError(err)
	}
	res := &gen.SettingsUpdateResult{Settings: *View(&out.View, call.Runtime.Clock().Now()), Reindex: out.Reindex, JobID: out.JobID}
	if res.Reindex == nil {
		res.Reindex = []string{}
	}
	return res, nil
}

// SnapshotKey is the snapshot a branch or worktree scope names, as scopes.list lists it.
func SnapshotKey(sc *gen.Scope) (store.SnapshotKey, error) {
	switch sc.Kind {
	case gen.ScopeKindBranch:
		if sc.Name == "" {
			return store.SnapshotKey{}, invalid("scope.name", "a branch scope needs its name")
		}
		name := sc.Name
		if !strings.HasPrefix(name, "refs/") {
			name = "refs/heads/" + name
		}
		return store.SnapshotKey{Kind: store.SnapshotBranch, Name: name}, nil
	case gen.ScopeKindWorktree:
		if sc.Name == "" {
			return store.SnapshotKey{}, invalid("scope.name", "a worktree scope needs its path")
		}
		return store.SnapshotKey{Kind: store.SnapshotWorktree, Name: sc.Name}, nil
	}
	return store.SnapshotKey{}, invalid("scope.kind", fmt.Sprintf("scope kind %s is always indexed", sc.Kind))
}

func indexOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ScopesIndexParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	key, err := SnapshotKey(&p.Scope)
	if err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	job, err := h.IndexScope(ctx, p.Scope.RepoID, key)
	if err != nil {
		return nil, MapError(err)
	}
	return &gen.ScopeIndexResult{JobID: job}, nil
}

func removeOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ReposRemoveParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	h, err := host(call.Runtime)
	if err != nil {
		return nil, err
	}
	n, err := h.RemoveRepo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Runtime.Events().Publish(ctx, kit.Event{
		Topic: gen.TopicRepos, Key: p.RepoID, Kind: gen.EventKindRepoRemovedV1, Data: &gen.RepoRemoved{RepoID: p.RepoID},
	})
	return &gen.RepoRemoveResult{RepoID: p.RepoID, DeletedBytes: n}, nil
}

// changedTopic: the snapshot is the service's settings; every settings.updated.v1 the host publishes that matches
// the params follows.
func changedTopic(rt kit.Runtime) session.TopicSource {
	return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
		p, ok := req.Params.(*gen.SettingsTopicParams)
		if !ok {
			return nil, kit.MapError(ctx, rt.Logger(), gen.ErrInvalidParams)
		}
		h, err := host(rt)
		if err != nil {
			return nil, err
		}
		l := rt.Events().Listen(gen.TopicSettingsChanged, TopicKey)
		v, err := h.Settings(ctx, cs.ScopeService, "")
		if err != nil {
			l.Close()
			return nil, kit.MapError(ctx, rt.Logger(), MapError(err))
		}
		snap := &gen.SettingsSnapshot{Service: *View(&v, rt.Clock().Now())}
		return &session.TopicStream{
			Snapshot: snap, Cursor: "e0", Release: l.Close,
			Run: func(ctx context.Context, sink *session.Sink) {
				n := 0
				for {
					select {
					case <-ctx.Done():
						return
					case ev, ok := <-l.C():
						if !ok {
							if l.Lost() {
								sink.Reset(ctx, gen.SubResetReasonOverflow)
							}
							return
						}
						view, ok := ev.Data.(*gen.SettingsState)
						if !ok || (p.Scope != "" && view.Scope != p.Scope) || (p.RepoID != "" && view.RepoID != p.RepoID) {
							continue
						}
						n++
						if !sink.Emit(ctx, ev.Kind, fmt.Sprintf("e%d", n), view) {
							return
						}
					}
				}
			},
		}, nil
	})
}
