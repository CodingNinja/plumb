package content

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/store"
)

// EnsureContents extracts the blobs among oids that have no stored content, reading them through the Source: the
// historical blobs of lineage pairs. A blob that cannot be read without fetching (partial clone) or that no adapter
// handles stays without a row; that is not an error. Facts are not rebuilt (a blob belongs to no snapshot).
func (p *Pass) EnsureContents(ctx context.Context, oids []core.ContentOID) error {
	ri, err := p.info(ctx, nil)
	if err != nil {
		return err
	}
	var todo []fileRef
	seen := map[core.ContentOID]bool{}
	path, err := core.ParseRepoPath(HistoricalPath)
	if err != nil {
		return err
	}
	for _, o := range oids {
		if o.IsZero() || seen[o] {
			continue
		}
		seen[o] = true
		switch _, err := p.d.Content.Content(ctx, o); {
		case err == nil:
		case errors.Is(err, store.ErrNotFound):
			todo = append(todo, fileRef{path: path, oid: o})
		default:
			return fmt.Errorf("content: content %s: %w", o, err)
		}
	}
	var res Result
	done := map[core.ContentOID]bool{}
	for chunk := range chunks(todo, store.ContentUnitRows) {
		if _, err := p.process(ctx, ri, chunk, done, false, &res); err != nil {
			return err
		}
	}
	return nil
}

func chunks[T any](s []T, n int) func(func([]T) bool) {
	return func(yield func([]T) bool) {
		for len(s) > 0 {
			k := min(n, len(s))
			if !yield(s[:k]) {
				return
			}
			s = s[k:]
		}
	}
}

// Signals returns the lineage signals of one blob, extracting it first when it is not stored yet. It has the shape
// of the documents pass's Signals, so p.Signals can be passed as it. ok is false when nothing can be known about the
// blob (not readable without fetching, or no adapter handles it).
func (p *Pass) Signals(ctx context.Context, blob core.ContentOID) (lineage.Signal, bool, error) {
	all, err := p.Lookup(ctx, []core.ContentOID{blob})
	if err != nil {
		return lineage.Signal{}, false, err
	}
	s, ok := all[blob]
	if !ok {
		return lineage.Signal{}, false, nil
	}
	return signal(s), true, nil
}

// Lookup returns the stored signals of the blobs among oids, extracting the missing ones on demand; blobs nothing can
// be known about are absent. Re-attachment uses it for a whole set of candidates.
func (p *Pass) Lookup(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]store.ContentSignals, error) {
	if err := p.EnsureContents(ctx, oids); err != nil {
		return nil, err
	}
	out := make(map[core.ContentOID]store.ContentSignals, len(oids))
	for chunk := range chunks(uniq(oids), store.MaxLimit) {
		m, err := p.d.Content.Signals(ctx, chunk)
		if err != nil {
			return nil, fmt.Errorf("content: signals: %w", err)
		}
		maps.Copy(out, m)
	}
	return out, nil
}

// signal maps stored signals to the lineage engine's: the H1 is the title when it came from a heading.
func signal(s store.ContentSignals) lineage.Signal {
	sig := lineage.Signal{MinHash: s.MinHash}
	if s.TitleSource == "h1" || s.TitleSource == "setext" {
		sig.H1 = s.Title
	}
	return sig
}
