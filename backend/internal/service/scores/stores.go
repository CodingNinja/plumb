package scores

import (
	"context"
	"errors"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// labelReader reads the two snapshot_documents column groups store.ScoreReader has no method for. The SQLite score
// store implements it; a store without it gives no authority label and no final lifecycle.
type labelReader interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
	LifecycleL2(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.LifecycleL2, bool, error)
}

// indexFiler is what a repository offers to build stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

// scoreStoreOf finds the repository's score store: the index handle or the repository when it is one (kit.As),
// else the one its index database opens. ok is false when the repository has none (M4 not wired).
func scoreStoreOf(r kit.Repo) (store.ScoreReader, bool) {
	if s, ok := kit.As[store.ScoreReader](r.Index()); ok {
		return s, true
	}
	if s, ok := kit.As[store.ScoreReader](r); ok {
		return s, true
	}
	if f, ok := kit.As[indexFiler](r); ok {
		if s, err := recindex.NewScores(f.IndexFile().DB(), r.ID().String()); err == nil {
			return s, true
		}
	}
	return nil, false
}

// graphStoreOf finds the repository's graph reader the same way.
func graphStoreOf(r kit.Repo) (store.GraphReader, bool) {
	if g, ok := kit.As[store.GraphReader](r.Index()); ok {
		return g, true
	}
	if g, ok := kit.As[store.GraphReader](r); ok {
		return g, true
	}
	if f, ok := kit.As[indexFiler](r); ok {
		if g, err := recindex.NewGraph(f.IndexFile().DB(), r.ID().String()); err == nil {
			return g, true
		}
	}
	return nil, false
}

// maxCached is how many snapshots' score tables the cache keeps.
const maxCached = 4

// table is one snapshot's doc_scores rows by document, read once per version of the data.
type table struct {
	run  store.RunMeta
	rows map[core.DocUID]*store.DocScoreRecord
}

type tableKey struct {
	repo string
	snap store.SnapshotKey
}

type tableEntry struct {
	key tableKey
	gen int64
	t   *table
}

// cache keeps the doc_scores table of the last few snapshots. store.ScoreReader lists the table in pages by
// document uid and has no point read, so a lookup reads the table once and then answers from memory until the
// snapshot's generation or the L2 run (as_of, ledger hash) changes.
type cache struct {
	mu      sync.Mutex
	entries []*tableEntry // most recently used last
}

// tableOf returns the score table of snap, or ok false when no L2 pass has run on it (the table holds defaults).
func (c *cache) tableOf(ctx context.Context, r kit.Repo, snap *store.Snapshot) (*table, bool, error) {
	ss, ok := scoreStoreOf(r)
	if !ok {
		return nil, false, nil
	}
	run, err := ss.RunMeta(ctx, snap.Key)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	}
	key := tableKey{repo: r.ID().String(), snap: snap.Key}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key == key && e.gen == snap.Generation && e.t.run == run {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			return e.t, true, nil
		}
	}
	t := &table{run: run, rows: map[core.DocUID]*store.DocScoreRecord{}}
	for page := (store.Page{}).Normalize(); ; {
		recs, next, err := ss.DocScores(ctx, snap.Key, page)
		if err != nil {
			return nil, false, err
		}
		for i := range recs {
			t.rows[recs[i].Doc] = &recs[i]
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	kept := c.entries[:0]
	for _, e := range c.entries {
		if e.key != key {
			kept = append(kept, e)
		}
	}
	kept = append(kept, &tableEntry{key: key, gen: snap.Generation, t: t})
	c.entries = kept
	if len(c.entries) > maxCached {
		c.entries = c.entries[len(c.entries)-maxCached:]
	}
	return t, true, nil
}
