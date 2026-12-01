package reattach

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	engine "plumb.app/backend/internal/engines/reattach"
	"plumb.app/backend/internal/store"
)

// input builds the engine's input from the index: the live documents of the default snapshot with their content
// facts, the revisions that carry an anchored blob (the only ones a rule reads) with their first-parent and
// reachable flags, the rename successors of the anchored paths, and the repository's was_shallow.
func (p *Pass) input(ctx context.Context, asOf time.Time, unmatched []engine.Unmatched, docs map[string]store.DocumentRecord) (*engine.Input, error) {
	rec, err := p.d.Index.Repository(ctx)
	if err != nil {
		return nil, fmt.Errorf("reattach: repository: %w", err)
	}
	snap, err := p.defaultSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	live, err := p.liveDocs(ctx, snap.Key, docs)
	if err != nil {
		return nil, err
	}
	blobs := map[string]bool{}
	renames := map[engine.Rename]bool{}
	for i := range unmatched {
		for j := range unmatched[i].Anchors {
			a := &unmatched[i].Anchors[j]
			blobs[a.ContentOID] = true
			path, err := core.ParseRepoPath(a.Path)
			if err != nil {
				return nil, fmt.Errorf("reattach: anchor path %q: %w", a.Path, err)
			}
			to, ok, err := p.d.Docs.RenameSuccessor(ctx, path)
			if err != nil {
				return nil, fmt.Errorf("reattach: rename successor of %s: %w", a.Path, err)
			}
			if ok {
				renames[engine.Rename{From: a.Path, To: to.String()}] = true
			}
		}
	}
	if err := p.attachRevisions(ctx, snap, live, blobs); err != nil {
		return nil, err
	}
	in := &engine.Input{
		RepoID: p.d.RepoID.String(), AsOf: asOf.UnixMilli(), Facts: engine.Facts{WasShallow: rec.WasShallow, HistoryDeepened: p.d.HistoryDeepened},
		Unmatched: unmatched, Live: make([]engine.LiveDoc, 0, len(live)),
	}
	for _, uid := range slices.Sorted(maps.Keys(live)) {
		in.Live = append(in.Live, *live[uid])
	}
	for r := range renames {
		in.Renames = append(in.Renames, r)
	}
	slices.SortFunc(in.Renames, func(a, b engine.Rename) int {
		if a.From != b.From {
			return compare(a.From, b.From)
		}
		return compare(a.To, b.To)
	})
	return in, nil
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func (p *Pass) defaultSnapshot(ctx context.Context) (*store.Snapshot, error) {
	page := store.Page{Limit: store.MaxLimit}
	for {
		snaps, next, err := p.d.Index.Snapshots(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("reattach: snapshots: %w", err)
		}
		for i := range snaps {
			if snaps[i].Default {
				return &snaps[i], nil
			}
		}
		if next == "" {
			return nil, fmt.Errorf("reattach: no default snapshot: %w", store.ErrNotFound)
		}
		page.Cursor = next
	}
}

// liveDocs returns the documents of the default snapshot, keyed by id, with the content facts of their blob.
func (p *Pass) liveDocs(ctx context.Context, key store.SnapshotKey, docs map[string]store.DocumentRecord) (map[string]*engine.LiveDoc, error) {
	live := map[string]*engine.LiveDoc{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := p.d.Docs.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return nil, fmt.Errorf("reattach: snapshot documents: %w", err)
		}
		for i := range rows {
			r := &rows[i]
			l := &engine.LiveDoc{UID: r.Doc.String(), Path: r.Path.String(), ContentOID: r.Content.String()}
			if d, ok := docs[l.UID]; ok && !d.Origin.IsZero() {
				l.OriginCommit = d.Origin.String()
			}
			if !r.Content.IsZero() {
				c, err := p.d.Content.Content(ctx, r.Content)
				switch {
				case err == nil:
					l.NormalizedSHA256 = c.NormalizedSHA256
					l.MinHash = signature(store.AnchorPrefix(c.MinHash))
				case !errors.Is(err, store.ErrNotFound):
					return nil, fmt.Errorf("reattach: content %s: %w", r.Content, err)
				}
			}
			live[l.UID] = l
		}
		if next == "" {
			return live, nil
		}
		page.Cursor = next
	}
}

// attachRevisions adds to each live document the revisions whose content is an anchored blob, oldest first, with
// their first-parent and reachable flags against the default snapshot's tip.
func (p *Pass) attachRevisions(ctx context.Context, snap *store.Snapshot, live map[string]*engine.LiveDoc, blobs map[string]bool) error {
	type rev struct {
		doc string
		r   store.RevisionRecord
	}
	var revs []rev
	for _, b := range slices.Sorted(maps.Keys(blobs)) {
		oid, err := core.ParseContentOID(b)
		if err != nil {
			return fmt.Errorf("reattach: anchor content %q: %w", b, err)
		}
		page := store.Page{Limit: store.MaxLimit}
		for {
			rows, next, err := p.d.Docs.RevisionsWithContent(ctx, oid, page)
			if err != nil {
				return fmt.Errorf("reattach: revisions of %s: %w", b, err)
			}
			for i := range rows {
				if _, ok := live[rows[i].Doc.String()]; ok {
					revs = append(revs, rev{rows[i].Doc.String(), rows[i]})
				}
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
	}
	if len(revs) == 0 {
		return nil
	}
	firstParent, reachable, err := p.lines(ctx, snap.Tip)
	if err != nil {
		return err
	}
	slices.SortFunc(revs, func(a, b rev) int {
		if c := a.r.CommitTime.Compare(b.r.CommitTime); c != 0 {
			return c
		}
		return compare(a.r.Commit.String(), b.r.Commit.String())
	})
	for i := range revs {
		r := &revs[i].r
		c := r.Commit.String()
		l := live[revs[i].doc]
		l.Revisions = append(l.Revisions, engine.Revision{
			Commit: c, ContentOID: r.Content.String(), Path: r.Path.String(),
			FirstParent: firstParent[c], Reachable: reachable[c],
		})
	}
	return nil
}

// lines returns the commits on the first-parent line of tip and those reachable from it, from the index's
// reachable commits (a commit the index does not have ends a line: a shallow boundary).
func (p *Pass) lines(ctx context.Context, tip core.ObjectID) (firstParent, reachable map[string]bool, err error) {
	parents := map[string][]string{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		cs, next, err := p.d.Index.Commits(ctx, page)
		if err != nil {
			return nil, nil, fmt.Errorf("reattach: commits: %w", err)
		}
		for i := range cs {
			ps := make([]string, len(cs[i].Commit.Parents))
			for j, par := range cs[i].Commit.Parents {
				ps[j] = par.String()
			}
			parents[cs[i].Commit.OID.String()] = ps
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	firstParent, reachable = map[string]bool{}, map[string]bool{}
	if tip.IsZero() {
		return firstParent, reachable, nil
	}
	for c := tip.String(); ; {
		ps, ok := parents[c]
		if !ok || firstParent[c] {
			break
		}
		firstParent[c] = true
		if len(ps) == 0 {
			break
		}
		c = ps[0]
	}
	queue := []string{tip.String()}
	for len(queue) > 0 {
		c := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		ps, ok := parents[c]
		if !ok || reachable[c] {
			continue
		}
		reachable[c] = true
		queue = append(queue, ps...)
	}
	return firstParent, reachable, nil
}
