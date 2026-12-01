// Package suggest serves "file not found: this is probably the one" (b2-41): it keeps one engines/probable index of
// a snapshot's files per generation and ranks the candidates for an unresolved link, for links.suggest (the popover)
// and for the reader's render (LinkResolution.probable, the soft "probable" link style).
//
// Cost: the first ask in a snapshot generation streams the snapshot's effective files once into the index; every
// later ask is map reads plus scoring the few files with that name. Co-change reads the document's last few
// revisions' file lists, only when there is more than one candidate, and only for links.suggest.
package suggest

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/probable"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	maxIndexes        = 4   // snapshot generations kept
	coChangeRevisions = 30  // most recent revisions of the document sampled
	coChangeMaxFiles  = 200 // a commit touching more files says nothing about pairs
)

type indexKey struct {
	repo, view string
	generation int64
}

type entry struct {
	done chan struct{}
	ix   *probable.Index
	err  error
}

var (
	mu      sync.Mutex
	indexes = map[indexKey]*entry{}
	order   []indexKey // oldest first
)

// IndexFor returns the name index of the snapshot's current generation, building it on first use. Concurrent first
// asks share one build.
func IndexFor(ctx context.Context, r kit.Repo, snap *store.Snapshot) (*probable.Index, error) {
	k := indexKey{repo: r.ID().String(), view: snap.Key.ViewID(), generation: snap.Generation}
	mu.Lock()
	e, ok := indexes[k]
	if !ok {
		e = &entry{done: make(chan struct{})}
		indexes[k] = e
		order = append(order, k)
		for len(order) > maxIndexes {
			delete(indexes, order[0])
			order = order[1:]
		}
	}
	mu.Unlock()
	if ok {
		select {
		case <-e.done:
			return e.ix, e.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	e.ix, e.err = build(ctx, r, snap)
	close(e.done)
	if e.err != nil {
		mu.Lock()
		if indexes[k] == e {
			delete(indexes, k) // a failed or cancelled build is retried by the next ask
		}
		mu.Unlock()
	}
	return e.ix, e.err
}

func build(ctx context.Context, r kit.Repo, snap *store.Snapshot) (*probable.Index, error) {
	var paths []string
	for f, err := range r.Readers().Overlays.EffectiveFiles(ctx, snap.Key) {
		if err != nil {
			return nil, fmt.Errorf("snapshot files: %w", err)
		}
		if f.Status != store.FileTombstone {
			paths = append(paths, f.Path.String())
		}
	}
	return probable.NewIndex(paths), nil
}

// Request is one unresolved link to rank.
type Request struct {
	Doc     store.SnapshotDocumentRecord
	Target  string
	Context string
	// Linked are the files the document's other links resolve to; nil reads them from the stored resolutions.
	Linked []string
	// CoChange samples the document's recent commits (links.suggest only: render stays cheap).
	CoChange bool
}

// Rank returns the ranked candidates, best first (at most probable.MaxResults).
func Rank(ctx context.Context, r kit.Repo, snap *store.Snapshot, req *Request) ([]probable.Candidate, error) {
	ix, err := IndexFor(ctx, r, snap)
	if err != nil {
		return nil, err
	}
	linked := req.Linked
	if linked == nil {
		if linked, err = linkedPaths(ctx, r, snap, req.Doc.Content); err != nil {
			return nil, err
		}
	}
	q := &probable.Query{DocPath: req.Doc.Path.String(), Target: req.Target, Context: req.Context, LinkedPaths: linked}
	var coErr error
	if req.CoChange && !req.Doc.Doc.IsZero() {
		q.CoChange = func(paths []string) map[string]int {
			counts, err := coChange(ctx, r, req.Doc.Doc, paths)
			coErr = err
			return counts
		}
	}
	out := ix.Suggest(q)
	return out, coErr
}

// Suggestion is the protocol form of a candidate; docUID may be "".
func Suggestion(c *probable.Candidate, docUID string) gen.LinkSuggestion {
	return gen.LinkSuggestion{
		Path: c.Path, Confidence: c.Confidence, ReasonKind: gen.LinkSuggestionReason(c.Reason), Reason: c.Text, DocUID: docUID,
	}
}

// DocAt is the uid of the document at p in the snapshot (or its base), "" when p is not a document.
func DocAt(ctx context.Context, r kit.Repo, snap *store.Snapshot, p string) string {
	rp, err := core.ParseRepoPath(p)
	if err != nil {
		return ""
	}
	keys := []store.SnapshotKey{snap.Key}
	if snap.Base != nil {
		keys = append(keys, *snap.Base)
	}
	for _, k := range keys {
		if rec, err := r.Readers().Documents.DocumentAt(ctx, k, rp); err == nil {
			return rec.Doc.String()
		}
	}
	return ""
}

// LinkedFrom returns the resolved target files of a set of stored resolutions.
func LinkedFrom(res map[int]store.LinkResolution) []string {
	out := make([]string, 0, len(res))
	for i := range res {
		if !res[i].TargetFile.IsZero() {
			out = append(out, res[i].TargetFile.String())
		}
	}
	return out
}

func linkedPaths(ctx context.Context, r kit.Repo, snap *store.Snapshot, oid core.ContentOID) ([]string, error) {
	keys := []store.SnapshotKey{snap.Key}
	if snap.Base != nil {
		keys = append(keys, *snap.Base)
	}
	out := []string{}
	for _, key := range keys {
		for page := (store.Page{}).Normalize(); ; {
			rs, next, err := r.Readers().Resolutions.ResolutionsFor(ctx, key, oid, page)
			if errors.Is(err, store.ErrNotFound) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("link resolutions: %w", err)
			}
			for i := range rs {
				if !rs[i].TargetFile.IsZero() {
					out = append(out, rs[i].TargetFile.String())
				}
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
		if len(out) > 0 {
			break
		}
	}
	return out, nil
}

// coChange counts, for each of paths, how many of the document's recent commits also changed it.
func coChange(ctx context.Context, r kit.Repo, uid core.DocUID, paths []string) (map[string]int, error) {
	want := make(map[string]bool, len(paths))
	for _, p := range paths {
		want[p] = true
	}
	revs, _, err := r.Readers().Documents.Revisions(ctx, uid, store.Page{Limit: coChangeRevisions}.Normalize())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return map[string]int{}, nil
		}
		return nil, err
	}
	counts := map[string]int{}
	for i := range revs {
		files, next, err := r.Index().CommitFiles(ctx, revs[i].Commit, store.Page{Limit: coChangeMaxFiles}.Normalize())
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if next != "" {
			continue // a sweeping commit
		}
		for j := range files {
			if p := files[j].Path.String(); want[p] {
				counts[p]++
			}
		}
	}
	return counts, nil
}
