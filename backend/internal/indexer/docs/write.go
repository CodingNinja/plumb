package docs

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"reflect"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// write stores next.out. Against prev (the last run's rows, nil for a recompute) only what differs is written;
// a recompute writes everything. A stored revision the new rows do not have can only go with its document, so such
// documents are first removed and then written again, in the same Update.
func (p *Pass) write(ctx context.Context, prev, next *state, sn *snapSet) error {
	out := next.out
	var old *output
	var dirty map[string]bool
	var known map[core.RepoPath]bool // paths whose first sighting may be stored
	if prev == nil {
		var err error
		if dirty, known, err = p.storedDiff(ctx, out); err != nil {
			return err
		}
	} else {
		old = prev.out
		known = old.pending
		dirty = map[string]bool{}
		for k := range old.revs {
			if _, ok := out.revs[k]; !ok && out.hasDoc(k.doc) {
				dirty[k.doc] = true
			}
		}
		if len(dirty) > 0 {
			old = nil // the removal takes memberships and burst links with it: write everything again
		}
	}
	if prev == nil && p.prov != nil && len(dirty) == 0 && p.prov.key == next.defaultKey {
		err := p.swapProvisional(ctx, next, sn, known)
		p.prov = nil
		return err
	}
	all := old == nil
	return p.d.Docs.Update(ctx, func(tx store.DocumentTx) error {
		if len(dirty) > 0 {
			if err := tx.ReplaceDocuments(func(yield func(store.DocumentRecord) bool) {
				for i := range out.docs {
					if !dirty[out.docs[i].UID.String()] && !yield(out.docs[i]) {
						return
					}
				}
			}); err != nil {
				return err
			}
		}
		if all || !reflect.DeepEqual(old.docs, out.docs) {
			if err := tx.ReplaceDocuments(slices.Values(out.docs)); err != nil {
				return err
			}
		}
		if err := tx.PutRevisions(changedRevisions(old, out)); err != nil {
			return err
		}
		if all || !reflect.DeepEqual(old.bursts, out.bursts) {
			if err := tx.ReplaceBursts(out.bursts); err != nil {
				return err
			}
		}
		for _, key := range out.snapKeys {
			if all || !reflect.DeepEqual(old.snaps[key], out.snaps[key]) {
				if err := tx.ReplaceSnapshotDocuments(key, slices.Values(out.snaps[key])); err != nil {
					return err
				}
			}
		}
		if all || !reflect.DeepEqual(old.edges, out.edges) {
			if err := tx.ReplaceLineageEdges(slices.Values(out.edges)); err != nil {
				return err
			}
		}
		for _, rp := range sortedPaths(sn.fresh) {
			if err := tx.RecordFirstSeen(rp, sn.pending[rp]); err != nil {
				return err
			}
		}
		for _, rp := range sortedPaths(known) {
			if !out.pending[rp] {
				if err := tx.ForgetFirstSeen(rp); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// changedRevisions yields, in chain order, the revisions old does not have as they are now (all if old is nil).
func changedRevisions(old, out *output) iter.Seq[store.RevisionRecord] {
	return func(yield func(store.RevisionRecord) bool) {
		for _, k := range out.revOrder {
			r := out.revs[k]
			if old != nil {
				if o, ok := old.revs[k]; ok && reflect.DeepEqual(o, r) {
					continue
				}
			}
			if !yield(r) {
				return
			}
		}
	}
}

// storedDiff reads what a recompute must undo: the stored documents whose stored revisions the new rows do not
// have (dirty), and the paths of the stored provisional documents (whose first sighting goes once they are
// committed or deleted).
func (p *Pass) storedDiff(ctx context.Context, out *output) (dirty map[string]bool, known map[core.RepoPath]bool, err error) {
	dirty, known = map[string]bool{}, map[core.RepoPath]bool{}
	keep := map[string]map[string]bool{}
	for k := range out.revs {
		if keep[k.doc] == nil {
			keep[k.doc] = map[string]bool{}
		}
		keep[k.doc][k.commit] = true
	}
	page := store.Page{Limit: store.MaxLimit}
	for {
		docs, next, err := p.d.Docs.Documents(ctx, page)
		if err != nil {
			return nil, nil, fmt.Errorf("docs: stored documents: %w", err)
		}
		for i := range docs {
			d := &docs[i]
			if d.UID.Kind() == core.DocProvisional {
				known[d.OriginPath] = true
			}
			if !out.hasDoc(d.UID.String()) {
				continue // ReplaceDocuments deletes it with its revisions
			}
			stale, err := p.staleRevisions(ctx, d.UID, keep[d.UID.String()])
			if err != nil {
				return nil, nil, err
			}
			if stale {
				dirty[d.UID.String()] = true
			}
		}
		if next == "" {
			return dirty, known, nil
		}
		page.Cursor = next
	}
}

func (p *Pass) staleRevisions(ctx context.Context, uid core.DocUID, keep map[string]bool) (bool, error) {
	page := store.Page{Limit: store.MaxLimit}
	for {
		revs, next, err := p.d.Docs.Revisions(ctx, uid, page)
		if err != nil {
			return false, fmt.Errorf("docs: stored revisions of %s: %w", uid, err)
		}
		for i := range revs {
			if !keep[revs[i].Commit.String()] {
				return true, nil
			}
		}
		if next == "" {
			return false, nil
		}
		page.Cursor = next
	}
}

func sortedPaths(m map[core.RepoPath]bool) []core.RepoPath {
	return slices.SortedFunc(maps.Keys(m), core.RepoPath.Compare)
}
