package docs

import (
	"context"
	"fmt"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/store"
)

// Documents from the tip tree (ix-04, indexing-scale.md step 4; decisions/fp-40c-tip-tree-documents.md).
//
// A cold index publishes real documents, links and findings before it walks the history, which on a kernel-size
// repository takes far longer than reading the tip. RunTip reads the default snapshot's knowledge files and treats the
// tip commit as a shallow boundary (indexing-limits.md §7: "before the outline lands, the edge acts as a shallow
// boundary"): every document is a d_ document whose origin is the tip, exactly what a shallow clone at that commit
// gets. These ids are provisional: once the history backfill has run, the next Run recomputes from the whole history
// and a document's id becomes the commit that really added it. The rows are swapped in place (same path, same place
// in the list), and anything the ledger recorded against a tip-time id is re-attached to the real one by the
// re-attachment pass (exact step: same content), never left dangling. A document added by the tip commit itself
// keeps its id.

// RunTip writes the default snapshot's documents from the tip tree alone, replacing the first scan's provisional
// (p_) rows in place as Run does (onBatch as for RunBatched). It reads no history: the tip commit (which the git
// ingest stored first) is the only commit, and every knowledge file of the default snapshot whose content is stored
// is a document added there. Other snapshots are left as they are: their tips and merge bases need the history.
// The next Run always recomputes from scratch.
func (p *Pass) RunTip(ctx context.Context, onBatch func(ctx context.Context, rows int) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onBatch = onBatch
	defer func() { p.onBatch = nil }()
	clear(p.asked)
	p.st = nil // whatever happens here, the next Run reads the whole history
	snaps, err := p.snapshots(ctx)
	if err != nil {
		return err
	}
	def := defaultSnapshot(snaps)
	if def == nil || def.Key.Kind == store.SnapshotFolder || def.Tip.IsZero() {
		return nil
	}
	c, err := p.d.Index.Commit(ctx, def.Tip)
	if err != nil {
		return fmt.Errorf("docs: tip commit %s: %w", def.Tip, err)
	}
	boundary, err := p.tipCommit(ctx, &c, def.Key)
	if err != nil {
		return err
	}
	chain := []docid.Commit{boundary}
	in := &docid.Input{
		RepoID: p.d.RepoID.String(), Chain: chain, Shallow: true, Boundaries: []string{boundary.OID},
		Lineage: lineage.Detect(lineageCommits(chain), lineage.PartialClone, nil), // adds only: nothing to pair
	}
	res, err := docid.Build(in)
	if err != nil {
		return fmt.Errorf("docs: doc identity from the tip: %w", err)
	}
	sn := &snapSet{keys: map[string]store.SnapshotKey{}, pending: map[core.RepoPath]time.Time{}, fresh: map[core.RepoPath]bool{}}
	out, err := p.output(ctx, &res, def, sn)
	if err != nil {
		return err
	}
	next := &state{defaultKey: def.Key, tip: def.Tip, shallow: true, mode: lineage.PartialClone, chain: chain, out: out}
	if err := p.write(ctx, nil, next, sn); err != nil {
		return err
	}
	p.tipOnly = true
	p.log.InfoContext(ctx, "docs pass done from the tip tree", "repo", p.d.RepoID.String(), "documents", len(out.docs))
	return nil
}

// FromTip reports whether the stored documents came from the tip tree (RunTip) and no Run has replaced them with
// the documents of the whole history yet: their d_ ids are provisional.
func (p *Pass) FromTip() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tipOnly
}

// tipCommit is the tip as a shallow boundary: the commit's own facts, and an add of every knowledge file of the
// default snapshot (the tree, not the commit's diff against a parent the index does not hold yet).
func (p *Pass) tipCommit(ctx context.Context, c *store.StoredCommit, key store.SnapshotKey) (docid.Commit, error) {
	dc := docid.Commit{
		OID: c.Commit.OID.String(), CommitterTime: c.Commit.CommittedAt.Unix(), AuthorTime: c.Commit.AuthoredAt.Unix(),
		AuthorEmail: c.Commit.AuthorEmail, Agent: agentOf(c.Commit.AgentKind),
	}
	for _, par := range c.Commit.Parents {
		dc.Parents = append(dc.Parents, par.String())
	}
	for f, err := range p.d.Overlays.EffectiveFiles(ctx, key) {
		if err != nil {
			return docid.Commit{}, fmt.Errorf("docs: files of %s: %w", key.ViewID(), err)
		}
		if f.Kind != store.FileKnowledge || f.Status == store.FileTombstone || f.IgnoredUntracked || f.Content.IsZero() {
			continue
		}
		dc.Changes = append(dc.Changes, docid.Change{Change: lineage.Change{
			Status: lineage.Added, Path: f.Path.String(), Blob: f.Content.String(),
		}})
	}
	return dc, nil
}
