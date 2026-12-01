package repos

import (
	"context"
	"strconv"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// activityReader is what a runtime repository offers when it keeps an index activity model (the daemon's does; a
// fake or the demo's may not): its stage list and recent events in plain words (b2-22).
type activityReader interface {
	Activity() gen.IndexActivityRepo
}

// activityOp is index.activity: one entry per repository (or the one asked for), the latest run's stages and the few
// recent events. A repository without an activity model still answers with its state, so a client never has to special
// case it.
func activityOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.IndexActivityParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	bind(call.Catalogue)
	var rs []kit.Repo
	if p.RepoID != "" {
		r, err := call.Runtime.Repo(ctx, p.RepoID)
		if err != nil {
			return nil, err
		}
		rs = []kit.Repo{r}
	} else {
		var err error
		if rs, err = allRepos(ctx, call.Runtime); err != nil {
			return nil, err
		}
	}
	res := &gen.IndexActivityResult{Repos: make([]gen.IndexActivityRepo, 0, len(rs))}
	for _, r := range rs {
		row := activityOf(r)
		if snaps, err := snapshots(ctx, r); err == nil {
			if def := defaultSnapshot(snaps); def != nil {
				res.Meta.Generation += def.Generation
				if def.IndexedAt.After(res.Meta.IndexedAt) {
					res.Meta.IndexedAt = def.IndexedAt.UTC()
				}
				if row.LastIndexedAt.IsZero() {
					row.LastIndexedAt = def.IndexedAt.UTC()
				}
			}
		}
		res.Meta.Stale = res.Meta.Stale || row.State == gen.IndexRunStateIndexing
		res.Repos = append(res.Repos, row)
	}
	res.Meta.SnapshotID = "activity@" + strconv.FormatInt(res.Meta.Generation, 10)
	return res, nil
}

// activityOf is r's activity row: its own model when it keeps one, else just its state.
func activityOf(r kit.Repo) gen.IndexActivityRepo {
	if a, ok := kit.As[activityReader](r); ok {
		row := a.Activity()
		if row.Stages == nil {
			row.Stages = []gen.IndexActivityStage{}
		}
		if row.Events == nil {
			row.Events = []gen.IndexActivityEvent{}
		}
		return row
	}
	st := r.Status()
	row := gen.IndexActivityRepo{
		RepoID: r.ID().String(), Name: r.Record().DisplayName, State: gen.IndexRunStateIdle, LastIndexedAt: st.IndexedAt.UTC(),
		Stages: []gen.IndexActivityStage{}, Events: []gen.IndexActivityEvent{},
	}
	switch st.State {
	case kit.StateIndexing:
		row.State = gen.IndexRunStateIndexing
	case kit.StatePaused:
		row.State = gen.IndexRunStatePaused
	case kit.StateOffline:
		row.State = gen.IndexRunStateOffline
	case kit.StateFailed:
		row.State = gen.IndexRunStateFailed
	case kit.StateNeedsUpgrade:
		row.State = gen.IndexRunStateNeedsUpgrade
	case kit.StateNewerVersion:
		row.State = gen.IndexRunStateNewerVersion
	case kit.StateIdle:
	}
	return row
}
