package snapshots

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/indexer/gitingest"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m2env"
)

// syncBuffer is a log sink the builder and the test can share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// countingIndex counts the write transactions that reach the index.
type countingIndex struct {
	*recindex.Index
	mu     sync.Mutex
	writes int
}

func (c *countingIndex) Update(ctx context.Context, fn func(store.IndexTx) error) error {
	c.mu.Lock()
	c.writes++
	c.mu.Unlock()
	return c.Index.Update(ctx, fn)
}

func (c *countingIndex) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writes
}

// movableClock is a clock tests set.
type movableClock struct {
	mu sync.Mutex
	at time.Time
}

func (m *movableClock) Now() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.at
}

func (m *movableClock) Advance(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at = m.at.Add(d)
}

type rig struct {
	t     *testing.T
	b     *Builder
	full  repo.Full
	idx   *countingIndex
	ov    *recindex.Overlays
	ing   *gitingest.Ingester
	root  string
	logs  *syncBuffer
	clock clock.Clock
}

// newRig opens a full source over dir, ingests it and returns a builder over the same index. The test is skipped
// when git is not usable.
func newRig(t *testing.T, dir string, clk clock.Clock, pins Pins) *rig {
	t.Helper()
	g := m2env.NewGit(t)
	db := m2env.NewIndexDB(t)
	id := m2env.NewID()
	root := evalSymlinks(t, dir)
	full, err := reposource.OpenFull(t.Context(), reposource.Deps{Runner: g.Pool.ForRepo(), Executable: g.Exe, Root: root})
	storetest.NoErr(t, err, "OpenFull")
	t.Cleanup(func() { _ = full.Close() })
	x, err := recindex.New(db, id)
	storetest.NoErr(t, err, "recindex.New")
	ov, err := recindex.NewOverlays(db, id.String())
	storetest.NoErr(t, err, "NewOverlays")
	idx := &countingIndex{Index: x}
	ing := gitingest.New(id, full, x, gitingest.Deps{VolumeKind: repo.VolumeLocal, WatchMode: repo.WatchFSEvents, Clock: clk, Reader: x})
	storetest.NoErr(t, ing.Ingest(t.Context()), "Ingest")
	logs := &syncBuffer{}
	b := New(Deps{
		Source: full, Index: idx, Overlays: ov, Clock: clk, Pins: pins,
		Logger: slog.New(slog.NewTextHandler(io.Writer(logs), &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return &rig{t: t, b: b, full: full, idx: idx, ov: ov, ing: ing, root: root, logs: logs, clock: clk}
}

func (r *rig) snapshots(ctx context.Context) map[store.SnapshotKey]store.Snapshot {
	r.t.Helper()
	all, err := listAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return r.idx.Snapshots(ctx, p) })
	storetest.NoErr(r.t, err, "Snapshots")
	out := map[store.SnapshotKey]store.Snapshot{}
	for i := range all {
		out[all[i].Key] = all[i]
	}
	return out
}

func (r *rig) rows(ctx context.Context, key store.SnapshotKey) []store.SnapshotFile {
	r.t.Helper()
	rows, err := listAll(func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return r.ov.OverlayRows(ctx, key, p)
	})
	storetest.NoErr(r.t, err, "OverlayRows")
	return rows
}

func (r *rig) oid(rev string) core.ObjectID {
	r.t.Helper()
	o, err := core.ParseObjectID(gitOut(r.t, r.root, "rev-parse", rev))
	storetest.NoErr(r.t, err, "ParseObjectID")
	return o
}
