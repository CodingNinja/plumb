package gitingest

import (
	"context"
	"time"
)

// Edge says how far back history has been read (indexing-limits.md 4.1 and 7). The store keeps it in index meta;
// it is the same shape as store/records/index.HistoryEdge.
type Edge struct {
	Commit   string
	Date     time.Time
	Complete bool
	Cutoff   time.Time
	Setting  string
	Commits  int
	Total    int
	Cursors  map[string]string
}

// EdgeStore keeps the edge between runs. Deps.Edge may be nil: the edge is then only kept in memory.
type EdgeStore interface {
	Load(ctx context.Context) (Edge, bool, error)
	Save(ctx context.Context, e Edge) error
}

// Window is how far back a cold walk goes (snapshots.HistoryWindow, which gitingest cannot import). All means every
// commit. Otherwise the walk stops at the first commit older than Days, but never before Min commits and never
// after Max (zero: no bound).
type Window struct {
	All      bool
	Days     int
	Min, Max int
	// Setting names the index.history value, kept in the edge.
	Setting string
}

// CommitCounter is optionally implemented by a Source: it counts the commits reachable from any ref with one
// process, so the window is decided from the commit count.
type CommitCounter interface {
	CountCommits(ctx context.Context) (int, error)
}
