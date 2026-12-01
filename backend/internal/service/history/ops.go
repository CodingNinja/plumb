package history

import (
	"context"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodHistoryStatus, Handler: statusOp,
				Limits: kit.Limits{Default: 1, Max: 1}}
		},
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodHistoryDeepen, Handler: deepenOp,
				Limits: kit.Limits{Default: 1, Max: 1}}
		},
	}
}

// host is what a repository's runtime gives this package (implemented by daemon.RepoRuntime).
type host interface {
	HistoryEdge(ctx context.Context) (since time.Time, complete bool, commits, total int, setting string, running, paused, known bool, err error)
	DeepenHistory(ctx context.Context, to gen.HistoryDeepenTo, value string) (started bool, jobID string, err error)
}

func statusOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.HistoryStatusParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	return Status(ctx, r)
}

// Status is how far back r's history has been read.
func Status(ctx context.Context, r kit.Repo) (*gen.HistoryStatusResult, error) {
	res := &gen.HistoryStatusResult{}
	if h, ok := kit.As[host](r); ok {
		since, complete, commits, total, setting, running, paused, _, err := h.HistoryEdge(ctx)
		if err != nil {
			return nil, err
		}
		res.Since, res.Complete, res.Commits, res.Total, res.Setting = since, complete, int64(commits), int64(total), setting
		res.Running, res.Paused = running, paused
	}
	res.Meta = gen.ResultMeta{IndexedAt: time.Now().UTC()}
	if rec, err := r.Index().Repository(ctx); err == nil {
		st := r.Status()
		snap, serr := kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
		if serr != nil {
			snap = store.Snapshot{}
		}
		res.Meta = kit.ResultMeta(&rec, &snap, &st)
	}
	return res, nil
}

func deepenOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.HistoryDeepenParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	res := &gen.HistoryDeepenResult{}
	if h, ok := kit.As[host](r); ok {
		res.Started, res.JobID, err = h.DeepenHistory(ctx, p.To, p.Value)
		if err != nil {
			return nil, err
		}
	}
	st, err := Status(ctx, r)
	if err != nil {
		return nil, err
	}
	res.Status = *st
	return res, nil
}

// MetaOf is the history member of ResultMeta for results that read history: how far back it reaches. It is nil
// until the first history read has finished, so a client never shows "all history" before it knows.
func MetaOf(ctx context.Context, r kit.Repo) *gen.HistoryMeta {
	h, ok := kit.As[host](r)
	if !ok {
		return nil
	}
	since, complete, _, _, _, _, _, known, err := h.HistoryEdge(ctx)
	if err != nil || !known {
		return nil
	}
	return &gen.HistoryMeta{Since: since, Complete: complete}
}
