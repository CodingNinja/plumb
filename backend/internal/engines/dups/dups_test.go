package dups_test

import (
	"fmt"
	//plumblint:ignore enginepurity test only: reads the fixture documents of the entropy-small profile
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/markdown/fingerprint"
	"plumb.app/backend/internal/testsupport"
)

// words builds n distinct pseudo-words from a seed with a tiny LCG (the engine packages take no math/rand).
func words(seed uint64, n int) string {
	var b strings.Builder
	x := seed*6364136223846793005 + 1442695040888963407
	for i := range n {
		x = x*6364136223846793005 + 1442695040888963407
		fmt.Fprintf(&b, "w%x ", x>>40)
		if i%12 == 11 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func docOf(id, path, text string) (dups.Doc, []string) {
	fp := fingerprint.ForDocument(text)
	norm := fingerprint.NormalizedText(text)
	return dups.Doc{
		ID: id, Path: path, ContentOID: "c-" + id, NormalizedSHA256: fp.NormalizedSHA256,
		MinHash: slices.Clone(fp.MinHash[:]), Words: len(fingerprint.Words(norm)),
	}, fingerprint.Shingles(norm)
}

func TestExactGroupsByNormalizedHash(t *testing.T) {
	text := words(1, 80)
	a, _ := docOf("a", "docs/setup.md", text)
	b, _ := docOf("b", "docs/setup-copy.md", "---\ntitle: x\n---\n"+strings.ReplaceAll(text, "\n", "\n\n"))
	c, _ := docOf("c", "z/third.md", text)
	other, _ := docOf("d", "other.md", words(2, 80))
	empty1, _ := docOf("e", "e1.md", "")
	empty2, _ := docOf("f", "e2.md", "   \n")
	got := dups.Exact([]dups.Doc{c, other, a, empty1, b, empty2})
	want := []dups.Pair{{Copy: "a", Original: "b"}, {Copy: "c", Original: "b"}}
	if !slices.Equal(got, want) {
		t.Fatalf("Exact = %v, want %v (original = first by path; empty documents never match)", got, want)
	}
}

func TestExempt(t *testing.T) {
	for _, tc := range []struct {
		intent   string
		gen, lfs bool
		want     bool
		name     string
	}{
		{"readme", false, false, false, "ordinary"},
		{"generated_reference", false, false, true, "generated intent"},
		{"lfs_pointer", false, false, true, "lfs intent"},
		{"other", true, false, true, "generated flag"},
		{"other", false, true, true, "lfs flag"},
	} {
		if got := dups.Exempt(tc.intent, tc.gen, tc.lfs); got != tc.want {
			t.Errorf("%s: Exempt = %v", tc.name, got)
		}
	}
}

func TestScoreAndClassify(t *testing.T) {
	a := []string{"1", "2", "3", "4", "5", "5"}
	b := []string{"4", "5", "6", "7"}
	s := dups.Score(a, b)
	if s.Shared != 2 || s.A != 5 || s.B != 4 {
		t.Fatalf("sizes = %+v", s)
	}
	if s.Jaccard != 2.0/7 || s.AInB != 2.0/5 || s.BInA != 2.0/4 {
		t.Fatalf("scores = %+v", s)
	}
	if got := dups.Score(nil, nil); got.Jaccard != 0 || got.AInB != 0 {
		t.Fatalf("empty sets = %+v", got)
	}
	for _, tc := range []struct {
		s    dups.Similarity
		want dups.Class
	}{
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.80, AInB: 0.9, BInA: 0.9}, dups.ClassNear},
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.79, AInB: 0.69, BInA: 0.69}, dups.ClassSubstantial},
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.70, AInB: 0.83, BInA: 0.8}, dups.ClassNear},
		{dups.Similarity{A: 10, B: 100, Jaccard: 0.1, AInB: 1, BInA: 0.1}, dups.ClassNone},
		// m4-32: containment alone needs J >= 0.60 and 50 shingles on both sides.
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.59, AInB: 0.9, BInA: 0.9}, dups.ClassSubstantial},
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.60, AInB: 0.9, BInA: 0.9}, dups.ClassNear},
		{dups.Similarity{A: 49, B: 100, Jaccard: 0.45, AInB: 1, BInA: 0.5}, dups.ClassNone},
		{dups.Similarity{A: 50, B: 60, Jaccard: 0.60, AInB: 0.8, BInA: 0.7}, dups.ClassNear},
		{dups.Similarity{A: 49, B: 60, Jaccard: 0.60, AInB: 0.8, BInA: 0.7}, dups.ClassSubstantial},
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.5, AInB: 0.5, BInA: 0.5}, dups.ClassSubstantial},
		{dups.Similarity{A: 100, B: 100, Jaccard: 0.49, AInB: 0.5, BInA: 0.5}, dups.ClassNone},
	} {
		if got := dups.Classify(tc.s); got != tc.want {
			t.Errorf("Classify(%+v) = %q, want %q", tc.s, got, tc.want)
		}
	}
}

func TestNearPairFindsOverlap(t *testing.T) {
	base := words(7, 300)
	// B keeps the first 85% of A's words and appends new ones: a high Jaccard and containment.
	cut := len(strings.Fields(base)) * 85 / 100
	bText := strings.Join(strings.Fields(base)[:cut], " ") + " " + words(8, 20)
	a, sa := docOf("a", "A.md", base)
	b, sb := docOf("b", "B.md", bText)
	c, _ := docOf("c", "C.md", words(9, 300))
	pairs, st := dups.NearCandidates([]dups.Doc{c, b, a})
	if !slices.Contains(pairs, dups.Pair{Copy: "b", Original: "a"}) {
		t.Fatalf("candidates = %v, want a/b", pairs)
	}
	if st.Candidates != len(pairs) {
		t.Errorf("Stats = %+v for %d pairs", st, len(pairs))
	}
	sim := dups.Score(sa, sb)
	if dups.Classify(sim) != dups.ClassNear {
		t.Errorf("similarity %+v is not near", sim)
	}
}

func TestNearCandidatesSkipExactAndUnusable(t *testing.T) {
	text := words(3, 100)
	a, _ := docOf("a", "a.md", text)
	b, _ := docOf("b", "b.md", text)
	noSig := a
	noSig.ID, noSig.MinHash = "n", nil
	got, _ := dups.NearCandidates([]dups.Doc{a, b, noSig})
	if len(got) != 0 {
		t.Fatalf("exact duplicates and documents without a signature are not near candidates: %v", got)
	}
}

func TestNearCandidatesAreSubQuadratic(t *testing.T) {
	const n = 2000
	docs := make([]dups.Doc, 0, n)
	for i := range n {
		d, _ := docOf(fmt.Sprintf("d%04d", i), fmt.Sprintf("docs/%04d.md", i), words(uint64(i)+100, 120))
		docs = append(docs, d)
	}
	// Twenty planted near pairs: the second text is the first with its last 10% replaced.
	for i := range 20 {
		fields := strings.Fields(words(uint64(i)+100, 120))
		text := strings.Join(fields[:len(fields)*9/10], " ") + " " + words(uint64(5000+i), 12)
		d, _ := docOf(fmt.Sprintf("p%04d", i), fmt.Sprintf("docs/p%04d.md", i), text)
		docs = append(docs, d)
	}
	pairs, st := dups.NearCandidates(docs)
	all := len(docs) * (len(docs) - 1) / 2
	t.Logf("%d documents: %d candidate pairs of %d possible (%d buckets skipped)", len(docs), st.Candidates, all, st.SkippedBuckets)
	if st.Candidates*100 > all {
		t.Errorf("candidates = %d of %d pairs: the LSH is not sub-quadratic", st.Candidates, all)
	}
	for i := range 20 {
		p := dups.Pair{Copy: fmt.Sprintf("p%04d", i), Original: fmt.Sprintf("d%04d", i)}
		// The planted copy sorts after "docs/NNNN.md"? "docs/p" > "docs/0": it is the copy.
		if !slices.Contains(pairs, p) {
			t.Errorf("planted pair %v is not a candidate", p)
		}
	}
	again, _ := dups.NearCandidates(docs)
	if !slices.Equal(pairs, again) {
		t.Error("NearCandidates is not deterministic")
	}
}

func section(doc, path string, ordinal int, heading, body string) dups.Section {
	fp := fingerprint.ForSection(body)
	return dups.Section{
		Doc: doc, DocPath: path, ContentOID: "c-" + doc, Ordinal: ordinal, Path: heading, Heading: heading,
		BodySHA256: fp.BodySHA256, SimHash: fp.SimHash,
	}
}

func TestSectionDuplicates(t *testing.T) {
	body := words(11, 60)
	secs := []dups.Section{
		section("op", "docs/operator-guide.md", 2, "Calibrating the sensor offsets", body),
		section("db", "docs/dashboard.md", 1, "Calibrating the sensor offsets", body),
		section("x", "docs/x.md", 1, "Unrelated", words(12, 60)),
		section("same", "docs/dashboard.md", 3, "Twice in one doc", body),
	}
	secs[3].Doc = "db"
	got, st := dups.Sections(secs, nil)
	if len(got) == 0 || got[0].Hamming != 0 || got[0].Class != dups.SectionDuplicate {
		t.Fatalf("matches = %+v", got)
	}
	if got[0].A.DocPath != "docs/dashboard.md" || got[0].B.DocPath != "docs/operator-guide.md" || got[0].A.Heading != "Calibrating the sensor offsets" {
		t.Errorf("first match = %+v", got[0])
	}
	for _, m := range got {
		if m.A.Doc == m.B.Doc {
			t.Errorf("a section is not a duplicate of one in the same document: %+v", m)
		}
	}
	if st.Candidates == 0 {
		t.Error("no candidates counted")
	}
	skipped, _ := dups.Sections(secs, func(a, b string) bool { return true })
	if len(skipped) != 0 {
		t.Errorf("skip ignored: %v", skipped)
	}
	edges, err := dups.SectionEdges(got)
	if err != nil || len(edges) != 1 {
		t.Fatalf("edges = %v, %v", edges, err)
	}
	e := edges[0]
	if e.Type != engine.EdgeDuplicates || e.Src.ID != "op" || e.Dst.ID != "db" || e.Tier != engine.Structural || e.Evidence == nil {
		t.Errorf("edge = %+v", e)
	}
}

func TestSharedSections(t *testing.T) {
	a := []dups.Section{{Path: "A", BodySHA256: "1"}, {Path: "B", BodySHA256: "2"}, {Path: "C"}}
	b := []dups.Section{{Path: "X", BodySHA256: "2"}, {Path: "Y"}}
	if got := dups.SharedSections(a, b); !slices.Equal(got, []string{"B"}) {
		t.Errorf("SharedSections = %v", got)
	}
}

func TestLooksAuthoritativeAndSeverity(t *testing.T) {
	for _, tc := range []struct {
		label string
		a     int
		want  bool
	}{
		{"source_of_truth", 60, true},
		{"current", 85, true},
		{"current", 59, false},
		{"proposal", 90, false},
		{"working_notes", 70, false},
		{"", 60, true},
		{"", 50, false},
	} {
		if got := dups.LooksAuthoritative(tc.label, tc.a); got != tc.want {
			t.Errorf("LooksAuthoritative(%q, %d) = %v", tc.label, tc.a, got)
		}
	}
	if dups.ExactSeverity(true) != engine.High || dups.ExactSeverity(false) != engine.Medium {
		t.Error("ExactSeverity")
	}
}

func TestRulesRegister(t *testing.T) {
	rs, err := engine.NewRuleSet(dups.Rules())
	if err != nil {
		t.Fatalf("NewRuleSet: %v", err)
	}
	if _, ok := rs.Lookup(dups.RuleExact); !ok {
		t.Error("exact rule missing")
	}
}

func TestFindingCandidateIsValid(t *testing.T) {
	rs, err := engine.NewRuleSet(dups.Rules())
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []engine.RuleID{dups.RuleExact, dups.RuleNear} {
		f := dups.Finding{
			Rule:     rule,
			Newer:    dups.Doc{ID: "n", Path: "docs/setup-copy.md", ContentOID: "c1"},
			Older:    dups.Doc{ID: "o", Path: "docs/setup.md", ContentOID: "c2"},
			Detail:   dups.Detail{Class: dups.ClassNear, Jaccard: 0.7, Containment: 0.83, SharedSections: []string{"Install"}},
			Severity: engine.Medium,
		}
		c, err := f.Candidate()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.NewFinding(&c, rs); err != nil {
			t.Errorf("%s: NewFinding: %v", rule, err)
		}
	}
	bad := dups.Finding{Rule: dups.EdgeNear}
	if _, err := bad.Candidate(); err == nil {
		t.Error("an edge rule produced a candidate")
	}
}

// TestFixtureNearPair checks the entropy-small pair of the plan: TRIM_PLAN_V2.md against TRIM_ARCHITECTURE.md has a
// Jaccard of about 0.70 and a containment of about 0.83, and docs/setup-copy.md is an exact copy of docs/setup.md.
func TestFixtureNearPair(t *testing.T) {
	dir := testsupport.Fixture(t, "small", "telltale")
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // G304: a fixed fixture file name.
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	plan, sp := docOf("plan", "TRIM_PLAN_V2.md", read("TRIM_PLAN_V2.md"))
	arch, sa := docOf("arch", "TRIM_ARCHITECTURE.md", read("TRIM_ARCHITECTURE.md"))
	sim := dups.Score(sp, sa)
	t.Logf("TRIM_PLAN_V2 vs TRIM_ARCHITECTURE: jaccard %.3f, containment %.3f (%+v)", sim.Jaccard, sim.Contained(), sim)
	if sim.Jaccard < 0.65 || sim.Jaccard > 0.75 || sim.Contained() < 0.78 || sim.Contained() > 0.88 {
		t.Errorf("similarity %+v is not J ~0.70, containment ~0.83", sim)
	}
	if dups.Classify(sim) != dups.ClassNear {
		t.Errorf("class = %q", dups.Classify(sim))
	}
	cand, _ := dups.NearCandidates([]dups.Doc{plan, arch})
	if len(cand) != 1 {
		t.Errorf("the LSH missed the fixture pair: %v", cand)
	}
	setup, _ := docOf("setup", "docs/setup.md", read("docs/setup.md"))
	copyDoc, _ := docOf("copy", "docs/setup-copy.md", read("docs/setup-copy.md"))
	if got := dups.Exact([]dups.Doc{setup, copyDoc}); len(got) != 1 || got[0].Copy != "setup" {
		t.Errorf("Exact = %v", got)
	}
}
