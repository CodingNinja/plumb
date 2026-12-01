package derive

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/engines/validity"
	"plumb.app/backend/internal/store"
)

func init() { Register(validityEngine{}) }

// validityMaxAncestors bounds the ancestry walk that decides whether a verification's commit is an ancestor of the
// tip (as freshness does); a verification beyond the bound does not apply.
const validityMaxAncestors = freshnessMaxAncestors

// validityEngine is the L2 validity engine (engines/validity, §10.6): from each document's applicable human
// verification and its lockfile entries compared with the snapshot, and from its direct dependencies that no longer
// resolve, it writes doc_scores' validity group with an explanation that lists every entry that did not match. It
// reads the human ledger view only, so an agent's attested verification changes nothing until a person promotes
// it (§15.3 #10). Freshness reads its column, so it runs first.
type validityEngine struct{}

// Spec implements Engine.
func (validityEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "validity", Pack: engine.PackCore, Version: 3, Layer: engine.L2,
		Reads: withGoneReads(
			"snapshots.kind", "snapshots.tip_commit_id", "commits.oid", "commits.parent_oids",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_files.path", "snapshot_files.content_oid",
			"contents.adapter_id", "code_symbols.qualified_name", "code_symbols.signature_hash", "code_symbols.body_hash",
			"facts.key", "facts.value",
			"links.kind", "links.raw", "links.target_path", "links.line", "link_resolutions.status",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id",
			"evidence.kind", "evidence.path", "evidence.start_line", "evidence.excerpt",
			"ledger.verifications", "ledger.verification_dependencies", "ledger.doc_aliases",
		),
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes:      []engine.Column{"doc_scores.validity"},
	}
}

// Run implements Engine. L2 always derives the whole snapshot.
func (validityEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: validity is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Contents == nil || env.Links == nil || env.Overlays == nil ||
		env.Graph == nil || env.Scores == nil || env.Extractor == nil {
		return fmt.Errorf("%w: validity needs the Index, Documents, Contents, Links, Overlays, Graph, Scores and Extractor", ErrInput)
	}
	b, err := newValidityBuild(ctx, env)
	if err != nil {
		return err
	}
	out := make([]store.ValidityScore, 0, len(b.docs))
	for i := range b.docs {
		d := &b.docs[i]
		in, err := b.input(d)
		if err != nil {
			return fmt.Errorf("validity: %s: %w", d.Path, err)
		}
		res, err := validity.Evaluate(&in)
		if err != nil {
			return fmt.Errorf("validity: %s: %w", d.Path, err)
		}
		out = append(out, store.ValidityScore{Doc: d.Doc, Validity: store.Validity(res.State), Explanation: string(res.Explanation)})
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error { return tx.SetValidity(env.Key, slices.Values(out)) }); err != nil {
		return fmt.Errorf("validity: write: %w", err)
	}
	return nil
}

// validityBuild is one run's view of the index and the human ledger, with the caches the documents share.
type validityBuild struct {
	ctx   context.Context // one run's build object: it never outlives Run
	env   *Env
	tip   core.ObjectID
	docs  []store.SnapshotDocumentRecord
	human *ledgerview.Snapshot
	rows  ledgerview.Rows
	// edges are the direct links@1 file and symbol edges by source doc uid; facts the first value per key.
	edges map[string][]store.EdgeRecord
	facts map[string]string
	// history is what the run's one history walk says is gone (gone.go).
	history *integrity.Tree

	ancestors map[core.ObjectID]bool
	commits   map[core.ObjectID]*store.StoredCommit
	tipFiles  map[core.RepoPath]store.SnapshotFile
	symbols   map[core.ContentOID][]store.SymbolRecord
	extracted map[core.ContentOID]bool
	bytes     map[core.ContentOID][]byte
	readable  map[core.ContentOID]bool
}

func newValidityBuild(ctx context.Context, env *Env) (*validityBuild, error) {
	b := &validityBuild{
		ctx: ctx, env: env, human: env.L2.Ledger.Human(), edges: map[string][]store.EdgeRecord{}, facts: map[string]string{},
		commits: map[core.ObjectID]*store.StoredCommit{}, tipFiles: map[core.RepoPath]store.SnapshotFile{},
		symbols: map[core.ContentOID][]store.SymbolRecord{}, extracted: map[core.ContentOID]bool{},
		bytes: map[core.ContentOID][]byte{}, readable: map[core.ContentOID]bool{},
	}
	b.rows = b.human.Rows()
	var err error
	if b.history, err = goneHistory(ctx, env); err != nil {
		return nil, fmt.Errorf("validity: %w", err)
	}
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("validity: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == env.Key {
			b.tip = snaps[i].Tip
		}
	}
	if b.docs, err = pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	}); err != nil {
		return nil, fmt.Errorf("validity: documents: %w", err)
	}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("validity: edges: %w", err)
	}
	for i := range edges {
		e := &edges[i].Edge
		if e.Src.Kind == engine.NodeDoc && e.Tier == engine.Direct && (e.Dst.Kind == engine.NodeFile || e.Dst.Kind == engine.NodeSymbol) {
			b.edges[e.Src.ID] = append(b.edges[e.Src.ID], edges[i])
		}
	}
	facts, err := pageAll(func(p store.Page) ([]store.FactRecord, store.Cursor, error) {
		return env.Contents.Facts(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("validity: facts: %w", err)
	}
	for _, f := range facts {
		if _, seen := b.facts[f.Key]; !seen {
			b.facts[f.Key] = f.Value
		}
	}
	return b, nil
}

// input builds the validity input of one document. LostClaims stays empty until M5's claim states exist.
func (b *validityBuild) input(d *store.SnapshotDocumentRecord) (validity.Input, error) {
	var in validity.Input
	v, err := b.applicable(d)
	if err != nil {
		return in, err
	}
	if v != nil {
		in.Verification = &validity.Verification{ID: v.ID, Commit: v.VerifiedCommitOID, AtMs: v.At}
		if in.Entries, err = b.entries(v); err != nil {
			return in, err
		}
	}
	if in.Gone, in.NotBuilt, err = b.gone(d); err != nil {
		return in, err
	}
	return in, nil
}

// applicable is the newest human, judged, whole-document verification of d whose commit is an ancestor of the tip.
func (b *validityBuild) applicable(d *store.SnapshotDocumentRecord) (*ledgerview.Verification, error) {
	var vs []*ledgerview.Verification
	for i := range b.rows.Verifications {
		v := &b.rows.Verifications[i]
		if b.human.Canonical(v.DocID) == d.Doc.String() && v.Basis == "judged" && v.ActorKind == ledgerview.Human &&
			v.ClaimKey == "" && v.SectionAnchor == "" {
			vs = append(vs, v)
		}
	}
	slices.SortFunc(vs, func(x, y *ledgerview.Verification) int {
		return cmp.Or(cmp.Compare(y.At, x.At), cmp.Compare(y.ID, x.ID))
	})
	for _, v := range vs {
		oid, err := core.ParseObjectID(v.VerifiedCommitOID)
		if err != nil {
			continue
		}
		ok, err := b.isAncestor(oid)
		if err != nil {
			return nil, err
		}
		if ok {
			return v, nil
		}
	}
	return nil, nil
}

func (b *validityBuild) commit(oid core.ObjectID) (*store.StoredCommit, error) {
	if c, ok := b.commits[oid]; ok {
		return c, nil
	}
	c, err := b.env.Index.Commit(b.ctx, oid)
	switch {
	case errors.Is(err, store.ErrNotFound):
		b.commits[oid] = nil
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("commit %s: %w", oid, err)
	}
	b.commits[oid] = &c
	return &c, nil
}

// isAncestor reports whether oid is the tip or one of its ancestors, from the index's commit graph (never git).
func (b *validityBuild) isAncestor(oid core.ObjectID) (bool, error) {
	if b.ancestors == nil {
		b.ancestors = map[core.ObjectID]bool{}
		queue := []core.ObjectID{b.tip}
		for len(queue) > 0 && len(b.ancestors) < validityMaxAncestors {
			o := queue[0]
			queue = queue[1:]
			if o.IsZero() || b.ancestors[o] {
				continue
			}
			c, err := b.commit(o)
			if err != nil {
				return false, err
			}
			if c == nil {
				continue // history the index has not walked (a shallow clone's boundary)
			}
			b.ancestors[o] = true
			queue = append(queue, c.Commit.Parents...)
		}
	}
	return b.ancestors[oid], nil
}

// tipFile returns the snapshot's file at path; ok is false when it is absent or the path is not a repository path.
func (b *validityBuild) tipFile(path string) (store.SnapshotFile, core.RepoPath, bool, error) {
	p, err := core.ParseRepoPath(path)
	if err != nil {
		return store.SnapshotFile{}, p, false, nil
	}
	if f, ok := b.tipFiles[p]; ok {
		return f, p, !f.Content.IsZero(), nil
	}
	f, err := b.env.Overlays.EffectiveFile(b.ctx, b.env.Key, p)
	if errors.Is(err, store.ErrNotFound) {
		b.tipFiles[p] = store.SnapshotFile{Path: p}
		return store.SnapshotFile{}, p, false, nil
	}
	if err != nil {
		return f, p, false, fmt.Errorf("file %s: %w", p, err)
	}
	b.tipFiles[p] = f
	return f, p, !f.Content.IsZero(), nil
}

// contentSymbols returns the symbols of oid; extracted is false when the content was never parsed as source.
func (b *validityBuild) contentSymbols(oid core.ContentOID) (syms []store.SymbolRecord, extracted bool, err error) {
	if s, ok := b.symbols[oid]; ok {
		return s, b.extracted[oid], nil
	}
	c, err := b.env.Contents.Content(b.ctx, oid)
	if errors.Is(err, store.ErrNotFound) || (err == nil && c.SourceParse == nil) {
		b.symbols[oid] = nil
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("content %s: %w", oid, err)
	}
	syms, err = pageAll(func(p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
		return b.env.Contents.Symbols(b.ctx, oid, p)
	})
	if err != nil {
		return nil, false, fmt.Errorf("symbols of %s: %w", oid, err)
	}
	b.symbols[oid], b.extracted[oid] = syms, true
	return syms, true, nil
}

// fileBytes returns the bytes of a file's content for a literal check; ok is false when they are not readable.
func (b *validityBuild) fileBytes(f *store.SnapshotFile, p core.RepoPath) ([]byte, bool, error) {
	if data, ok := b.bytes[f.Content]; ok {
		return data, b.readable[f.Content], nil
	}
	data, avail, err := b.env.Extractor.Bytes(b.ctx, f.Content, p)
	if err != nil {
		return nil, false, fmt.Errorf("bytes of %s: %w", p, err)
	}
	b.bytes[f.Content], b.readable[f.Content] = data, avail == repo.Present
	return data, avail == repo.Present, nil
}

// entries compares each lockfile entry of v with the snapshot.
func (b *validityBuild) entries(v *ledgerview.Verification) ([]validity.Entry, error) {
	var out []validity.Entry
	for i := range b.rows.VerificationDependencies {
		e := &b.rows.VerificationDependencies[i]
		if e.VerificationID != v.ID {
			continue
		}
		tier, err := engine.ParseTier(e.Tier)
		if err != nil {
			tier = engine.Direct
		}
		ent := validity.Entry{Ordinal: e.Ordinal, Kind: e.DepKind, Direct: tier == engine.Direct}
		if err := b.check(e, &ent); err != nil {
			return nil, err
		}
		out = append(out, ent)
	}
	slices.SortFunc(out, func(x, y validity.Entry) int { return cmp.Compare(x.Ordinal, y.Ordinal) })
	return out, nil
}

// check compares one lockfile entry per its dep_kind (§10.6: blob equal, or signature and body hash equal, or
// literal still present, or fact value equal). A kind the card does not define compares the fact when it records one,
// else the blob, else stays unchecked (decisions/m4-24-validity.md).
func (b *validityBuild) check(e *ledgerview.VerificationDependency, out *validity.Entry) error {
	out.Status = validity.Unchecked
	switch e.DepKind {
	case "file", "doc":
		out.Label = e.Path
		return b.checkBlob(e, out)
	case "symbol":
		return b.checkSymbol(e, out)
	case "literal":
		return b.checkLiteral(e, out)
	case "fact", "config_key":
		return b.checkFact(e, out)
	default:
		switch {
		case e.FactKey != "":
			return b.checkFact(e, out)
		case e.Path != "":
			out.Label = e.Path
			return b.checkBlob(e, out)
		}
		out.Label = e.DepKind
		out.Detail = "no value recorded to compare"
		return nil
	}
}

func (b *validityBuild) checkBlob(e *ledgerview.VerificationDependency, out *validity.Entry) error {
	f, _, ok, err := b.tipFile(e.Path)
	if err != nil {
		return err
	}
	switch {
	case !ok:
		out.Status = validity.Missing
	case e.ContentOID == "":
		out.Detail = "no blob recorded to compare"
	case e.ContentOID == f.Content.String():
		out.Status = validity.Match
	default:
		out.Status, out.Detail = validity.Mismatch, "content changed"
	}
	return nil
}

func (b *validityBuild) checkSymbol(e *ledgerview.VerificationDependency, out *validity.Entry) error {
	path, qname, hashPrefix := splitSymbolKey(e.SymbolKey)
	out.Label = symbolLabel(e.SymbolKey)
	f, _, ok, err := b.tipFile(path)
	if err != nil {
		return err
	}
	if !ok {
		out.Status = validity.Missing
		return nil
	}
	if e.ContentOID != "" && e.ContentOID == f.Content.String() {
		out.Status = validity.Match // the file is the one that was verified: so is every symbol in it
		return nil
	}
	syms, extracted, err := b.contentSymbols(f.Content)
	if err != nil {
		return err
	}
	if !extracted {
		out.Detail = "the file's symbols were not extracted"
		return nil
	}
	// The key's hash prefix is the signature at lock time: prefer it, but a symbol whose signature changed must
	// still be found by name to report the change.
	tip, found := findSymbol(syms, qname, hashPrefix)
	if !found {
		tip, found = findSymbol(syms, qname, "")
	}
	switch {
	case !found:
		out.Status = validity.Missing
	case e.SymbolSignatureHash == "" && e.SymbolBodyHash == "":
		out.Detail = "no hashes recorded to compare"
	case e.SymbolSignatureHash != tip.SignatureHash:
		out.Status, out.Detail = validity.Mismatch, "signature changed"
	case e.SymbolBodyHash != tip.BodyHash:
		out.Status, out.Detail = validity.Mismatch, "body changed"
	default:
		out.Status = validity.Match
	}
	return nil
}

func (b *validityBuild) checkLiteral(e *ledgerview.VerificationDependency, out *validity.Entry) error {
	out.Label = fmt.Sprintf("%q in %s", e.Literal, e.Path)
	if e.Literal == "" || e.Path == "" {
		out.Detail = "no file or text recorded to look for"
		return nil
	}
	f, p, ok, err := b.tipFile(e.Path)
	if err != nil {
		return err
	}
	if !ok {
		out.Status = validity.Missing
		return nil
	}
	data, readable, err := b.fileBytes(&f, p)
	if err != nil {
		return err
	}
	switch {
	case !readable:
		out.Detail = "the file's content is not available"
	case bytes.Contains(data, []byte(e.Literal)):
		out.Status = validity.Match
	default:
		out.Status, out.Detail = validity.Mismatch, "the text is no longer in the file"
	}
	return nil
}

func (b *validityBuild) checkFact(e *ledgerview.VerificationDependency, out *validity.Entry) error {
	out.Label = e.FactKey
	val, ok := b.facts[e.FactKey]
	switch {
	case !ok:
		out.Status = validity.Missing
	case val == e.FactValue:
		out.Status = validity.Match
	default:
		out.Status, out.Detail = validity.Mismatch, fmt.Sprintf("was %q, now %q", e.FactValue, val)
	}
	return nil
}

// gone lists d's direct dependencies the snapshot no longer has: links@1 edges to a missing file or symbol, and
// link resolutions that say a path or symbol mention or a non-document link target is missing (a missing document
// target is a broken link, freshness's P_links, not a missing dependency).
//
// The second list is the path and symbol mentions that resolve to nothing and that history never saw deleted: what
// the document names that is not built yet. It never affects the state.
func (b *validityBuild) gone(d *store.SnapshotDocumentRecord) (out, notBuilt []validity.Gone, err error) {
	for i := range b.edges[d.Doc.String()] {
		e := &b.edges[d.Doc.String()][i].Edge
		g := validity.Gone{Path: d.Path.String()}
		if e.Evidence != nil {
			g.Line = e.Evidence.StartLine
		}
		switch e.Dst.Kind {
		case engine.NodeFile:
			if directoryRef(e) {
				continue // a folder the resolver found (by path or by the end of its path): it exists
			}
			_, _, ok, err := b.tipFile(e.Dst.ID)
			if err != nil {
				return nil, nil, err
			}
			if ok {
				continue
			}
			// A folder that holds files is there (folderShown): only a file lookup fails for it.
			if dir, err := folderShown(b.ctx, b.env, e.Dst.ID); err != nil {
				return nil, nil, err
			} else if dir {
				continue
			}
			g.Kind, g.Label = "file", e.Dst.ID
		case engine.NodeSymbol:
			missing, err := b.symbolMissing(e.Dst.ID)
			if err != nil {
				return nil, nil, err
			}
			if !missing {
				continue
			}
			g.Kind, g.Label = "symbol", symbolLabel(e.Dst.ID)
		default:
			continue
		}
		out = append(out, g)
	}
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return b.env.Links.ResolutionsFor(b.ctx, b.env.Key, d.Content, p)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("resolutions: %w", err)
	}
	if len(res) == 0 {
		return out, nil, nil
	}
	recs, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return b.env.Contents.Links(b.ctx, d.Content, p)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("links: %w", err)
	}
	byOrdinal := make(map[int]*store.LinkRecord, len(recs))
	for i := range recs {
		byOrdinal[recs[i].Key.Ordinal] = &recs[i]
	}
	for i := range res {
		rec, ok := byOrdinal[res[i].Link.Ordinal]
		if !ok || rec.IsExternal || rec.Kind == refs.KindURLMention || rec.Kind == refs.KindCommandMention {
			continue
		}
		g := validity.Gone{Path: d.Path.String(), Line: rec.Line}
		switch string(res[i].Status) {
		case statusMissingSymbol:
			label := rec.TargetPath
			if label == "" {
				label = strings.Trim(rec.Raw, "`")
			}
			g.Kind, g.Label = "symbol", label
		case statusMissingFile:
			if rec.Kind != refs.KindPathMention && docLike(rec.TargetPath) {
				continue
			}
			g.Kind, g.Label = "file", strings.TrimPrefix(rec.TargetPath, "/")
		default:
			continue
		}
		// A mention counts against the document only when history shows its target was deleted or renamed away
		// (greenfield D2); one that never existed is not built yet. A real link is checked as before.
		if rec.Kind == refs.KindPathMention || rec.Kind == refs.KindSymbolMention {
			l := goneLink(rec, &res[i])
			if rec.Kind == refs.KindPathMention {
				// A file kept out of git on purpose, or a sentence that itself records the removal, is neither
				// missing nor "not built yet": it is not listed at all.
				if b.history.KeptOutOfGit(cmp.Or(l.TargetFile, l.Written)) {
					continue
				}
				if l.Sentence = mentionSentence(b.ctx, b.env, d, rec); integrity.Narrated(&l) {
					continue
				}
			}
			if !isGone(&l, b.history) {
				notBuilt = append(notBuilt, g)
				continue
			}
		}
		out = append(out, g)
	}
	return out, notBuilt, nil
}

// symbolMissing reports whether a symbol edge's target is gone: its file is absent, or the file's symbols were
// extracted and none has the name.
func (b *validityBuild) symbolMissing(key string) (bool, error) {
	path, qname, hashPrefix := splitSymbolKey(key)
	f, _, ok, err := b.tipFile(path)
	if err != nil || !ok {
		return !ok, err
	}
	syms, extracted, err := b.contentSymbols(f.Content)
	if err != nil || !extracted {
		return false, err
	}
	_, found := findSymbol(syms, qname, hashPrefix)
	return !found, nil
}
