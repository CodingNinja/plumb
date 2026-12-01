package derive_test

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/freshness"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func freshnessEngine(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "freshness" {
			return e
		}
	}
	t.Fatal("the freshness engine is not registered")
	return nil
}

// writerOf is a stand-in spec for an engine that has not landed yet and writes cols.
func writerOf(name string, layer engine.Layer, cols ...engine.Column) engine.Spec {
	return engine.Spec{Name: name, Pack: engine.PackCore, Version: 1, Layer: layer, Writes: cols}
}

func TestFreshnessSpecValidates(t *testing.T) {
	spec := freshnessEngine(t).Spec()
	specs := []engine.Spec{
		spec, refsEngine(t).Spec(), namedEngine(t, "decay").Spec(), namedEngine(t, "subsystems").Spec(),
		// The writers of the columns freshness reads whose engines land in other M4 tasks (intent m4-17, validity m4-24).
		writerOf("intent", engine.L1, "snapshot_documents.intent", "snapshot_documents.lifecycle_base"),
		writerOf("validity", engine.L2, "doc_scores.validity"),
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	names := make([]string, 0, len(order))
	for _, s := range order {
		names = append(names, s.Name)
	}
	if slices.Index(names, "validity") > slices.Index(names, "freshness") || slices.Index(names, "refs") > slices.Index(names, "freshness") {
		t.Errorf("run order %v: freshness must run after refs and validity", names)
	}
	if spec.Layer != engine.L2 || !slices.Contains(spec.Rules, freshness.RuleStale) || !slices.Contains(spec.Rules, freshness.RuleFreshness) {
		t.Errorf("spec = %+v", spec)
	}
	if _, err := engine.NewRuleSet(freshness.Rules()); err != nil {
		t.Errorf("rules: %v", err)
	}
}

func contentOID(t *testing.T, n int) core.ContentOID {
	t.Helper()
	o, err := core.ParseContentOID(fmt.Sprintf("%040x", 0xc0de0000+n))
	storetest.NoErr(t, err, "ContentOID")
	return o
}

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "RepoPath")
	return p
}

// freshnessFixture is a repository whose default snapshot is at commit 3: commit 2 changes src/a.go (+30 −10) and
// src/sym.go (Decode's signature and Encode's body) and deletes src/gone.go (which defined parse_v1), commit 3
// changes src/a.go again (+5 −5). docs/arch.md mentions src/gone.go and parse_v1 (deleted: gone) and src/planned.go
// and plan_v2 (never in history: not built yet).
type freshnessFixture struct {
	h                             *derivetest.Harness
	arch, setup, trim, lin, empty derivetest.SeededDoc
	notes                         derivetest.SeededDoc
	a0, a1, a2, b, s1, s2         core.ContentOID
	asOf                          time.Time
}

func newFreshnessFixture(t *testing.T) *freshnessFixture {
	t.Helper()
	f := &freshnessFixture{asOf: storetest.Epoch.Add(30 * 24 * time.Hour)}
	f.a0, f.a1, f.a2, f.b, f.s1, f.s2 = contentOID(t, 1), contentOID(t, 2), contentOID(t, 3), contentOID(t, 4), contentOID(t, 5), contentOID(t, 6)
	// The ledger needs the doc uids, which Seed derives from (commit, path): CommittedDocUID.
	uid := func(path string) string { // every seeded document is added by commit 1
		return core.CommittedDocUID(storetest.IdxOID(t, 1).String(), repoPath(t, path)).String()
	}
	at := f.asOf.Add(-10 * 24 * time.Hour).UnixMilli()
	rows := &ledgerview.Rows{
		Verifications: []ledgerview.Verification{
			{
				ID: "v1", DocID: uid("SETUP.md"), VerifiedCommitOID: storetest.IdxOID(t, 2).String(), DocContentOID: f.b.String(),
				Method: "human_review", Basis: "judged", ActorKind: ledgerview.Human, ActorID: "me", At: at,
			},
			// Newer, but its commit is not an ancestor of the tip: ignored.
			{
				ID: "v2", DocID: uid("SETUP.md"), VerifiedCommitOID: storetest.IdxOID(t, 99).String(), DocContentOID: f.b.String(),
				Method: "human_review", Basis: "judged", ActorKind: ledgerview.Human, ActorID: "me", At: at + 1000,
			},
			// An agent's attestation never sets a baseline.
			{
				ID: "v3", DocID: uid("NOTES.md"), VerifiedCommitOID: storetest.IdxOID(t, 3).String(), DocContentOID: f.b.String(),
				Method: "agent_attested", Basis: "attested", ActorKind: ledgerview.Agent, ActorID: "claude", At: at,
			},
		},
		VerificationDependencies: []ledgerview.VerificationDependency{
			{VerificationID: "v1", Ordinal: 0, DepKind: "file", Path: "src/a.go", ContentOID: f.a1.String(), Tier: "direct"},
			{VerificationID: "v1", Ordinal: 1, DepKind: "file", Path: "src/b.go", ContentOID: f.b.String(), Tier: "structural"},
			{VerificationID: "v1", Ordinal: 2, DepKind: "fact", FactKey: "node.version", FactValue: "18", Tier: "direct"},
			{VerificationID: "v1", Ordinal: 3, DepKind: "literal", Literal: "pnpm install", Tier: "direct"},
		},
		FindingStates: []ledgerview.FindingState{
			{
				Fingerprint: engine.Fingerprint(freshness.RuleStale, uid("TRIM.md"), freshness.StaleEvidenceKey),
				ActorKind:   ledgerview.Human, ActorID: "me", State: "historical", EvidenceHash: "e", At: at,
			},
			// A phone H never exempts a document.
			{
				Fingerprint: engine.Fingerprint(freshness.RuleStale, uid("NOTES.md"), freshness.StaleEvidenceKey),
				ActorKind:   ledgerview.Companion, ActorID: "phone", State: "historical", EvidenceHash: "e", At: at,
			},
		},
		DocOverrides: []ledgerview.DocOverride{{DocID: uid("docs/l.md"), Lifecycle: "superseded", ActorKind: ledgerview.Human, ActorID: "me", At: at}},
	}
	h := derivetest.New(t, derivetest.Options{
		AsOf: f.asOf, Ledger: rows,
		// The old side of commit 2's deletion of src/gone.go, which the history of deleted symbols reads.
		Extracted: map[string]adapter.Output{"src/gone.go": {Symbols: []adapter.SymbolRecord{{Name: "parse_v1"}}}},
		Bytes:     map[string][]byte{"src/gone.go": []byte("func parse_v1() {}\n")},
	})
	f.h = h
	c2 := storetest.IdxCommit(t, 2, 0)
	c2.Files = []store.CommitFile{
		{FileChange: changeOf(t, "src/a.go", f.a1, f.a0, 30, 10), Kind: store.FileSource},
		{FileChange: changeOf(t, "src/sym.go", f.s2, f.s1, 3, 1), Kind: store.FileSource},
		{FileChange: repo.FileChange{Status: repo.Deleted, Path: repoPath(t, "src/gone.go"), OldBlob: contentOID(t, 7), LinesDeleted: new(1)}, Kind: store.FileSource},
	}
	h.SeedCommit(&c2)
	c3 := storetest.IdxCommit(t, 3, 0)
	c3.Files = []store.CommitFile{{FileChange: changeOf(t, "src/a.go", f.a2, f.a1, 5, 5), Kind: store.FileSource}}
	h.SeedCommit(&c3)
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.UpsertSnapshot(store.Snapshot{
			Key: h.Key, Tip: storetest.IdxOID(t, 3), Default: true, State: store.SnapshotReady,
			Generation: 2, IndexedAt: storetest.Epoch,
		}); err != nil {
			return err
		}
		return tx.PutSnapshotFiles(h.Key, slices.Values([]store.SnapshotFile{
			{Path: repoPath(t, "src/a.go"), Content: f.a2, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
			{Path: repoPath(t, "src/b.go"), Content: f.b, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
			{Path: repoPath(t, "src/sym.go"), Content: f.s2, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
		}))
	}), "snapshot")
	parsed := &store.SourceParseRecord{Language: "go", Extractor: "heuristic@1", ParsedAt: storetest.Epoch}
	sym := func(name, sig, body string) store.SymbolRecord {
		return store.SymbolRecord{Name: name, QualifiedName: name, Kind: "function", StartLine: 1, EndLine: 2, SignatureHash: sig, BodyHash: body}
	}
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		recs := []store.ContentRecord{
			{OID: f.a2, AdapterID: "source", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("ab", 32), LineCount: 100, ParsedAt: storetest.Epoch},
			{OID: f.b, AdapterID: "source", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("ab", 32), LineCount: 10, ParsedAt: storetest.Epoch},
			{
				OID: f.s1, AdapterID: "source", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("ab", 32), LineCount: 20, ParsedAt: storetest.Epoch, SourceParse: parsed,
				Symbols: []store.SymbolRecord{sym("Decode", "h1", "b1"), sym("Encode", "e1", "x1")},
			},
			{
				OID: f.s2, AdapterID: "source", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("ab", 32), LineCount: 22, ParsedAt: storetest.Epoch, SourceParse: parsed,
				Symbols: []store.SymbolRecord{sym("Decode", "h2", "b1"), sym("Encode", "e1", "x2")},
			},
		}
		for i := range recs {
			if err := tx.PutContent(&recs[i]); err != nil {
				return err
			}
		}
		return tx.ReplaceFacts(h.Key, []store.FactRecord{{Key: "node.version", Value: "22", SourcePath: ".nvmrc", RuleID: "nvmrc@1"}})
	}), "contents")
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/arch.md", Intent: "architecture", Links: []derivetest.LinkSpec{
			{Target: "src/gone.go", Kind: refs.KindPathMention},
			{Target: "parse_v1", Kind: refs.KindSymbolMention},
			{Target: "old.md"},
			{Target: "l.md", Anchor: "nope"},
			{Target: "https://example.com", External: true},
			{Target: "src/planned.go", Kind: refs.KindPathMention},
			{Target: "plan_v2", Kind: refs.KindSymbolMention},
		}},
		derivetest.DocSpec{Path: "SETUP.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "TRIM.md"},
		derivetest.DocSpec{Path: "docs/l.md"},
		derivetest.DocSpec{Path: "docs/empty.md"},
		derivetest.DocSpec{Path: "NOTES.md"},
	)
	f.arch, f.setup, f.trim, f.lin, f.empty, f.notes = docs[0], docs[1], docs[2], docs[3], docs[4], docs[5]
	h.SeedResolutions(f.arch.Content,
		store.LinkResolution{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkMissingFile, TargetFile: repoPath(t, "src/gone.go")},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 1}, Status: store.LinkMissingSymbol},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 2}, Status: store.LinkMissingFile},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 3}, Status: store.LinkMissingAnchor, TargetDoc: f.lin.UID},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 4}, Status: store.LinkExternalUnchecked},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 5}, Status: store.LinkMissingFile, TargetFile: repoPath(t, "src/planned.go")},
		store.LinkResolution{Link: store.LinkKey{Ordinal: 6}, Status: store.LinkMissingSymbol},
	)
	node := func(kind engine.NodeKind, id string) engine.Node { return engine.Node{Kind: kind, ID: id} }
	edge := func(src derivetest.SeededDoc, dst engine.Node, tier engine.Tier) store.EdgeRecord {
		typ := engine.EdgeReferences
		if dst.Kind == engine.NodeSymbol {
			typ = engine.EdgeMentions
		}
		return store.EdgeRecord{Rule: refs.RuleLinks.String(), Layer: engine.L1, Edge: engine.Edge{
			Src: node(engine.NodeDoc, src.UID.String()), Type: typ, Dst: dst, Tier: tier, Confidence: map[engine.Tier]float64{engine.Direct: 1, engine.Structural: 0.5}[tier],
			Evidence: &engine.Evidence{Kind: engine.EvidenceLink, Path: src.Path.String(), StartLine: 3, EndLine: 3, Excerpt: dst.ID},
		}}
	}
	edges := []store.EdgeRecord{
		edge(f.arch, node(engine.NodeFile, "src/a.go"), engine.Direct),
		edge(f.arch, node(engine.NodeFile, "src/b.go"), engine.Structural),
		edge(f.arch, node(engine.NodeSymbol, "src/sym.go::Decode"), engine.Direct),
		edge(f.arch, node(engine.NodeSymbol, "src/sym.go::Encode"), engine.Direct),
		edge(f.arch, node(engine.NodeDoc, f.lin.UID.String()), engine.Direct),
		edge(f.trim, node(engine.NodeFile, "src/a.go"), engine.Direct),
		edge(f.notes, node(engine.NodeFile, "src/b.go"), engine.Direct),
		edge(f.setup, node(engine.NodeFile, "src/a.go"), engine.Direct),
	}
	slices.SortFunc(edges, func(x, y store.EdgeRecord) int {
		return strings.Compare(x.Edge.Src.ID+string(x.Edge.Dst.Kind)+x.Edge.Dst.ID, y.Edge.Src.ID+string(y.Edge.Dst.Kind)+y.Edge.Dst.ID)
	})
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, refs.RuleLinks.String(), engine.L1, slices.Values(edges))
	}), "edges")
	return f
}

func changeOf(t *testing.T, path string, blob, old core.ContentOID, added, deleted int) repo.FileChange {
	t.Helper()
	return repo.FileChange{Status: repo.Modified, Path: repoPath(t, path), Blob: blob, OldBlob: old, LinesAdded: new(added), LinesDeleted: new(deleted)}
}

// runFreshness begins the L2 pass and runs the engine; it returns the doc_scores rows by uid.
func runFreshness(t *testing.T, f *freshnessFixture) map[core.DocUID]store.DocScoreRecord {
	t.Helper()
	h := f.h
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error { return tx.BeginL2(h.Key, h.AsOf, h.Ledger.Hash()) }), "BeginL2")
	spec := freshnessEngine(t).Spec()
	storetest.NoErr(t, freshnessEngine(t).Run(t.Context(), h.EnvFor(&spec)), "Run")
	rows, _, err := h.Scores.DocScores(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "DocScores")
	out := map[core.DocUID]store.DocScoreRecord{}
	for i := range rows {
		out[rows[i].Doc] = rows[i]
	}
	return out
}

// freshnessPart decodes the "freshness" part of a doc_scores explanation.
func freshnessPart(t *testing.T, r *store.DocScoreRecord) map[string]any {
	t.Helper()
	var m map[string]map[string]any
	storetest.NoErr(t, json.Unmarshal([]byte(r.Explanation), &m), "explanation")
	return m["freshness"]
}

func signalByID(part map[string]any, id string) map[string]any {
	sigs, _ := part["signals"].([]any)
	for _, s := range sigs {
		if m := s.(map[string]any); m["id"] == id {
			return m
		}
	}
	return nil
}

func TestFreshnessEngineScoresTheSnapshot(t *testing.T) {
	f := newFreshnessFixture(t)
	scores := runFreshness(t, f)

	arch := scores[f.arch.UID]
	part := freshnessPart(t, &arch)
	// churn: a.go +35 −15 over 80 lines at b (δ 1), b.go structural δ 0, Decode signature δ 1, Encode body δ 0.5:
	// C = 2.5 / 3.5. missing: src/gone.go and parse_v1 (30), which history deleted; src/planned.go and plan_v2 never
	// existed, so they are not built yet and charge nothing (greenfield D2). links: old.md and l.md#nope (3 + 2). related: docs/l.md
	// is superseded by a human override (2.5).
	want := map[string]float64{"churn": 28.6, "missing": 30, "links": 5, "related": 2.5}
	for id, p := range want {
		if s := signalByID(part, id); s == nil || s["points"] != p {
			t.Errorf("arch %s = %v, want %v points", id, s, p)
		}
	}
	if arch.Band != store.BandStale || arch.Freshness == nil || *arch.Freshness != 33 || arch.BaselineKind != store.BaselineLastChange ||
		arch.BaselineCommit != storetest.IdxOID(t, 1) {
		t.Errorf("arch = %+v (score %v)", arch, arch.Freshness)
	}
	if items := signalByID(part, "missing")["items"]; fmt.Sprint(items) != "[parse_v1 src/gone.go]" {
		t.Errorf("missing items = %v", items)
	}
	if top := fmt.Sprint(signalByID(part, "churn")["top"]); !strings.Contains(top, "src/a.go") || !strings.Contains(top, "+35 −15") ||
		!strings.Contains(top, "Decode()") {
		t.Errorf("churn top = %s", top)
	}

	setup := scores[f.setup.UID]
	part = freshnessPart(t, &setup)
	if setup.BaselineKind != store.BaselineVerification || setup.BaselineCommit != storetest.IdxOID(t, 2) {
		t.Errorf("setup baseline = %v %v", setup.BaselineKind, setup.BaselineCommit)
	}
	// Lockfile: a.go changed by commit 3 only (+5 −5 over 100 lines: δ 1/3), b.go equal, node.version 18 -> 22.
	if s := signalByID(part, "churn"); s == nil || s["detail"] != "2 of 3 dependencies changed (weighted drift 0.44)" {
		t.Errorf("setup churn = %v", s)
	}
	if nc := fmt.Sprint(part["not_considered"]); !strings.Contains(nc, "1 lockfile literal entry") {
		t.Errorf("setup not_considered = %s", nc)
	}
	if setup.AgeDays != 10 {
		t.Errorf("setup age = %v, want 10 (from the verification)", setup.AgeDays)
	}

	if trim := scores[f.trim.UID]; trim.Band != store.BandExempt || trim.Freshness != nil {
		t.Errorf("trim (human historical) = %+v", trim)
	}
	if lin := scores[f.lin.UID]; lin.Band != store.BandExempt {
		t.Errorf("docs/l.md (human superseded) = %+v", lin)
	}
	if empty := scores[f.empty.UID]; empty.Band != store.BandUnknown || empty.Freshness != nil {
		t.Errorf("empty = %+v", empty)
	}
	if notes := scores[f.notes.UID]; notes.Band != store.BandFresh || notes.BaselineKind != store.BaselineLastChange {
		t.Errorf("notes (phone historical, agent attestation) = %+v", notes)
	}

	cands := f.h.Candidates()
	if len(cands) != 1 || cands[0].Rule != freshness.RuleStale || cands[0].SubjectKey != f.arch.UID.String() {
		t.Fatalf("candidates = %+v", cands)
	}
	rules, err := engine.NewRuleSet(freshness.Rules())
	storetest.NoErr(t, err, "NewRuleSet")
	if _, err := engine.NewFinding(&cands[0], rules); err != nil {
		t.Errorf("NewFinding: %v", err)
	}
}

func TestFreshnessEngineIsDeterministic(t *testing.T) {
	f := newFreshnessFixture(t)
	first := runFreshness(t, f)
	firstCands := f.h.Candidates()
	second := runFreshness(t, f)
	for uid, r := range first {
		if s := second[uid]; s.Explanation != r.Explanation || s.Band != r.Band || s.AgeDays != r.AgeDays {
			t.Errorf("%s differs between runs:\n%s\n%s", uid, r.Explanation, s.Explanation)
		}
	}
	if len(firstCands) != 1 {
		t.Errorf("candidates = %d", len(firstCands))
	}
}

func TestFreshnessEngineNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	if err := freshnessEngine(t).Run(t.Context(), h.Env(engine.L1)); err == nil {
		t.Error("Run in the L1 pass succeeded")
	}
}

// TestFreshnessEdgeCases covers a partial clone (commit_files without numstat: δ 0.5, "size of change unknown"),
// a symbol whose baseline blob was never extracted (file drift instead), and commits dated after as_of (the
// futureCommits fixture: t clamps at 0 and the change is counted).
func TestFreshnessEdgeCases(t *testing.T) {
	asOf := storetest.Epoch.Add(-10 * 24 * time.Hour)
	h := derivetest.New(t, derivetest.Options{AsOf: asOf})
	d0, d1, c0, c1 := contentOID(t, 10), contentOID(t, 11), contentOID(t, 12), contentOID(t, 13)
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertRepository(repo.Facts{
			WorktreeRoot: t.TempDir(), CommonDir: t.TempDir(), ObjectFormat: repo.SHA1, DefaultRef: "refs/heads/main",
			RootCommit: storetest.IdxOID(t, 0), PartialClone: true,
		}, repo.VolumeLocal, repo.WatchPolling)
	}), "partial clone")
	c2 := storetest.IdxCommit(t, 2, 0)
	unsized := changeOf(t, "src/d.go", d1, d0, 0, 0)
	unsized.LinesAdded, unsized.LinesDeleted = nil, nil
	c2.Files = []store.CommitFile{
		{FileChange: unsized, Kind: store.FileSource},
		{FileChange: changeOf(t, "src/c.go", c1, c0, 8, 2), Kind: store.FileSource},
	}
	h.SeedCommit(&c2)
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		if err := tx.UpsertSnapshot(store.Snapshot{
			Key: h.Key, Tip: storetest.IdxOID(t, 2), Default: true, State: store.SnapshotReady,
			Generation: 2, IndexedAt: storetest.Epoch,
		}); err != nil {
			return err
		}
		return tx.PutSnapshotFiles(h.Key, slices.Values([]store.SnapshotFile{
			{Path: repoPath(t, "src/c.go"), Content: c1, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
			{Path: repoPath(t, "src/d.go"), Content: d1, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
		}))
	}), "snapshot")
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		// c0, the baseline blob of src/c.go, was never extracted.
		c := store.ContentRecord{
			OID: c1, AdapterID: "source", AdapterVersion: 1, NormalizedSHA256: strings.Repeat("ab", 32),
			LineCount: 40, ParsedAt: storetest.Epoch,
			SourceParse: &store.SourceParseRecord{Language: "go", Extractor: "heuristic@1", ParsedAt: storetest.Epoch},
			Symbols:     []store.SymbolRecord{{Name: "Run", QualifiedName: "Run", Kind: "function", StartLine: 1, EndLine: 3, SignatureHash: "s", BodyHash: "b"}},
		}
		return tx.PutContent(&c)
	}), "contents")
	docs := h.Seed(derivetest.DocSpec{Path: "docs/run.md", Intent: "specification"})
	doc := docs[0]
	edges := []store.EdgeRecord{
		{Rule: refs.RuleLinks.String(), Layer: engine.L1, Edge: engine.Edge{
			Src:  engine.Node{Kind: engine.NodeDoc, ID: doc.UID.String()},
			Type: engine.EdgeMentions, Dst: engine.Node{Kind: engine.NodeSymbol, ID: "src/c.go::Run"}, Tier: engine.Direct, Confidence: 1,
		}},
		{Rule: refs.RuleLinks.String(), Layer: engine.L1, Edge: engine.Edge{
			Src:  engine.Node{Kind: engine.NodeDoc, ID: doc.UID.String()},
			Type: engine.EdgeReferences, Dst: engine.Node{Kind: engine.NodeFile, ID: "src/d.go"}, Tier: engine.Direct, Confidence: 1,
		}},
	}
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, refs.RuleLinks.String(), engine.L1, slices.Values(edges))
	}), "edges")
	f := &freshnessFixture{h: h}
	r := runFreshness(t, f)[doc.UID]
	part := freshnessPart(t, &r)
	top := fmt.Sprint(signalByID(part, "churn")["top"])
	if !strings.Contains(top, "size of change unknown (partial clone)") || !strings.Contains(top, "never extracted") {
		t.Errorf("churn top = %s", top)
	}
	// c.go: +8 −2 over 34 lines at b: δ 10/20 = 0.5; d.go: δ 0.5 (partial clone).
	if s := signalByID(part, "churn"); s["detail"] != "2 of 2 dependencies changed (weighted drift 0.50)" {
		t.Errorf("churn = %v", s)
	}
	b := part["baseline"].(map[string]any)
	if r.AgeDays != 0 || b["ignored_future_commits"] != 1.0 {
		t.Errorf("age %v baseline %v: want t clamped to 0 and the future-dated change counted", r.AgeDays, b)
	}
}
