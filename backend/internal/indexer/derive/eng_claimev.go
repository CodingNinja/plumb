package derive

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/claimev"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(claimevEngine{})
	Register(claimStatesEngine{})
	RegisterRules(claimev.Rules)
}

// symbolPage bounds the symbols one name lookup reads (S10): a name with more symbols than this in the whole
// index links to the first ones only; such a name is ambiguous anyway (confidence 0.7).
const symbolPage = 200

// evidenceColumns are the evidence table columns the engines of this file write.
var evidenceColumns = []engine.Column{
	"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid", "evidence.commit_oid",
	"evidence.symbol_key", "evidence.start_line", "evidence.end_line", "evidence.excerpt", "evidence.detail",
	"evidence.layer", "evidence.rule_id",
}

// claimevEngine is the L1 evidence linker (rule claims.evidence@1, APP_DESIGN §10.9, engines/claimev). It reads the
// claims the claims engine wrote, the symbol index, the snapshot's files, the facts and the bytes of the document's
// direct dependency files (through Env.Extractor: RepoSource has no git grep, S27) and writes claim_evidence rows
// of layer L1. A document is redone when it is dirty or one of its direct dependency files is.
type claimevEngine struct{}

// Spec implements Engine.
func (claimevEngine) Spec() engine.Spec {
	writes := append([]engine.Column{
		"claim_evidence.claim_id", "claim_evidence.snapshot_id", "claim_evidence.evidence_id", "claim_evidence.stance",
		"claim_evidence.tier", "claim_evidence.confidence",
	}, evidenceColumns...)
	return engine.Spec{
		Name: "claimev", Pack: engine.PackCore, Version: 1, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_files.path", "snapshot_files.content_oid",
			"claims.doc_id", "claims.claim_key", "claims.text", "claims.checkable_tokens", "claims.start_byte",
			"code_symbols.name", "code_symbols.qualified_name", "code_symbols.kind", "code_symbols.start_line",
			"code_symbols.end_line", "code_symbols.signature_hash", "facts.key", "facts.value", "facts.source_path",
			"facts.source_line",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.layer",
		},
		Writes:      writes,
		Rules:       []engine.RuleID{claimev.RuleEvidence},
		SharedReads: []engine.RuleID{refs.RuleLinks},
	}
}

// Run implements Engine.
func (claimevEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Overlays == nil || env.Contents == nil || env.Graph == nil || env.Extractor == nil ||
		env.IndexDB == nil {
		return fmt.Errorf("%w: claimev needs the Documents, Overlays, Contents, Graph, Extractor and IndexDB", ErrInput)
	}
	claimStore, err := index.NewClaims(env.IndexDB, env.RepoID.String(), index.WithFullOverlayEvidence(env.FullOverlays))
	if err != nil {
		return fmt.Errorf("claimev: %w", err)
	}
	b, err := newLinkBuild(ctx, env)
	if err != nil {
		return err
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("claimev: documents: %w", err)
	}
	type docEvidence struct {
		ref  store.ClaimRef
		rows []store.ClaimEvidenceRecord
	}
	var out []docEvidence
	for i := range docs {
		d := &docs[i]
		deps, err := b.directDeps(d)
		if err != nil {
			return err
		}
		if !env.Dirty.HasDoc(d.Doc) && !slices.ContainsFunc(deps, func(f store.SnapshotFile) bool { return env.Dirty.HasFile(f.Path) }) {
			continue
		}
		claims, err := pageAll(func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return claimStore.ClaimsOfDoc(ctx, d.Content, d.Doc, p)
		})
		if err != nil {
			return fmt.Errorf("claimev: claims of %s: %w", d.Path, err)
		}
		if len(claims) == 0 {
			continue
		}
		hits, err := b.literalHits(claims, deps)
		if err != nil {
			return err
		}
		for j := range claims {
			c := &claims[j]
			toks := make([]claimev.Token, len(c.Tokens))
			for k, t := range c.Tokens {
				toks[k] = claimev.Token{Kind: t.Kind, Value: t.Value}
			}
			syms, err := b.symbolsFor(claimev.LookupNames(toks))
			if err != nil {
				return err
			}
			rows := claimev.Link(&claimev.LinkInput{
				Claim: claimev.Claim{Key: c.ClaimKey, Text: c.Text, Tokens: toks},
				Files: b.fileSet, Symbols: syms, Facts: b.facts, Hits: hits,
			})
			recs := make([]store.ClaimEvidenceRecord, len(rows))
			for k := range rows {
				recs[k] = store.ClaimEvidenceRecord{
					Layer: engine.L1, Evidence: rows[k].Evidence, Stance: rows[k].Stance,
					Tier: rows[k].Tier, Confidence: rows[k].Confidence,
				}
			}
			out = append(out, docEvidence{ref: store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}, rows: recs})
		}
	}
	return claimStore.Update(ctx, func(tx store.ClaimTx) error {
		// Every run, dirty or full: a document that changed or left the snapshot leaves evidence of claims the
		// snapshot no longer shows, which a cold index never has (§15.3 #7).
		if err := tx.PruneEvidence(env.Key); err != nil {
			return err
		}
		for i := range out {
			if err := tx.ReplaceEvidence(env.Key, out[i].ref, engine.L1, out[i].rows); err != nil {
				return err
			}
		}
		return nil
	})
}

// linkBuild holds what one run of the claim engines reads once: the snapshot's files, its facts and a cache of
// symbol lookups.
type linkBuild struct {
	ctx      context.Context
	env      *Env
	files    map[string]store.SnapshotFile
	fileSet  map[string]bool
	byOID    map[core.ContentOID][]string
	facts    []claimev.Fact
	factVal  map[string]string
	symCache map[string][]claimev.Symbol
}

func newLinkBuild(ctx context.Context, env *Env) (*linkBuild, error) {
	b := &linkBuild{
		ctx: ctx, env: env, files: map[string]store.SnapshotFile{}, fileSet: map[string]bool{},
		byOID: map[core.ContentOID][]string{}, factVal: map[string]string{}, symCache: map[string][]claimev.Symbol{},
	}
	for f, err := range env.Overlays.EffectiveFiles(ctx, env.Key) {
		if err != nil {
			return nil, fmt.Errorf("claim evidence: files: %w", err)
		}
		p := f.Path.String()
		b.files[p], b.fileSet[p] = f, true
		if !f.Content.IsZero() {
			b.byOID[f.Content] = append(b.byOID[f.Content], p)
		}
	}
	if env.Contents == nil {
		return b, nil
	}
	recs, err := pageAll(func(p store.Page) ([]store.FactRecord, store.Cursor, error) {
		return env.Contents.Facts(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("claim evidence: facts: %w", err)
	}
	for _, f := range recs {
		b.facts = append(b.facts, claimev.Fact{Key: f.Key, Value: f.Value, Path: f.SourcePath, Line: f.SourceLine})
		if _, ok := b.factVal[f.Key]; !ok {
			b.factVal[f.Key] = f.Value
		}
	}
	return b, nil
}

// directDeps returns the files the document depends on directly (graph edges of tier direct to a file that the
// snapshot has), sorted by path and cut at claimev.MaxLiteralFiles. Subsystem files (the structural tier of literal
// search) join once the subsystems engine writes them (m5-16): there are none to read yet.
func (b *linkBuild) directDeps(d *store.SnapshotDocumentRecord) ([]store.SnapshotFile, error) {
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return b.env.Graph.Outbound(b.ctx, b.env.Key, engine.Node{Kind: engine.NodeDoc, ID: d.Doc.String()}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("claim evidence: edges of %s: %w", d.Path, err)
	}
	var out []store.SnapshotFile
	seen := map[string]bool{}
	for i := range edges {
		e := &edges[i].Edge
		if e.Dst.Kind != engine.NodeFile || e.Tier != engine.Direct || seen[e.Dst.ID] {
			continue
		}
		if f, ok := b.files[e.Dst.ID]; ok && !f.Content.IsZero() {
			seen[e.Dst.ID] = true
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(x, y store.SnapshotFile) int { return x.Path.Compare(y.Path) })
	return out[:min(len(out), claimev.MaxLiteralFiles)], nil
}

// literalHits searches the dependency files for every literal the claims name, one read per file.
func (b *linkBuild) literalHits(claims []store.ClaimRecord, deps []store.SnapshotFile) ([]claimev.LiteralHit, error) {
	var lits []string
	for i := range claims {
		toks := make([]claimev.Token, len(claims[i].Tokens))
		for k, t := range claims[i].Tokens {
			toks[k] = claimev.Token{Kind: t.Kind, Value: t.Value}
		}
		lits = append(lits, claimev.LiteralTokens(toks)...)
	}
	slices.Sort(lits)
	lits = slices.Compact(lits)
	if len(lits) == 0 {
		return nil, nil
	}
	var hits []claimev.LiteralHit
	for _, f := range deps {
		body, avail, err := b.env.Extractor.Bytes(b.ctx, f.Content, f.Path)
		if err != nil {
			return nil, fmt.Errorf("claim evidence: bytes of %s: %w", f.Path, err)
		}
		if avail != repo.Present {
			continue
		}
		for _, l := range lits {
			if line, ex, ok := claimev.FindLiteral(body, l); ok {
				hits = append(hits, claimev.LiteralHit{Literal: l, Path: f.Path.String(), Line: line, Excerpt: ex})
			}
		}
	}
	return hits, nil
}

// symbolsFor returns the snapshot's symbols for each name, from the index (never the search index, S2), cached
// for the run. A content held at several paths yields one symbol per path.
func (b *linkBuild) symbolsFor(names []string) (map[string][]claimev.Symbol, error) {
	out := make(map[string][]claimev.Symbol, len(names))
	for _, n := range names {
		syms, ok := b.symCache[n]
		if !ok {
			recs, _, err := b.env.Contents.SymbolsNamed(b.ctx, n, store.Page{Limit: symbolPage})
			if err != nil {
				return nil, fmt.Errorf("claim evidence: symbols named %s: %w", n, err)
			}
			dup := map[string]int{}
			for i := range recs {
				dup[recs[i].ContentOID.String()+"\x00"+recs[i].QualifiedName]++
			}
			for i := range recs {
				r := &recs[i]
				over := dup[r.ContentOID.String()+"\x00"+r.QualifiedName] > 1
				for _, p := range b.byOID[r.ContentOID] {
					rp, err := core.ParseRepoPath(p)
					if err != nil {
						continue
					}
					syms = append(syms, claimev.Symbol{
						Name: r.Name, Qualified: r.QualifiedName, Kind: r.Kind, Path: p,
						Key: contract.SymbolKey(rp, r.QualifiedName, r.SignatureHash, over), StartLine: r.StartLine, EndLine: r.EndLine,
					})
				}
			}
			b.symCache[n] = syms
		}
		if len(syms) > 0 {
			out[n] = syms
		}
	}
	return out, nil
}

// claimStatesEngine is the L2 step of claims (rule claims.verification@1): it compares each claim's L1 evidence and
// its newest human, judged verification (claim-level or whole-document) with the snapshot, writes the verification
// evidence rows of layer L2 and the claim states. It reads only Ledger.Human() (agent rows never verify).
type claimStatesEngine struct{}

// Spec implements Engine. It writes no claim_evidence column: that table's columns are L1 and an L2 engine may not
// write them; the L2 verification rows are shared evidence rows of this engine's rule linked to the claim by the
// store (decisions/m5-11-evidence-bounds.md).
func (claimStatesEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "claimstates", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_files.path", "snapshot_files.content_oid",
			"claims.doc_id", "claims.claim_key", "claims.start_byte",
			"claim_evidence.claim_id", "claim_evidence.snapshot_id", "claim_evidence.evidence_id", "claim_evidence.stance",
			"claim_evidence.tier", "claim_evidence.confidence",
			"evidence.kind", "evidence.layer", "evidence.rule_id",
			"code_symbols.qualified_name", "code_symbols.signature_hash", "code_symbols.body_hash",
			"facts.key", "facts.value",
			"ledger.verifications", "ledger.verification_dependencies", "ledger.doc_aliases",
		},
		Writes:      append([]engine.Column{"claim_states.claim_id", "claim_states.snapshot_id", "claim_states.state", "claim_states.basis", "claim_states.judgement_cache_key"}, evidenceColumns...),
		Rules:       []engine.RuleID{claimev.RuleVerification},
		SharedReads: []engine.RuleID{claimev.RuleEvidence},
	}
}

// Run implements Engine.
func (claimStatesEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: claimstates is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Overlays == nil || env.Contents == nil || env.Extractor == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: claimstates needs the Documents, Overlays, Contents, Extractor and IndexDB", ErrInput)
	}
	claimStore, err := index.NewClaims(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("claimstates: %w", err)
	}
	b, err := newLinkBuild(ctx, env)
	if err != nil {
		return err
	}
	human := env.L2.Ledger.Human()
	rows := human.Rows()
	lock := map[string][]ledgerview.VerificationDependency{}
	for _, dep := range rows.VerificationDependencies {
		lock[dep.VerificationID] = append(lock[dep.VerificationID], dep)
	}
	for _, l := range lock {
		slices.SortFunc(l, func(x, y ledgerview.VerificationDependency) int { return cmp.Compare(x.Ordinal, y.Ordinal) })
	}
	byDoc := map[string][]*ledgerview.Verification{}
	for i := range rows.Verifications {
		v := &rows.Verifications[i]
		if v.Basis != "judged" || v.ActorKind != ledgerview.Human || v.SupersededBy != "" || v.SectionAnchor != "" {
			continue
		}
		id := human.Canonical(v.DocID)
		byDoc[id] = append(byDoc[id], v)
	}
	chk := &depChecker{b: b, symbols: map[core.ContentOID][]store.SymbolRecord{}, unread: map[core.ContentOID]bool{}}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("claimstates: documents: %w", err)
	}
	type evidenceWrite struct {
		ref  store.ClaimRef
		rows []store.ClaimEvidenceRecord
	}
	var evWrites []evidenceWrite
	var states []store.ClaimStateRecord
	for i := range docs {
		d := &docs[i]
		claims, err := pageAll(func(p store.Page) ([]store.ClaimRecord, store.Cursor, error) {
			return claimStore.ClaimsOfDoc(ctx, d.Content, d.Doc, p)
		})
		if err != nil {
			return fmt.Errorf("claimstates: claims of %s: %w", d.Path, err)
		}
		for j := range claims {
			c := &claims[j]
			ref := store.ClaimRef{Doc: c.Doc, ClaimKey: c.ClaimKey, Ordinal: c.Ordinal}
			stored, err := pageAll(func(p store.Page) ([]store.ClaimEvidenceRecord, store.Cursor, error) {
				return claimStore.Evidence(ctx, env.Key, ref, p)
			})
			if err != nil {
				return fmt.Errorf("claimstates: evidence of %s: %w", c.ClaimKey, err)
			}
			var links []claimev.Row
			for k := range stored {
				if stored[k].Layer == engine.L1 {
					links = append(links, claimev.Row{Evidence: stored[k].Evidence, Stance: stored[k].Stance, Tier: stored[k].Tier, Confidence: stored[k].Confidence})
				}
			}
			in := claimev.StateInput{Links: links}
			if v := newestVerification(byDoc[d.Doc.String()], c.ClaimKey); v != nil {
				in.Verified = true
				for _, dep := range lock[v.ID] {
					in.Deps = append(in.Deps, chk.check(&dep))
				}
				if chk.err != nil {
					return chk.err
				}
				// A struct, not a map: json/v2 writes map keys in random order, and the row must be the same on
				// every build (§15.3 #1, fp-27c).
				detail, err := json.Marshal(struct {
					VerificationID string `json:"verification_id"`
					Method         string `json:"method"`
				}{v.ID, v.Method})
				if err != nil {
					return fmt.Errorf("claimstates: detail: %w", err)
				}
				evWrites = append(evWrites, evidenceWrite{ref: ref, rows: []store.ClaimEvidenceRecord{{
					Layer: engine.L2, Stance: claimev.Supports, Tier: engine.Direct, Confidence: 1,
					Evidence: engine.Evidence{
						Kind: engine.EvidenceVerification, Path: d.Path.String(), ContentOID: v.DocContentOID,
						CommitOID: v.VerifiedCommitOID, Excerpt: "verified by " + v.Method, Detail: jsontext.Value(detail),
					},
				}}})
			}
			res := claimev.Decide(&in)
			states = append(states, store.ClaimStateRecord{Claim: ref, State: store.ClaimState(res.State), Basis: res.Basis})
		}
	}
	if n := len(chk.unread); n > 0 && env.Logger != nil {
		env.Logger.WarnContext(ctx, "claimstates: symbols of some files are not stored yet; their verified symbols count as unchanged",
			"files", n, "first", firstOID(chk.unread))
	}
	return claimStore.Update(ctx, func(tx store.ClaimTx) error {
		for i := range evWrites {
			if err := tx.ReplaceEvidence(env.Key, evWrites[i].ref, engine.L2, evWrites[i].rows); err != nil {
				return err
			}
		}
		return tx.ReplaceStates(env.Key, iter.Seq[store.ClaimStateRecord](slices.Values(states)))
	})
}

// newestVerification picks the newest verification that covers the claim: its own (claim key) or the whole
// document's (no claim key).
func newestVerification(vs []*ledgerview.Verification, claimKey string) *ledgerview.Verification {
	var best *ledgerview.Verification
	for _, v := range vs {
		if v.ClaimKey != "" && v.ClaimKey != claimKey {
			continue
		}
		if best == nil || v.At > best.At || (v.At == best.At && v.ID > best.ID) {
			best = v
		}
	}
	return best
}

// depChecker compares lockfile entries with the snapshot. Kinds it cannot check from files, symbols, literals and
// facts (doc, config_key, api_op, dependency) count as unchanged.
type depChecker struct {
	b       *linkBuild
	symbols map[core.ContentOID][]store.SymbolRecord
	// unread are the contents whose symbols are not stored (a source tier not indexed yet, a file too large to
	// hash): a symbol dependency on them counts as unchanged, like a literal in an unreadable file, and the run
	// goes on (decisions/b2-36-missing-content.md). The tier that stores them derives again.
	unread map[core.ContentOID]bool
	err    error
}

func (c *depChecker) check(d *ledgerview.VerificationDependency) claimev.DepCheck {
	out := claimev.DepCheck{Kind: d.DepKind}
	switch d.DepKind {
	case "file", "doc":
		f, ok := c.b.files[d.Path]
		switch {
		case !ok:
			out.Gone = true
		case d.ContentOID != "" && f.Content.String() != d.ContentOID:
			out.Changed = true
		}
	case "symbol":
		path, rest, _ := strings.Cut(d.SymbolKey, "::")
		qname, prefix, _ := strings.Cut(rest, "#")
		f, ok := c.b.files[path]
		if !ok {
			out.Gone = true
			return out
		}
		syms, ok, err := c.contentSymbols(f.Content)
		if err != nil {
			c.err = err
			return out
		}
		if !ok {
			return out
		}
		i := slices.IndexFunc(syms, func(s store.SymbolRecord) bool {
			return s.QualifiedName == qname && strings.HasPrefix(s.SignatureHash, prefix)
		})
		switch {
		case i < 0:
			out.Gone = true
		case (d.SymbolSignatureHash != "" && syms[i].SignatureHash != d.SymbolSignatureHash) ||
			(d.SymbolBodyHash != "" && syms[i].BodyHash != d.SymbolBodyHash):
			out.Changed = true
		}
	case "literal":
		f, ok := c.b.files[d.Path]
		if d.Literal == "" || d.Path == "" {
			return out
		}
		if !ok {
			out.Gone = true
			return out
		}
		body, avail, err := c.b.env.Extractor.Bytes(c.b.ctx, f.Content, f.Path)
		if err != nil {
			c.err = fmt.Errorf("claimstates: bytes of %s: %w", f.Path, err)
			return out
		}
		if avail == repo.Present {
			_, _, found := claimev.FindLiteral(body, d.Literal)
			out.Gone = !found
		}
	case "fact":
		v, ok := c.b.factVal[d.FactKey]
		out.Gone = !ok || (d.FactValue != "" && v != d.FactValue)
	}
	return out
}

// contentSymbols returns the symbols of oid; ok is false when the content has no stored row (not indexed yet, or
// never readable), which is not an error: the caller cannot check the dependency and counts it as unchanged.
func (c *depChecker) contentSymbols(oid core.ContentOID) (syms []store.SymbolRecord, ok bool, err error) {
	if s, ok := c.symbols[oid]; ok {
		return s, true, nil
	}
	if oid.IsZero() || c.unread[oid] {
		return nil, false, nil
	}
	s, err := pageAll(func(p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
		return c.b.env.Contents.Symbols(c.b.ctx, oid, p)
	})
	if errors.Is(err, store.ErrNotFound) {
		c.unread[oid] = true
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("claimstates: symbols of %s: %w", oid, err)
	}
	c.symbols[oid] = s
	return s, true, nil
}

// firstOID is the smallest oid of set, for a stable log line.
func firstOID(set map[core.ContentOID]bool) string {
	var out string
	for oid := range set {
		if s := oid.String(); out == "" || s < out {
			out = s
		}
	}
	return out
}
