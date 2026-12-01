package derivetest

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// snapState is everything the three fakes keep for one snapshot. Writers work on a clone and swap it in only when
// every operation of an Update succeeded, which is the "nothing is written" half of the unit-of-work contract.
type snapState struct {
	edges []store.EdgeRecord

	class      map[core.DocUID]store.DocClassification
	scores     map[core.DocUID]store.DocScoreRecord
	completion map[core.DocUID]*float64
	lifecycle  map[core.DocUID]store.LifecycleL2
	labels     map[core.DocUID]store.AuthorityLabel
	clusters   []store.TopicCluster
	components []store.Component
	islands    []store.Island
	meta       *store.RunMeta

	findings  []store.FindingRecord
	matches   []store.SuppressionMatch
	aliases   []store.FingerprintAlias
	attention []store.AttentionItem
}

func newSnapState() *snapState {
	return &snapState{
		class:      map[core.DocUID]store.DocClassification{},
		scores:     map[core.DocUID]store.DocScoreRecord{},
		completion: map[core.DocUID]*float64{},
		lifecycle:  map[core.DocUID]store.LifecycleL2{},
		labels:     map[core.DocUID]store.AuthorityLabel{},
	}
}

// clone copies every container; the records inside are values whose slices the fakes never mutate in place.
func (s *snapState) clone() *snapState {
	c := *s
	c.edges = slices.Clone(s.edges)
	c.class = maps.Clone(s.class)
	c.scores = maps.Clone(s.scores)
	c.completion = maps.Clone(s.completion)
	c.lifecycle = maps.Clone(s.lifecycle)
	c.labels = maps.Clone(s.labels)
	c.clusters = slices.Clone(s.clusters)
	c.components = slices.Clone(s.components)
	c.islands = slices.Clone(s.islands)
	c.findings = slices.Clone(s.findings)
	c.matches = slices.Clone(s.matches)
	c.aliases = slices.Clone(s.aliases)
	c.attention = slices.Clone(s.attention)
	if s.meta != nil {
		m := *s.meta
		c.meta = &m
	}
	return &c
}

// world is the one state the three fakes share, because the finding tables and the score tables are one snapshot state.
type world struct {
	mu    sync.Mutex
	snaps map[store.SnapshotKey]*snapState
	// docs lists the snapshot's documents and fails with ErrNotFound for an unknown snapshot.
	docs func(ctx context.Context, key store.SnapshotKey) ([]store.SnapshotDocumentRecord, error)
}

func newWorld(docs func(context.Context, store.SnapshotKey) ([]store.SnapshotDocumentRecord, error)) *world {
	return &world{snaps: map[store.SnapshotKey]*snapState{}, docs: docs}
}

// ctxState is what an operation sees while an Update is applied.
type ctxState struct {
	ctx  context.Context
	key  store.SnapshotKey
	st   *snapState
	docs map[core.DocUID]store.SnapshotDocumentRecord
}

func (c *ctxState) hasDoc(d core.DocUID) error {
	if _, ok := c.docs[d]; !ok {
		return fmt.Errorf("%w: document %s in snapshot %s", store.ErrNotFound, d, c.key.ViewID())
	}
	return nil
}

// op is one recorded write of an Update.
type op struct {
	key store.SnapshotKey
	run func(*ctxState) error
}

// apply runs ops in order on clones of the snapshots' states and swaps them in when all succeed.
func (w *world) apply(ctx context.Context, ops []op) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	work := map[store.SnapshotKey]*ctxState{}
	for _, o := range ops {
		cs, ok := work[o.key]
		if !ok {
			docs, err := w.docs(ctx, o.key)
			if err != nil {
				return err
			}
			cs = &ctxState{ctx: ctx, key: o.key, docs: map[core.DocUID]store.SnapshotDocumentRecord{}}
			for i := range docs {
				cs.docs[docs[i].Doc] = docs[i]
			}
			if cur := w.snaps[o.key]; cur != nil {
				cs.st = cur.clone()
			} else {
				cs.st = newSnapState()
			}
			work[o.key] = cs
		}
		if err := o.run(cs); err != nil {
			return err
		}
	}
	for k, cs := range work {
		w.snaps[k] = cs.st
	}
	return nil
}

// read runs fn on the snapshot's state (an empty one when nothing was written) and its documents; an unknown
// snapshot fails with ErrNotFound.
func (w *world) read(ctx context.Context, key store.SnapshotKey, fn func(*snapState, []store.SnapshotDocumentRecord) error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	docs, err := w.docs(ctx, key)
	if err != nil {
		return err
	}
	st := w.snaps[key]
	if st == nil {
		st = newSnapState()
	}
	return fn(st, docs)
}

const cursorPrefix = "derivetest:"

// pageOf returns the page p of items (already in list order) and the cursor of the next one. The cursor is the
// offset, opaque to callers like any store cursor.
func pageOf[T any](items []T, p store.Page) ([]T, store.Cursor, error) {
	p = p.Normalize()
	start := 0
	if p.Cursor != "" {
		n, ok := strings.CutPrefix(string(p.Cursor), cursorPrefix)
		v, err := strconv.Atoi(n)
		if !ok || err != nil || v < 0 || v > len(items) {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		start = v
	}
	end := min(start+p.Limit, len(items))
	out := slices.Clone(items[start:end])
	var next store.Cursor
	if end < len(items) {
		next = store.Cursor(cursorPrefix + strconv.Itoa(end))
	}
	return out, next, nil
}

// inList reports whether v is in list, an empty list matching everything.
func inList[T comparable](list []T, v T) bool { return len(list) == 0 || slices.Contains(list, v) }
