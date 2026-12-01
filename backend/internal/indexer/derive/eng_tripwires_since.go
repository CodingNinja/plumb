package derive

import (
	"context"
	"fmt"
	"sync"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/tripwires"
	recindex "plumb.app/backend/internal/store/records/index"
)

// Bounds of one pass's "added after the decision" check (decisions/dg-02-after-decision.md). Past them a hit is
// shown as not checked yet.
const (
	sinceMaxHits      = 4000
	sinceMaxBlobBytes = 64 << 20
	watchHistoryCap   = 20_000
)

// WatchHistory remembers the tripwires engine's "added after the decision" answers across passes (one per index
// database, like SymbolHistory). An answer's key fixes the path, pattern, line, decision date, the path's newest
// change and the current content, so it cannot go stale; the oldest answers are forgotten past watchHistoryCap.
type WatchHistory struct {
	mu    sync.Mutex
	m     map[string]tripwires.Remembered
	order []string
}

// NewWatchHistory returns an empty memo.
func NewWatchHistory() *WatchHistory { return &WatchHistory{m: map[string]tripwires.Remembered{}} }

func (w *WatchHistory) recall(key string) (tripwires.Remembered, bool) {
	if w == nil {
		return tripwires.Remembered{}, false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	r, ok := w.m[key]
	return r, ok
}

func (w *WatchHistory) remember(key string, r tripwires.Remembered) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.m[key]; !ok {
		w.order = append(w.order, key)
	}
	w.m[key] = r
	for len(w.order) > watchHistoryCap {
		delete(w.m, w.order[0])
		w.order = w.order[1:]
	}
}

// sinceDecision keeps the hits whose text was added after their decision (tripwires.SinceDecision). Without the
// index database or reader (a test env) the hits are returned unchanged.
func sinceDecision(ctx context.Context, env *Env, hits []tripwires.Hit, texts []tripwires.Text) ([]tripwires.Hit, error) {
	if len(hits) == 0 || env.IndexDB == nil || env.Index == nil {
		return hits, nil
	}
	wh, err := recindex.NewWatchHistory(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("tripwires: history: %w", err)
	}
	var keys []string
	seen := map[string]bool{}
	for i := range hits {
		if k := hits[i].DecisionKey; !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	dates, err := wh.DecisionDates(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("tripwires: decision dates: %w", err)
	}
	h := &sinceHistory{env: env, wh: wh, dates: dates, memo: env.WatchHistory}
	if h.complete, err = wh.HasRefs(ctx); err != nil {
		return nil, fmt.Errorf("tripwires: refs: %w", err)
	}
	if rec, err := env.Index.Repository(ctx); err == nil && rec.Facts.Shallow {
		h.shallow = true
		if h.oldest, h.hasOldest, err = wh.OldestCommit(ctx); err != nil {
			return nil, fmt.Errorf("tripwires: oldest commit: %w", err)
		}
	}
	out, err := tripwires.SinceDecision(ctx, h, hits, texts, sinceMaxHits)
	if err != nil {
		return nil, fmt.Errorf("tripwires: since decision: %w", err)
	}
	return out, nil
}

// sinceHistory is tripwires.History over the index (decision dates, commit_files) and Env.Extractor (blobs).
type sinceHistory struct {
	env               *Env
	wh                *recindex.WatchHistory
	dates             map[string]time.Time
	memo              *WatchHistory
	complete, shallow bool
	oldest            time.Time
	hasOldest         bool
	bytes             int
}

func (h *sinceHistory) Decided(key string) (time.Time, bool) { t, ok := h.dates[key]; return t, ok }

// Covers: the walk has finished (refs are written after it), and a shallow clone's oldest commit is not after t.
func (h *sinceHistory) Covers(t time.Time) bool {
	if !h.complete {
		return false
	}
	return !h.shallow || h.hasOldest && !h.oldest.After(t)
}

func (h *sinceHistory) Changes(ctx context.Context, path string, t time.Time) ([]tripwires.Change, tripwires.Change, bool, error) {
	after, before, ok, err := h.wh.PathChanges(ctx, path, t, tripwires.MaxChangesSince)
	if err != nil {
		return nil, tripwires.Change{}, false, fmt.Errorf("changes of %s: %w", path, err)
	}
	out := make([]tripwires.Change, len(after))
	for i, c := range after {
		out[i] = tripwires.Change(c)
	}
	return out, tripwires.Change(before), ok, nil
}

func (h *sinceHistory) Text(ctx context.Context, blob, path string) (string, bool, error) {
	if h.bytes >= sinceMaxBlobBytes || h.env.Extractor == nil {
		return "", false, nil
	}
	oid, err := core.ParseContentOID(blob)
	if err != nil {
		return "", false, nil
	}
	p, err := core.ParseRepoPath(path)
	if err != nil {
		return "", false, nil
	}
	raw, avail, err := h.env.Extractor.Bytes(ctx, oid, p)
	if err != nil {
		if h.env.Logger != nil {
			h.env.Logger.WarnContext(ctx, "tripwires: old blob", "path", path, "err", err)
		}
		return "", false, nil // precision over recall: the hit reads "not checked yet"
	}
	if avail != repo.Present {
		return "", false, nil
	}
	h.bytes += len(raw)
	return string(raw), true, nil
}

func (h *sinceHistory) Recall(key string) (tripwires.Remembered, bool) { return h.memo.recall(key) }
func (h *sinceHistory) Remember(key string, r tripwires.Remembered)    { h.memo.remember(key, r) }
