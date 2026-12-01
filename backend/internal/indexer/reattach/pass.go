package reattach

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	engine "plumb.app/backend/internal/engines/reattach"
	"plumb.app/backend/internal/store"
)

// Deps are the pass's collaborators. The index stores belong to the repository named by RepoID.
type Deps struct {
	RepoID repo.RepoID
	// Org is the repository's organisation, which the ledger's alias unit requires.
	Org     actor.OrgID
	Index   store.IndexReader
	Docs    store.DocumentReader
	Content store.ContentReader
	Ledger  store.DocIdentityLedger
	// Now stamps anchors (CaptureAnchors); nil means time.Now.
	Now    func() time.Time
	Logger *slog.Logger
	// HistoryDeepened is true when this run is the history backfill: ids made from the tip tree alone are being
	// replaced by the real ones (decisions/fp-40c-tip-tree-documents.md).
	HistoryDeepened bool
}

// Result is what one Run found. Attached rows were written; Ties and Orphans were not (a tie is a question for a
// person and an orphan waits for its document: neither is ever written or deleted here).
type Result struct {
	Attached []store.Alias
	Ties     []engine.Tie
	Orphans  []engine.Orphan
}

// Pass is the re-attachment pass of one repository. Runs are serialised.
type Pass struct {
	d   Deps
	log *slog.Logger
	mu  sync.Mutex
}

// New returns the pass.
func New(d *Deps) (*Pass, error) {
	if d == nil || d.Index == nil || d.Docs == nil || d.Content == nil || d.Ledger == nil {
		return nil, errors.New("reattach: Index, Docs, Content and Ledger are required")
	}
	p := &Pass{d: *d, log: d.Logger}
	if p.log == nil {
		p.log = slog.New(slog.DiscardHandler)
	}
	if p.d.Now == nil {
		p.d.Now = time.Now
	}
	return p, nil
}

// Run re-attaches the ledger's unmatched document ids as of asOf. A run with nothing unmatched reads the ledger
// and the document ids only. A second run finds the aliases the first wrote and writes nothing new.
func (p *Pass) Run(ctx context.Context, asOf time.Time) (Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	anchors, err := p.anchorsByDoc(ctx)
	if err != nil {
		return Result{}, err
	}
	aliased, err := p.aliased(ctx)
	if err != nil {
		return Result{}, err
	}
	docs, err := p.documents(ctx)
	if err != nil {
		return Result{}, err
	}
	var unmatched []engine.Unmatched
	for _, uid := range slices.Sorted(maps.Keys(anchors)) {
		if _, in := docs[uid]; in || aliased[uid] {
			continue
		}
		u := engine.Unmatched{DocID: uid}
		for i := range anchors[uid] {
			u.Anchors = append(u.Anchors, toEngineAnchor(&anchors[uid][i]))
		}
		unmatched = append(unmatched, u)
	}
	if len(unmatched) == 0 {
		return Result{}, nil
	}
	in, err := p.input(ctx, asOf, unmatched, docs)
	if err != nil {
		return Result{}, err
	}
	out, err := engine.Run(in)
	if err != nil {
		return Result{}, fmt.Errorf("reattach: engine: %w", err)
	}
	res := Result{Ties: out.Ties, Orphans: out.Orphans}
	rows := make([]store.Alias, 0, len(out.Aliases))
	for i := range out.Aliases {
		a, err := toStoreAlias(&out.Aliases[i])
		if err != nil {
			return Result{}, err
		}
		rows = append(rows, a)
	}
	if len(rows) > 0 {
		err = p.d.Ledger.UpdateAliases(ctx, p.d.RepoID, p.d.Org, func(tx store.AliasTx) error {
			for i := range rows {
				if err := tx.Add(&rows[i]); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return Result{}, fmt.Errorf("reattach: write aliases: %w", err)
		}
	}
	res.Attached = rows
	p.log.DebugContext(ctx, "reattach pass", "unmatched", len(unmatched), "attached", len(rows),
		"ties", len(res.Ties), "orphans", len(res.Orphans))
	return res, nil
}

// anchorsByDoc reads every anchor of the repository, grouped by document id, oldest first within a document.
func (p *Pass) anchorsByDoc(ctx context.Context) (map[string][]store.Anchor, error) {
	out := map[string][]store.Anchor{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := p.d.Ledger.Anchors(ctx, p.d.RepoID, page)
		if err != nil {
			return nil, fmt.Errorf("reattach: read anchors: %w", err)
		}
		for i := range rows {
			out[rows[i].Doc.String()] = append(out[rows[i].Doc.String()], rows[i])
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// aliased returns the set of document ids that already are an alias.
func (p *Pass) aliased(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := p.d.Ledger.Aliases(ctx, p.d.RepoID, page)
		if err != nil {
			return nil, fmt.Errorf("reattach: read aliases: %w", err)
		}
		for i := range rows {
			out[rows[i].Doc.String()] = true
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// documents returns every document of the index by id.
func (p *Pass) documents(ctx context.Context) (map[string]store.DocumentRecord, error) {
	out := map[string]store.DocumentRecord{}
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := p.d.Docs.Documents(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("reattach: read documents: %w", err)
		}
		for i := range rows {
			out[rows[i].UID.String()] = rows[i]
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func toEngineAnchor(a *store.Anchor) engine.Anchor {
	return engine.Anchor{
		Path: a.Path.String(), ContentOID: a.ContentOID.String(), NormalizedSHA256: a.NormalizedSHA256,
		MinHash: signature(a.MinHash), CapturedAt: a.CapturedAt.UnixMilli(),
	}
}

// signature copies a stored prefix; a value of any other length is "no signature" (all zero).
func signature(v []uint32) engine.Signature {
	var s engine.Signature
	if len(v) == len(s) {
		copy(s[:], v)
	}
	return s
}

func toStoreAlias(a *engine.Alias) (store.Alias, error) {
	from, err := core.ParseDocUID(a.Alias)
	if err != nil {
		return store.Alias{}, fmt.Errorf("reattach: engine alias %q: %w", a.Alias, err)
	}
	to, err := core.ParseDocUID(a.Canonical)
	if err != nil {
		return store.Alias{}, fmt.Errorf("reattach: engine canonical %q: %w", a.Canonical, err)
	}
	return store.Alias{
		Doc: from, Canonical: to, Reason: store.AliasReason(a.Reason), Method: store.AliasMethod(a.Method),
		At: time.UnixMilli(a.At).UTC(),
	}, nil
}
