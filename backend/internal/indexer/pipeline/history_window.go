package pipeline

import (
	"context"

	"plumb.app/backend/internal/indexer/gitingest"
	"plumb.app/backend/internal/indexer/snapshots"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
)

// historyWindow is how far back the history walk goes: the repository's index.history setting (asked at every run,
// through the snapshot policy) resolved against the commit count (indexing-limits.md 4.1). commits is -1 when the
// count is not known; the window is then all history, because a window needs the count to be decided.
func (p *Pipeline) historyWindow(ctx context.Context, commits int) gitingest.Window {
	setting := ""
	if p.d.Policy != nil {
		if pol := p.d.Policy(ctx); pol != nil {
			setting = pol.History
		}
	}
	if commits < 0 {
		return gitingest.Window{All: true, Setting: setting}
	}
	w := snapshots.HistoryWindowOf(setting, commits)
	return gitingest.Window{All: w.All, Days: w.Days, Min: w.MinCommits, Max: w.MaxCommits, Setting: setting}
}

// historyEdgeStore keeps the edge of history in the index's meta table.
type historyEdgeStore struct{ db *infra.DB }

func (s historyEdgeStore) Load(ctx context.Context) (gitingest.Edge, bool, error) {
	m, err := recindex.NewMeta(s.db)
	if err != nil {
		return gitingest.Edge{}, false, err
	}
	e, ok, err := m.HistoryEdge(ctx)
	if err != nil || !ok {
		return gitingest.Edge{}, false, err
	}
	return gitingest.Edge{Commit: e.Commit, Date: e.Date, Complete: e.Complete, Cutoff: e.Cutoff, Setting: e.Setting,
		Commits: e.Commits, Total: e.Total, Cursors: e.Cursors}, true, nil
}

func (s historyEdgeStore) Save(ctx context.Context, e gitingest.Edge) error {
	m, err := recindex.NewMeta(s.db)
	if err != nil {
		return err
	}
	return m.SetHistoryEdge(ctx, recindex.HistoryEdge{Commit: e.Commit, Date: e.Date, Complete: e.Complete,
		Cutoff: e.Cutoff, Setting: e.Setting, Commits: e.Commits, Total: e.Total, Cursors: e.Cursors})
}

// HistoryEdge says how far back the index has read history (ok false before the first walk finished). A
// generation that reads history reports it, so the same edge gives the same findings.
func (p *Pipeline) HistoryEdge(ctx context.Context) (recindex.HistoryEdge, bool, error) {
	p.cmu.Lock()
	st := p.st
	p.cmu.Unlock()
	if st == nil || st.db == nil {
		return recindex.HistoryEdge{}, false, nil
	}
	m, err := recindex.NewMeta(st.db)
	if err != nil {
		return recindex.HistoryEdge{}, false, err
	}
	return m.HistoryEdge(ctx)
}
