package derive

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/markdown/fingerprint"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(dupsEngine{})
	Register(dupsFindingsEngine{})
}

// dupsEngine is the L1 duplicates engine (APP_DESIGN §10.5, engines/dups): it writes the DUPLICATES edges of exact
// duplicates, near duplicates and duplicate sections, each with the Jaccard, containment and shared sections as
// evidence. It always recomputes the whole snapshot: the fingerprints are small, the shingle sets are read for the
// LSH candidate pairs only, and an edge depends on both of its documents, so a dirty set would not make the result
// cheaper or different.
type dupsEngine struct{}

// Spec implements Engine.
func (dupsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "dups", Pack: engine.PackCore, Version: 2, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent",
			"contents.normalized_sha256", "contents.minhash", "contents.word_count", "contents.source_encoding",
			"contents.is_generated", "contents.is_lfs_pointer",
			"sections.ordinal", "sections.section_path", "sections.heading", "sections.start_line",
			"sections.end_line", "sections.body_sha256", "sections.simhash",
		},
		Writes: []engine.Column{
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.confidence", "relationships.rule_id",
			"relationships.evidence_id", "relationships.layer",
			"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid", "evidence.start_line",
			"evidence.end_line", "evidence.excerpt", "evidence.detail", "evidence.layer", "evidence.rule_id",
		},
		Rules: []engine.RuleID{dups.EdgeExact, dups.EdgeNear, dups.EdgeSection},
	}
}

// dupsBuild is the input of one run.
type dupsBuild struct {
	ctx      context.Context
	env      *Env
	docs     []dups.Doc
	byID     map[string]*dups.Doc
	recs     map[string]*store.SnapshotDocumentRecord
	sections map[string][]dups.Section // by document uid, every section
	shingles map[string][]string       // by content oid, read for candidate pairs only
	skipped  int                       // candidate pairs whose bytes were unavailable
}

// Run implements Engine.
func (dupsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Graph == nil || env.Extractor == nil {
		return fmt.Errorf("%w: dups needs the Documents, Contents, Graph stores and the Extractor", ErrInput)
	}
	b, err := newDupsBuild(ctx, env)
	if err != nil {
		return err
	}
	exact, err := b.exactEdges()
	if err != nil {
		return err
	}
	near, err := b.nearEdges()
	if err != nil {
		return err
	}
	section, err := b.sectionEdges()
	if err != nil {
		return err
	}
	if b.skipped > 0 {
		env.Logger.DebugContext(ctx, "dups: candidate pairs skipped, bytes not readable", "pairs", b.skipped)
	}
	return env.Graph.Update(ctx, func(tx store.GraphTx) error {
		for _, set := range []struct {
			rule  engine.RuleID
			edges []store.EdgeRecord
		}{{dups.EdgeExact, exact}, {dups.EdgeNear, near}, {dups.EdgeSection, section}} {
			if err := tx.ReplaceRuleRows(env.Key, set.rule.String(), engine.L1, slices.Values(set.edges)); err != nil {
				return err
			}
		}
		return nil
	})
}

func newDupsBuild(ctx context.Context, env *Env) (*dupsBuild, error) {
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("dups: documents: %w", err)
	}
	b := &dupsBuild{
		ctx: ctx, env: env, byID: map[string]*dups.Doc{}, recs: map[string]*store.SnapshotDocumentRecord{}, sections: map[string][]dups.Section{},
		shingles: map[string][]string{},
	}
	contents := map[core.ContentOID]*store.ContentRecord{}
	secs := map[core.ContentOID][]store.SectionRecord{}
	for i := range snap {
		d := &snap[i]
		c := contents[d.Content]
		if c == nil {
			rec, err := env.Contents.Content(ctx, d.Content)
			if err != nil {
				return nil, fmt.Errorf("dups: %s: content: %w", d.Path, err)
			}
			c = &rec
			contents[d.Content] = c
		}
		if dups.Exempt(d.Intent, c.GeneratedReason != "", c.IsLFSPointer) {
			continue
		}
		rows, ok := secs[d.Content]
		if !ok {
			rows, err = pageAll(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
				return env.Contents.Sections(ctx, d.Content, p)
			})
			if err != nil {
				return nil, fmt.Errorf("dups: %s: sections: %w", d.Path, err)
			}
			secs[d.Content] = rows
		}
		id := d.Doc.String()
		b.recs[id] = d
		b.docs = append(b.docs, dups.Doc{
			ID: id, Path: d.Path.String(), ContentOID: d.Content.String(), NormalizedSHA256: c.NormalizedSHA256,
			MinHash: c.MinHash, Words: c.WordCount,
		})
		for j := range rows {
			s := &rows[j]
			b.sections[id] = append(b.sections[id], dups.Section{
				Doc: id, DocPath: d.Path.String(), ContentOID: d.Content.String(), Ordinal: s.Ordinal, Path: s.Path,
				Heading: s.Heading, StartLine: s.StartLine, EndLine: s.EndLine, BodySHA256: s.BodySHA256, SimHash: s.SimHash,
			})
		}
	}
	for i := range b.docs {
		b.byID[b.docs[i].ID] = &b.docs[i]
	}
	return b, nil
}

func (b *dupsBuild) records(rule engine.RuleID, edges []engine.Edge) []store.EdgeRecord {
	out := make([]store.EdgeRecord, 0, len(edges))
	for i := range edges {
		out = append(out, store.EdgeRecord{Edge: edges[i], Rule: rule.String(), Layer: engine.L1})
	}
	return out
}

func (b *dupsBuild) exactEdges() ([]store.EdgeRecord, error) {
	var edges []engine.Edge
	for _, p := range dups.Exact(b.docs) {
		c, o := b.byID[p.Copy], b.byID[p.Original]
		e, err := dups.ExactEdge(c, o, dups.SharedSections(b.sections[c.ID], b.sections[o.ID]))
		if err != nil {
			return nil, fmt.Errorf("dups: %s: %w", c.Path, err)
		}
		edges = append(edges, e)
	}
	return b.records(dups.EdgeExact, edges), nil
}

func (b *dupsBuild) nearEdges() ([]store.EdgeRecord, error) {
	pairs, st := dups.NearCandidates(b.docs)
	b.env.Logger.DebugContext(b.ctx, "dups: near candidates", "documents", len(b.docs), "pairs", st.Candidates,
		"skipped_buckets", st.SkippedBuckets)
	var edges []engine.Edge
	for _, p := range pairs {
		c, o := b.byID[p.Copy], b.byID[p.Original]
		sc, okc, err := b.shingleSet(c)
		if err != nil {
			return nil, err
		}
		so, oko, err := b.shingleSet(o)
		if err != nil {
			return nil, err
		}
		if !okc || !oko {
			b.skipped++
			continue
		}
		sim := dups.Score(sc, so)
		class := dups.Classify(sim)
		if class == dups.ClassNone {
			continue
		}
		e, err := dups.NearEdge(c, o, sim, class, dups.SharedSections(b.sections[c.ID], b.sections[o.ID]))
		if err != nil {
			return nil, fmt.Errorf("dups: %s: %w", c.Path, err)
		}
		edges = append(edges, e)
	}
	return b.records(dups.EdgeNear, edges), nil
}

func (b *dupsBuild) sectionEdges() ([]store.EdgeRecord, error) {
	var all []dups.Section
	for i := range b.docs {
		all = append(all, b.sections[b.docs[i].ID]...)
	}
	matches, _ := dups.Sections(all, func(x, y string) bool {
		hx := b.byID[x].NormalizedSHA256
		return hx != "" && hx == b.byID[y].NormalizedSHA256
	})
	edges, err := dups.SectionEdges(matches)
	if err != nil {
		return nil, fmt.Errorf("dups: sections: %w", err)
	}
	return b.records(dups.EdgeSection, edges), nil
}

// shingleSet returns the 5-word shingles of d's text, the same normalisation as the stored MinHash (the markdown
// fingerprint package). ok is false when the repository source cannot give the bytes (never fetched, dataless).
func (b *dupsBuild) shingleSet(d *dups.Doc) (set []string, ok bool, err error) {
	if s, hit := b.shingles[d.ContentOID]; hit {
		return s, true, nil
	}
	rec := b.recs[d.ID]
	raw, avail, err := docRead(b.ctx, b.env, rec)
	if err != nil {
		return nil, false, fmt.Errorf("dups: %s: bytes: %w", d.Path, err)
	}
	if avail != repo.Present {
		return nil, false, nil
	}
	text := decodeText(raw)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	s := fingerprint.Shingles(fingerprint.NormalizedText(text))
	b.shingles[d.ContentOID] = s
	return s, true, nil
}

// decodeText turns a document's bytes into text: UTF-8 (BOM removed), UTF-16 with a BOM, else UTF-8 with invalid
// bytes read as Latin-1 (the encodings the content pass detects, §10.17).
func decodeText(raw []byte) string {
	switch {
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE:
		return decodeUTF16(raw[2:], false)
	case len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF:
		return decodeUTF16(raw[2:], true)
	case len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF:
		return string(raw[3:])
	}
	if s := string(raw); !strings.ContainsRune(s, '�') {
		return s
	}
	runes := make([]rune, len(raw))
	for i, c := range raw {
		runes[i] = rune(c)
	}
	return string(runes)
}

func decodeUTF16(raw []byte, bigEndian bool) string {
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		if bigEndian {
			units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
		} else {
			units = append(units, uint16(raw[i+1])<<8|uint16(raw[i]))
		}
	}
	return string(utf16.Decode(units))
}

// dupsFindingsEngine is the L2 finding producer of the duplicates package (rules duplication.exact@1 and
// duplication.near@2): it turns the DUPLICATES edges of the L1 engine into candidates on the newer document of each
// pair, and raises an exact duplicate of two authoritative-looking documents to high.
type dupsFindingsEngine struct{}

// Spec implements Engine.
func (dupsFindingsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "dups_findings", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "commits.oid", "commits.committer_time",
			"doc_scores.authority",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.rule_id", "relationships.evidence_id", "evidence.detail",
			"evidence.rule_id",
		},
		SharedReads: []engine.RuleID{dups.EdgeExact, dups.EdgeNear},
		Writes:      []engine.Column{engine.CandidatesColumn(dups.RuleExact), engine.CandidatesColumn(dups.RuleNear)},
		Rules:       []engine.RuleID{dups.RuleExact, dups.RuleNear},
	}
}

// Run implements Engine. The newer document of a pair is the one whose last-changing commit is later; equal or
// unknown times leave the edge's source (the copy, the document that sorts later by path).
func (dupsFindingsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Index == nil || env.Scores == nil || env.Graph == nil || env.Candidates == nil {
		return fmt.Errorf("%w: dups_findings needs the Index, Documents, Scores, Graph stores and the Candidates sink", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("dups_findings: documents: %w", err)
	}
	docs := make(map[string]*store.SnapshotDocumentRecord, len(snap))
	for i := range snap {
		docs[snap[i].Doc.String()] = &snap[i]
	}
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return env.Scores.DocScores(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("dups_findings: scores: %w", err)
	}
	authority := make(map[string]int, len(scores))
	for i := range scores {
		authority[scores[i].Doc.String()] = scores[i].Authority
	}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{
			Types: []engine.EdgeType{engine.EdgeDuplicates}, Layers: []engine.Layer{engine.L1},
			Rules: []string{dups.EdgeExact.String(), dups.EdgeNear.String()},
		}, p)
	})
	if err != nil {
		return fmt.Errorf("dups_findings: edges: %w", err)
	}
	times := map[core.ObjectID]int64{}
	commitTime := func(oid core.ObjectID) (int64, error) {
		if oid.IsZero() {
			return 0, nil
		}
		if t, ok := times[oid]; ok {
			return t, nil
		}
		c, err := env.Index.Commit(ctx, oid)
		switch {
		case err != nil && !errors.Is(err, store.ErrNotFound):
			return 0, fmt.Errorf("dups_findings: commit %s: %w", oid, err)
		case err != nil:
			times[oid] = 0
		default:
			times[oid] = c.Commit.CommittedAt.Unix()
		}
		return times[oid], nil
	}
	for i := range edges {
		cand, ok, err := dupsCandidate(&edges[i], docs, authority, commitTime)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := env.Candidates.Emit(cand); err != nil {
			return fmt.Errorf("dups_findings: emit: %w", err)
		}
	}
	return nil
}

// dupsCandidate builds the finding of one edge; ok is false for an overlap that is not a near duplicate, an edge
// whose documents the snapshot no longer has, or a document pair the L1 engine did not describe.
func dupsCandidate(e *store.EdgeRecord, docs map[string]*store.SnapshotDocumentRecord, authority map[string]int,
	commitTime func(core.ObjectID) (int64, error),
) (engine.Candidate, bool, error) {
	if e.Edge.Evidence == nil {
		return engine.Candidate{}, false, nil
	}
	detail, err := dups.ParseDetail(e.Edge.Evidence.Detail)
	if err != nil {
		return engine.Candidate{}, false, err
	}
	copyDoc, origDoc := docs[e.Edge.Src.ID], docs[e.Edge.Dst.ID]
	if copyDoc == nil || origDoc == nil {
		return engine.Candidate{}, false, nil
	}
	f := dups.Finding{Detail: detail, Severity: engine.Medium}
	switch e.Rule {
	case dups.EdgeExact.String():
		f.Rule = dups.RuleExact
		f.Severity = dups.ExactSeverity(dups.LooksAuthoritative("", authority[e.Edge.Src.ID]) &&
			dups.LooksAuthoritative("", authority[e.Edge.Dst.ID]))
	case dups.EdgeNear.String():
		if detail.Class != dups.ClassNear {
			return engine.Candidate{}, false, nil
		}
		f.Rule = dups.RuleNear
	default:
		return engine.Candidate{}, false, nil
	}
	newer, older := copyDoc, origDoc
	tc, err := commitTime(copyDoc.LastChanged)
	if err != nil {
		return engine.Candidate{}, false, err
	}
	to, err := commitTime(origDoc.LastChanged)
	if err != nil {
		return engine.Candidate{}, false, err
	}
	if to > tc {
		newer, older = origDoc, copyDoc
	}
	f.Newer = dupsDoc(newer)
	f.Older = dupsDoc(older)
	if !newer.LastChanged.IsZero() {
		f.FirstSeenCommit = newer.LastChanged.String()
	}
	c, err := f.Candidate()
	return c, err == nil, err
}

func dupsDoc(d *store.SnapshotDocumentRecord) dups.Doc {
	return dups.Doc{ID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String()}
}
