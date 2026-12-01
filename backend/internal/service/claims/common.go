package claims

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
	mdrender "plumb.app/backend/internal/markdown/render"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const version = "1"

var errNoEngineStores = errors.New("claims: the runtime does not serve engine stores")

// claimReader is the repository's ClaimReader, reached on its index handle.
func claimReader(r kit.Repo) (store.ClaimReader, error) {
	cr, ok := kit.As[store.ClaimReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no ClaimReader on the index of %s", errNoEngineStores, r.ID())
	}
	return cr, nil
}

// subsystemReader is the repository's SubsystemReader, reached on its index handle.
func subsystemReader(r kit.Repo) (store.SubsystemReader, error) {
	sr, ok := kit.As[store.SubsystemReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no SubsystemReader on the index of %s", errNoEngineStores, r.ID())
	}
	return sr, nil
}

// decisionReader is the repository's DecisionReader, reached on its index handle.
func decisionReader(r kit.Repo) (store.DecisionReader, error) {
	dr, ok := kit.As[store.DecisionReader](r.Index())
	if !ok {
		return nil, fmt.Errorf("%w: no DecisionReader on the index of %s", errNoEngineStores, r.ID())
	}
	return dr, nil
}

// ledgerSnapshot reads the repository's ledger rows as one value.
func ledgerSnapshot(ctx context.Context, rt kit.Runtime, id repo.RepoID) (*ledgerview.Snapshot, error) {
	lr, ok := kit.As[store.LedgerSnapshotReader](rt.Ledger())
	if !ok {
		return nil, fmt.Errorf("%w: the ledger is not a LedgerSnapshotReader", errNoEngineStores)
	}
	return lr.Snapshot(ctx, id)
}

// docIn is the document uid as the snapshot shows it: the record at the newest of its paths that still holds it.
func docIn(ctx context.Context, r kit.Repo, snap *store.Snapshot, uid core.DocUID) (store.SnapshotDocumentRecord, error) {
	return kit.DocumentIn(ctx, r.Readers().Documents, snap.Key, uid)
}

// docBytes reads the bytes of the document's content: the stored blob, else the worktree file when it still hashes
// to the content.
func docBytes(ctx context.Context, r kit.Repo, snap *store.Snapshot, rec *store.SnapshotDocumentRecord) ([]byte, error) {
	blob, av, err := r.Source().ReadBlob(ctx, rec.Content)
	if err != nil {
		return nil, err
	}
	data := blob.Data
	if av != repo.Present {
		if data, av, err = r.Source().ReadFile(ctx, snap.Key.Name, rec.Path); err != nil {
			return nil, err
		}
		if av != repo.Present || core.HashBlob(rec.Content.Algo(), data) != rec.Content {
			return nil, fmt.Errorf("%w: %s", kit.ErrBlobUnavailable, rec.Path)
		}
	}
	return data, nil
}

// rendered is a document's bytes and its top-level render blocks.
type rendered struct {
	data   []byte
	blocks []gen.RenderBlock
}

// render parses and renders the document's content, to anchor pins to its blocks.
func render(ctx context.Context, r kit.Repo, snap *store.Snapshot, rec *store.SnapshotDocumentRecord) (*rendered, error) {
	data, err := docBytes(ctx, r, snap, rec)
	if err != nil {
		return nil, err
	}
	path := rec.Path.String()
	parsed, err := parse.Parse(ctx, data, parse.Options{Path: path})
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	page, err := mdrender.Build(ctx, parsed, &mdrender.Options{
		DocUID: rec.Doc.String(), ContentOID: rec.Content.String(), Path: path,
		Resolve: func(*doc.Link) gen.LinkResolution { return gen.LinkResolution{Status: gen.LinkStatusOk} },
	})
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", path, err)
	}
	return &rendered{data: data, blocks: page.Blocks}, nil
}

// blockAtOffset is the id of the top-level block that holds the byte offset, or the last block that starts before it.
func (rd *rendered) blockAtOffset(off int) string {
	id := ""
	for i := range rd.blocks {
		if int(rd.blocks[i].Range.StartOffset) > off {
			break
		}
		id = rd.blocks[i].ID
	}
	return id
}

// rangeOf is the source range of bytes start..end of data (end exclusive), with 1-based lines and columns.
func rangeOf(data []byte, start, end int) gen.SourceRange {
	start = max(0, min(start, len(data)))
	end = max(start, min(end, len(data)))
	line := func(off int) (int64, int64) {
		n := int64(bytes.Count(data[:off], []byte{'\n'}) + 1)
		return n, int64(off - (bytes.LastIndexByte(data[:off], '\n') + 1) + 1)
	}
	sl, sc := line(start)
	el, ec := line(end)
	return gen.SourceRange{
		StartLine: sl, StartColumn: sc, EndLine: el, EndColumn: ec, StartOffset: int64(start), EndOffset: int64(end),
	}
}

// basisOf is the protocol basis of an engine basis; an unknown one is "unknown", never a guess.
func basisOf(b engine.Basis) gen.Basis {
	switch b {
	case engine.Observed:
		return gen.BasisObserved
	case engine.Inferred:
		return gen.BasisInferred
	case engine.Hypothesis:
		return gen.BasisHypothesis
	case engine.Attested:
		return gen.BasisAttested
	case engine.Judged:
		return gen.BasisJudged
	}
	return gen.BasisUnknown
}

// ref is the key of a claim inside one document's rows.
type ref struct {
	key     string
	ordinal int
}

func refOf(c store.ClaimRef) ref { return ref{c.ClaimKey, c.Ordinal} }

// allPages calls fn for each page of a list until it has no next cursor.
func allPages[T any](fn func(store.Page) ([]T, store.Cursor, error)) ([]T, error) {
	var out []T
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := fn(page)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// claimsOf lists every claim of the document's content, in ordinal order.
func claimsOf(ctx context.Context, cr store.ClaimReader, content core.ContentOID, d core.DocUID) ([]store.ClaimRecord, error) {
	return allPages(func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
		return cr.ClaimsOfDoc(ctx, content, d, p)
	})
}

// states are the stored states and refutation matches of one document's claims in one snapshot.
type states struct {
	state    map[ref]store.ClaimStateRecord
	refuted  map[ref]store.ClaimRefutation
	computed bool // some state row exists: the claim state engine has run for the document
}

func loadStates(ctx context.Context, cr store.ClaimReader, key store.SnapshotKey, d core.DocUID) (*states, error) {
	st := &states{state: map[ref]store.ClaimStateRecord{}, refuted: map[ref]store.ClaimRefutation{}}
	rows, err := allPages(func(p store.Page) ([]store.ClaimStateRecord, store.Cursor, error) {
		return cr.States(ctx, key, store.ClaimStateFilter{Doc: d}, p)
	})
	if err != nil {
		return nil, err
	}
	for i := range rows {
		st.state[refOf(rows[i].Claim)] = rows[i]
	}
	st.computed = len(rows) > 0
	refs, err := allPages(func(p store.Page) ([]store.ClaimRefutation, store.Cursor, error) { return cr.Refutations(ctx, key, p) })
	if err != nil {
		return nil, err
	}
	for i := range refs {
		if refs[i].Claim.Doc == d {
			if _, dup := st.refuted[refOf(refs[i].Claim)]; !dup {
				st.refuted[refOf(refs[i].Claim)] = refs[i]
			}
		}
	}
	return st, nil
}

// statusOf is the displayed status of a claim: refuted when a refutation matches, else the state the engine stored,
// else "ai_unchecked", the wire name of "not checked yet": the claim was extracted (deterministically, by the claims
// engine, not by an AI) and no claim state has been computed for it. The name is historical (protocol catalogue,
// APP_DESIGN 5.7.6); clients must word it "Not checked yet" and never as AI output.
func (st *states) statusOf(c *store.ClaimRecord) (gen.ClaimStatus, gen.Basis) {
	k := ref{c.ClaimKey, c.Ordinal}
	if _, ok := st.refuted[k]; ok {
		return gen.ClaimStatusRefuted, gen.BasisJudged
	}
	s, ok := st.state[k]
	if !ok {
		return gen.ClaimStatusAiUnchecked, basisOf(c.Basis)
	}
	return statusOfState(s.State), basisOf(s.Basis)
}

func statusOfState(s store.ClaimState) gen.ClaimStatus {
	switch s {
	case store.StateSupported, store.StateVerified:
		return gen.ClaimStatusSupported
	case store.StateDrifted:
		return gen.ClaimStatusEvidenceChanged
	case store.StateContradicted:
		return gen.ClaimStatusContradicted
	}
	return gen.ClaimStatusUnsupported
}

// strengthOf is the protocol assertion strength: asserted, or hedged for hedged and speculative claims.
func strengthOf(a store.Assertion) gen.AssertionStrength {
	if a == store.AssertionAsserted {
		return gen.AssertionStrengthAsserted
	}
	return gen.AssertionStrengthHedged
}

// snapshots lists the non-evicted snapshots, the default first.
func snapshots(ctx context.Context, r kit.Repo) ([]store.Snapshot, error) {
	all, err := allPages(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return r.Index().Snapshots(ctx, p) })
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(s store.Snapshot) bool { return s.State == store.SnapshotEvicted })
	slices.SortStableFunc(all, func(a, b store.Snapshot) int {
		switch {
		case a.Default && !b.Default:
			return -1
		case b.Default && !a.Default:
			return 1
		}
		return 0
	})
	return all, nil
}
