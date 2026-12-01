package host

import (
	"strconv"
	"strings"
	"sync"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// metaState is the demo's index metadata per repository: what a real index would put in a read result's _meta
// (AM1 §5.4). The world states when each repository was last indexed and whether results are stale; the snapshot
// id and the generation are derived from the repository id and a counter that starts at 1 and grows each time an
// area reports a re-index.
type metaState struct {
	mu    sync.Mutex
	repos map[string]*repoMeta
}

type repoMeta struct {
	generation int64
	meta       gen.ResultMeta
}

func newMetaState(w *world.World) *metaState {
	m := &metaState{repos: map[string]*repoMeta{}}
	for i := range w.Repos {
		r := &w.Repos[i]
		if r.LastSnapshot.IsZero() {
			continue // never indexed (the empty repository): no snapshot to describe
		}
		m.repos[r.ID] = &repoMeta{generation: 1, meta: gen.ResultMeta{
			SnapshotID: snapshotID(r.ID, 1),
			Generation: 1,
			IndexedAt:  r.LastSnapshot.UTC(),
			Stale:      r.ResultsStale,
		}}
	}
	return m
}

func snapshotID(repoID string, generation int64) string {
	return "snap_" + strings.TrimPrefix(repoID, "r_") + "_" + strconv.FormatInt(generation, 10)
}

// Meta is the _meta of a read of repoID: false when the repository is unknown or has never been indexed.
func (h *Host) Meta(repoID string) (gen.ResultMeta, bool) {
	h.meta.mu.Lock()
	defer h.meta.mu.Unlock()
	r, ok := h.meta.repos[repoID]
	if !ok {
		return gen.ResultMeta{}, false
	}
	return r.meta, true
}

// Reindexed records that repoID was re-indexed now: a new generation and snapshot id, indexed_at from the demo
// clock, not stale. It returns the new _meta, or false for a repository without a snapshot.
func (h *Host) Reindexed(repoID string) (gen.ResultMeta, bool) {
	h.meta.mu.Lock()
	defer h.meta.mu.Unlock()
	r, ok := h.meta.repos[repoID]
	if !ok {
		return gen.ResultMeta{}, false
	}
	r.generation++
	r.meta = gen.ResultMeta{SnapshotID: snapshotID(repoID, r.generation), Generation: r.generation, IndexedAt: h.clock.Now(), Stale: false}
	return r.meta, true
}

// SetStale marks repoID's results stale (the repository changed since its snapshot) or fresh.
func (h *Host) SetStale(repoID string, stale bool) bool {
	h.meta.mu.Lock()
	defer h.meta.mu.Unlock()
	r, ok := h.meta.repos[repoID]
	if ok {
		r.meta.Stale = stale
	}
	return ok
}
