package docs

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// The first scan's provisional documents (§16: first useful UI <= 3 s; decisions/lead-86-live-first-scan.md).
//
// A cold index cannot know a document's identity before it has read the history: a d_ uid names the commit that added
// the document, and finding it is per-commit work, which the first scan must not do before it shows anything. So the
// first publish carries one provisional document (p_ uid, the id scheme of files git has not tracked) for every
// committed knowledge file of the default snapshot, with the title the content preview read from the file's first
// 4 KB. The documents pass later writes the real documents and swaps every row in place: same path, so same position
// in the list (the store pages by path); only the uid changes, from p_ to d_.
//
// Nothing here records a first sighting: the uid is stable for the life of the rows because they are replaced by the
// documents pass of the same run (or, after a crash, by the next cold documents pass, which deletes stored
// provisional documents it does not produce).

// ProvisionalFile is a committed knowledge file of the default snapshot.
type ProvisionalFile struct {
	Path    core.RepoPath
	Content core.ContentOID
}

// provisional is what WriteProvisional has written in this process and the documents pass has not replaced yet.
type provisional struct {
	key  store.SnapshotKey
	docs []store.DocumentRecord
	rows []store.SnapshotDocumentRecord
	seen map[core.RepoPath]bool
}

// ProvisionalKey returns the default snapshot a provisional stage writes, and whether there is one: the repository has
// a git default snapshot with a tip and no document stored yet (an index that already holds documents keeps showing
// them while it is brought up to date; a plain folder has no history to wait for).
func (p *Pass) ProvisionalKey(ctx context.Context) (store.SnapshotKey, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.st != nil {
		return store.SnapshotKey{}, false, nil
	}
	snaps, err := p.snapshots(ctx)
	if err != nil {
		return store.SnapshotKey{}, false, err
	}
	def := defaultSnapshot(snaps)
	if def == nil || def.Key.Kind == store.SnapshotFolder || def.Tip.IsZero() {
		return store.SnapshotKey{}, false, nil
	}
	have, _, err := p.d.Docs.Documents(ctx, store.Page{Limit: 1})
	if err != nil {
		return store.SnapshotKey{}, false, fmt.Errorf("docs: stored documents: %w", err)
	}
	return def.Key, len(have) == 0, nil
}

// WriteProvisional adds files (committed knowledge files of the key snapshot, whose contents are stored) to the
// provisional documents and writes all of them. Calls are cumulative: a repository with many documents calls it with
// growing batches, because the store replaces a document set as a whole.
func (p *Pass) WriteProvisional(ctx context.Context, key store.SnapshotKey, files []ProvisionalFile) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prov == nil || p.prov.key != key {
		p.prov = &provisional{key: key, seen: map[core.RepoPath]bool{}}
	}
	at := p.d.Clock.Now().UTC().Truncate(time.Millisecond) // whole milliseconds, which is what a p_ id hashes
	for _, f := range files {
		if p.prov.seen[f.Path] {
			continue
		}
		p.prov.seen[f.Path] = true
		uid := core.ProvisionalDocUID(p.d.RepoID.String(), f.Path, at)
		p.prov.docs = append(p.prov.docs, store.DocumentRecord{
			UID: uid, OriginPath: f.Path, AdapterID: p.d.AdapterFor(f.Path), Basis: store.LineageGit,
		})
		p.prov.rows = append(p.prov.rows, store.SnapshotDocumentRecord{
			Doc: uid, Path: f.Path, Content: f.Content, Status: store.FileClean, Diverges: store.DivergeNone,
		})
	}
	err := p.d.Docs.Update(ctx, func(tx store.DocumentTx) error {
		if err := tx.ReplaceDocuments(slices.Values(p.prov.docs)); err != nil {
			return err
		}
		return tx.ReplaceSnapshotDocuments(key, slices.Values(p.prov.rows))
	})
	if err != nil {
		p.prov = nil
		return fmt.Errorf("docs: provisional documents: %w", err)
	}
	return nil
}

// batchRows is the number of document rows the first batch of a swap publishes; every later batch doubles it, so the
// rows written again with each batch (the store replaces a set as a whole) stay linear in the total.
var batchRows = 500

// swapProvisional writes next.out over the provisional documents in place. Documents (all of them, plus the
// provisional ones still showing) and revisions go first, which the list does not show; then the default snapshot's
// rows in growing batches, each followed by onBatch (the caller publishes), each upserting real rows over their
// provisional ones (the store displaces the row at the same path) and keeping the others; last, the whole set, which
// sweeps what the real documents do not have, and the rest of the rows.
func (p *Pass) swapProvisional(ctx context.Context, next *state, sn *snapSet, known map[core.RepoPath]bool) error {
	out, prov := next.out, p.prov
	def := next.defaultKey
	final := slices.Clone(out.snaps[def])
	slices.SortFunc(final, func(a, b store.SnapshotDocumentRecord) int { return a.Path.Compare(b.Path) })

	have := map[string]bool{}
	for i := range out.docs {
		have[out.docs[i].UID.String()] = true
	}
	var extra []store.DocumentRecord
	for i := range prov.docs {
		if !have[prov.docs[i].UID.String()] {
			extra = append(extra, prov.docs[i])
		}
	}
	err := p.d.Docs.Update(ctx, func(tx store.DocumentTx) error {
		if err := tx.ReplaceDocuments(func(yield func(store.DocumentRecord) bool) {
			for _, s := range [][]store.DocumentRecord{out.docs, extra} {
				for i := range s {
					if !yield(s[i]) {
						return
					}
				}
			}
		}); err != nil {
			return err
		}
		if err := tx.PutRevisions(changedRevisions(nil, out)); err != nil {
			return err
		}
		return tx.ReplaceBursts(out.bursts)
	})
	if err != nil {
		return err
	}
	for end := batchRows; end < len(final); end *= 2 {
		covered := map[core.RepoPath]bool{}
		for i := range final[:end] {
			covered[final[i].Path] = true
		}
		rows := func(yield func(store.SnapshotDocumentRecord) bool) {
			for i := range final[:end] {
				if !yield(final[i]) {
					return
				}
			}
			for i := range prov.rows {
				if !covered[prov.rows[i].Path] && !yield(prov.rows[i]) {
					return
				}
			}
		}
		err := p.d.Docs.Update(ctx, func(tx store.DocumentTx) error { return tx.ReplaceSnapshotDocuments(def, rows) })
		if err != nil {
			return err
		}
		if p.onBatch != nil {
			if err := p.onBatch(ctx, end); err != nil {
				return err
			}
		}
	}
	return p.d.Docs.Update(ctx, func(tx store.DocumentTx) error {
		if err := tx.ReplaceDocuments(slices.Values(out.docs)); err != nil {
			return err
		}
		return p.writeRest(tx, out, sn, known, final)
	})
}

// writeRest writes the rows a swap leaves for last: the default snapshot's whole set, the other snapshots, the
// lineage edges and the first sightings.
func (p *Pass) writeRest(tx store.DocumentTx, out *output, sn *snapSet, known map[core.RepoPath]bool, final []store.SnapshotDocumentRecord) error {
	for _, key := range out.snapKeys {
		var rows iter.Seq[store.SnapshotDocumentRecord] = slices.Values(out.snaps[key])
		if key == out.snapKeys[0] {
			rows = slices.Values(final)
		}
		if err := tx.ReplaceSnapshotDocuments(key, rows); err != nil {
			return err
		}
	}
	if err := tx.ReplaceLineageEdges(slices.Values(out.edges)); err != nil {
		return err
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
}
