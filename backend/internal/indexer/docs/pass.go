package docs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/docid"
	"plumb.app/backend/internal/engines/lineage"
	"plumb.app/backend/internal/store"
)

// Signals returns the lineage signals (MinHash, H1) of one blob; ok is false when nothing can be known about it.
// The pipeline backs it with the content pass, so the historical blobs of delete+add pairs are extracted on demand.
type Signals func(ctx context.Context, blob core.ContentOID) (sig lineage.Signal, ok bool, err error)

// DocumentStore is the document store the pass reads and writes.
type DocumentStore interface {
	store.DocumentReader
	store.DocumentWriter
}

// Deps is what a Pass needs. Signals and Logger may be nil; everything else is required.
type Deps struct {
	RepoID   repo.RepoID
	Index    store.IndexReader
	Content  store.ContentReader
	Overlays store.OverlayReader
	Docs     DocumentStore
	// Signals is nil in partial clones (lineage then pairs equal blob oids only).
	Signals Signals
	// AdapterFor names the adapter that reads a knowledge file at path (documents.adapter_id).
	AdapterFor func(path core.RepoPath) string
	// Clock stamps the first sighting of an uncommitted path (p_ ids).
	Clock  clock.Clock
	Logger *slog.Logger
}

// Pass is the documents pass of one repository. Run is safe to call from several goroutines; runs are serialised.
type Pass struct {
	d   Deps
	log *slog.Logger

	mu sync.Mutex
	// st is what the last successful run computed and wrote; nil before the first run and after a failed write,
	// which makes the next run recompute and rewrite from scratch.
	st *state
	// lastCold and lastAppended say how the last successful run went (logged; tests read them).
	lastCold     bool
	lastAppended int
	// sigs caches Signals answers across runs; blobs never change.
	sigs map[string]sigAnswer
	// asked holds every blob the last run asked Signals about, cached or not (Asked).
	asked map[string]bool
	// prov is the provisional documents of the first scan (WriteProvisional) the next run replaces in place.
	prov *provisional
	// onBatch, set for the length of a RunBatched, is called after each batch of document rows a swap commits.
	onBatch func(ctx context.Context, rows int) error
	// tipOnly says the stored documents are RunTip's (provisional d_ ids, no history read); a successful Run clears it.
	tipOnly bool
}

type sigAnswer struct {
	sig lineage.Signal
	ok  bool
}

// New checks deps and returns a Pass.
func New(d *Deps) (*Pass, error) {
	switch {
	case d.RepoID.IsZero():
		return nil, errors.New("docs: a pass needs a repository id")
	case d.Index == nil || d.Content == nil || d.Overlays == nil || d.Docs == nil:
		return nil, errors.New("docs: a pass needs the index, content, overlay and document stores")
	case d.AdapterFor == nil:
		return nil, errors.New("docs: a pass needs AdapterFor")
	case d.Clock == nil:
		return nil, errors.New("docs: a pass needs a clock")
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Pass{d: *d, log: log, sigs: map[string]sigAnswer{}, asked: map[string]bool{}}, nil
}

// state is one run's result, kept so the next run can work incrementally.
type state struct {
	defaultKey store.SnapshotKey
	tip        core.ObjectID
	shallow    bool
	mode       lineage.Mode
	chain      []docid.Commit
	// ancestors holds every commit reachable from tip (all parents): what "not on the default branch" excludes.
	ancestors map[string]bool
	out       *output
}

// Run brings the repository's document rows up to date with the index. When the tip the last run processed is a
// first-parent ancestor of the default snapshot's tip, only the appended commits are read and only what changed is
// written; otherwise (first run, rewrite, force-push, unshallow, a new default branch) the repository is recomputed
// from scratch. Both give the rows a cold run gives.
func (p *Pass) Run(ctx context.Context) error { return p.RunBatched(ctx, nil) }

// RunBatched is Run for the first scan: when WriteProvisional wrote provisional documents, the real documents replace
// them in place and onBatch is called after each batch of rows that committed (about every 500 rows, then doubling:
// the store replaces a set as a whole), so the caller can publish while the pass is still writing. onBatch may be nil.
func (p *Pass) RunBatched(ctx context.Context, onBatch func(ctx context.Context, rows int) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onBatch = onBatch
	defer func() { p.onBatch = nil }()
	clear(p.asked)
	rec, err := p.d.Index.Repository(ctx)
	if err != nil {
		return fmt.Errorf("docs: repository: %w", err)
	}
	snaps, err := p.snapshots(ctx)
	if err != nil {
		return err
	}
	def := defaultSnapshot(snaps)
	if def != nil && def.Key.Kind == store.SnapshotFolder {
		return p.runFolder(ctx, def)
	}
	if def == nil || def.Tip.IsZero() {
		p.log.InfoContext(ctx, "docs pass: no default snapshot with a tip, nothing to do", "repo", p.d.RepoID.String())
		return nil
	}
	mode := lineage.Normal
	if rec.Facts.PartialClone || p.d.Signals == nil {
		mode = lineage.PartialClone
	}
	prev := p.st
	if prev != nil && (prev.defaultKey != def.Key || prev.shallow != rec.Facts.Shallow || prev.mode != mode) {
		prev = nil
	}
	if prev != nil && rec.Facts.Shallow {
		moved, err := p.boundaryMoved(ctx, prev.chain)
		if err != nil {
			return err
		}
		if moved {
			prev = nil
		}
	}
	h, err := p.history(ctx, def.Tip, rec.Facts.Shallow, prev)
	if err != nil {
		return err
	}
	if h.cold {
		prev = nil
	}
	next := &state{
		defaultKey: def.Key, tip: def.Tip, shallow: rec.Facts.Shallow, mode: mode, chain: h.chain,
		ancestors: h.ancestors,
	}
	var sigErr error
	sig := p.signals(ctx, mode, &sigErr)
	in := &docid.Input{RepoID: p.d.RepoID.String(), Chain: h.chain, Shallow: rec.Facts.Shallow}
	if rec.Facts.Shallow {
		in.Boundaries = boundaries(h.chain)
	}
	lc := lineageCommits(h.chain)
	in.Lineage = lineage.Detect(lc, mode, restrict(sig, lc))
	if sigErr != nil {
		return fmt.Errorf("docs: lineage signals: %w", sigErr)
	}
	sn, err := p.snapshotInputs(ctx, snaps, def, next, h, mode, sig)
	if err != nil {
		return err
	}
	if sigErr != nil {
		return fmt.Errorf("docs: snapshot lineage signals: %w", sigErr)
	}
	in.Snapshots = sn.inputs
	res, err := docid.Build(in)
	if err != nil {
		return fmt.Errorf("docs: doc identity: %w", err)
	}
	out, err := p.output(ctx, &res, def, sn)
	if err != nil {
		return err
	}
	next.out = out
	if err := p.write(ctx, prev, next, sn); err != nil {
		p.st = nil
		return err
	}
	p.st, p.lastCold, p.lastAppended, p.tipOnly = next, prev == nil, len(h.chain)-h.fresh, false
	p.log.InfoContext(ctx, "docs pass done", "repo", p.d.RepoID.String(), "cold", prev == nil,
		"commits", len(h.chain), "appended", len(h.chain)-h.fresh, "documents", len(out.docs))
	return nil
}

// Asked returns, sorted, the blobs the last run asked lineage signals about (cached answers included): the
// historical blobs a cold run of the same state extracts on demand, which the pipeline keeps when it drops
// unreferenced contents (decisions/m3b-27-path-independent-content.md).
func (p *Pass) Asked() []core.ContentOID {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]core.ContentOID, 0, len(p.asked))
	for blob := range p.asked {
		if oid, err := core.ParseContentOID(blob); err == nil {
			out = append(out, oid)
		}
	}
	slices.SortFunc(out, core.ContentOID.Compare)
	return out
}

// signals adapts Deps.Signals to the engines' lookup, caching answers; the first error is kept in errp and makes
// every later lookup report nothing.
func (p *Pass) signals(ctx context.Context, mode lineage.Mode, errp *error) lineage.Signals {
	if mode == lineage.PartialClone {
		return nil
	}
	return func(blob string) (lineage.Signal, bool) {
		p.asked[blob] = true
		if a, ok := p.sigs[blob]; ok {
			return a.sig, a.ok
		}
		if *errp != nil {
			return lineage.Signal{}, false
		}
		oid, err := core.ParseContentOID(blob)
		if err != nil {
			*errp = fmt.Errorf("blob %q: %w", blob, err)
			return lineage.Signal{}, false
		}
		s, ok, err := p.d.Signals(ctx, oid)
		if err != nil {
			*errp = fmt.Errorf("blob %s: %w", blob, err)
			return lineage.Signal{}, false
		}
		p.sigs[blob] = sigAnswer{sig: s, ok: ok}
		return s, ok
	}
}

// snapshots lists the snapshots the pass maintains: every snapshot except evicted ones (lead-85: a merged, clean
// worktree is kept as a lightweight evicted row with no documents; writing its documents made a telltale cold index
// do ~77 snapshots' work instead of 20).
func (p *Pass) snapshots(ctx context.Context) ([]store.Snapshot, error) {
	var out []store.Snapshot
	page := store.Page{Limit: store.MaxLimit}
	for {
		s, next, err := p.d.Index.Snapshots(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("docs: snapshots: %w", err)
		}
		for i := range s {
			if s[i].State != store.SnapshotEvicted {
				out = append(out, s[i])
			}
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func defaultSnapshot(snaps []store.Snapshot) *store.Snapshot {
	for i := range snaps {
		if snaps[i].Default {
			return &snaps[i]
		}
	}
	return nil
}
