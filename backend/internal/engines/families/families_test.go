package families_test

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
)

func TestStem(t *testing.T) {
	tests := []struct{ path, want string }{
		{"docs/architecture.md", "architecture"},
		{"docs/architecture-new.md", "architecture"},
		{"docs/architecture-final.md", "architecture"},
		{"docs/architecture-final-v2.md", "architecture"},
		{"docs/architecture_old.md", "architecture"},
		{"docs/architecture.latest.md", "architecture"},
		{"docs/Architecture Updated.md", "architecture"},
		{"docs/ARCHITECTURE-REVISED.md", "architecture"},
		{"docs/architecture-draft.md", "architecture"},
		{"docs/architecture-wip.md", "architecture"},
		{"docs/architecture-copy.md", "architecture"},
		{"docs/architecture-backup.md", "architecture"},
		{"docs/architecture-v12.md", "architecture"},
		{"docs/architecture V3.md", "architecture"},
		{"docs/architecture (2).md", "architecture"},
		{"docs/architecture(1).md", "architecture"},
		{"docs/architecture-20260131.md", "architecture"},
		{"docs/architecture_2026-01-31.md", "architecture"},
		{"docs/2026-01-31-architecture.md", "architecture"},
		{"docs/setup-guide.md", "setup-guide"},
		{"docs/setup_guide.md", "setup-guide"},
		{"docs/Setup.Guide.final.md", "setup-guide"},
		{"docs/api-v2-reference.md", "api-reference"},
		{"docs/newsletter.md", "newsletter"},
		{"docs/v2ray.md", "v2ray"},
		{"docs/notes-1234567.md", "notes-1234567"},
		{"README", "readme"},
		{"draft.md", ""},
		{"docs/Final (2).md", ""},
	}
	for _, tc := range tests {
		if got := families.Stem(tc.path); got != tc.want {
			t.Errorf("Stem(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestStemEveryToken(t *testing.T) {
	for _, tok := range []string{"new", "old", "final", "latest", "updated", "revised", "draft", "wip", "copy", "backup", "v1", "(7)", "20261231", "2026-12-31"} {
		for _, sep := range []string{"-", "_", ".", " "} {
			for _, name := range []string{"plan" + sep + tok + ".md", "plan" + sep + strings.ToUpper(tok) + ".md"} {
				if got := families.Stem("a/" + name); got != "plan" {
					t.Errorf("Stem(%q) = %q, want plan", name, got)
				}
			}
		}
	}
}

func doc(path string, inbound int, changed int64) families.Doc {
	return families.Doc{ID: "u-" + path, Path: path, ContentOID: "c-" + path, Intent: "architecture", Inbound: inbound, ChangedAt: changed}
}

func TestFamiliesArchitecture(t *testing.T) {
	docs := []families.Doc{
		doc("docs/architecture.md", 3, 100), doc("docs/architecture-new.md", 1, 200),
		doc("docs/architecture-final.md", 7, 300), doc("docs/architecture-final-v2.md", 7, 400),
		doc("other/architecture-new.md", 0, 1), doc("docs/lonely.md", 9, 1), doc("draft.md", 0, 1), doc("final.md", 0, 1),
	}
	fams := families.Families(docs, nil)
	if len(fams) != 1 {
		t.Fatalf("families = %+v", fams)
	}
	f := fams[0]
	if f.Dir != "docs" || f.Stem != "architecture" || len(f.Members) != 4 {
		t.Fatalf("family = %+v", f)
	}
	if got := f.Members[f.Winner].Path; got != "docs/architecture-final-v2.md" {
		t.Errorf("winner = %s (tie on inbound goes to the most recent change)", got)
	}
	edges, err := families.VersionEdges(fams)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 3 {
		t.Fatalf("edges = %d", len(edges))
	}
	for _, e := range edges {
		if e.Dst.ID != "u-docs/architecture-final-v2.md" || e.Type != engine.EdgeDuplicates || e.Tier != engine.Structural || e.Src.ID == e.Dst.ID {
			t.Errorf("edge = %+v", e)
		}
		d, err := families.ParseDetail(e.Evidence.Detail)
		if err != nil {
			t.Fatal(err)
		}
		if d.ClusterKind != families.KindVersionFamily || d.Winner != e.Dst.ID || d.Role != families.RoleSuperseded || len(d.Members) != 4 ||
			d.Members[0].Role != families.RoleCanonical || d.Members[0].Inbound != 7 || d.Stem != "architecture" {
			t.Errorf("detail = %+v", d)
		}
	}
}

func TestWinnerRules(t *testing.T) {
	win := func(docs ...families.Doc) string {
		f := families.Families(docs, nil)[0]
		return f.Members[f.Winner].Path
	}
	if got := win(doc("a/x.md", 5, 1), doc("a/x-new.md", 2, 900)); got != "a/x.md" {
		t.Errorf("most inbound must win over newer: %s", got)
	}
	if got := win(doc("a/x.md", 2, 5), doc("a/x-new.md", 2, 9)); got != "a/x-new.md" {
		t.Errorf("tie goes to the newer: %s", got)
	}
	if got := win(doc("a/x.md", 2, 5), doc("a/x-new.md", 2, 5)); got != "a/x-new.md" {
		t.Errorf("full tie goes to the first path: %s", got)
	}
	if got := win(doc("a/x.md", 0, 0), doc("a/x-new.md", 0, 7)); got != "a/x-new.md" {
		t.Errorf("unknown time loses: %s", got)
	}
}

func TestFamiliesScopeSeam(t *testing.T) {
	docs := []families.Doc{doc("docs/a.md", 0, 1), doc("docs/a-new.md", 0, 2)}
	scope := func(d *families.Doc) string {
		if strings.HasSuffix(d.Path, "-new.md") {
			return "other"
		}
		return "core"
	}
	if got := families.Families(docs, scope); len(got) != 0 {
		t.Errorf("different scopes must not form a family: %+v", got)
	}
	if got := families.Families(docs, func(*families.Doc) string { return "core" }); len(got) != 1 || got[0].Scope != "core" {
		t.Errorf("same scope = %+v", got)
	}
}

func TestFamiliesSubsystemScopeSpansDirectories(t *testing.T) {
	docs := []families.Doc{doc("docs/a/guide.md", 0, 1), doc("docs/b/guide-new.md", 0, 2), doc("docs/c/guide-old.md", 0, 1)}
	scope := func(d *families.Doc) string {
		if strings.HasPrefix(d.Path, "docs/c/") {
			return ""
		}
		return "core"
	}
	if got := families.Families(docs, nil); len(got) != 0 {
		t.Fatalf("without scope, different directories form no family: %+v", got)
	}
	got := families.Families(docs, scope)
	if len(got) != 1 || len(got[0].Members) != 2 || got[0].Scope != "core" || got[0].Dir != "" {
		t.Fatalf("one subsystem family over two directories, the unscoped doc left out: %+v", got)
	}
}

func TestFamiliesDeterministic(t *testing.T) {
	var docs []families.Doc
	for i := range 6 {
		docs = append(docs, doc(fmt.Sprintf("d%d/x-v%d.md", i%2, i), i, int64(i)))
	}
	docs = append(docs, doc("d0/x.md", 1, 1), doc("d1/x.md", 1, 1))
	first, err := families.VersionEdges(families.Families(docs, nil))
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(docs)
	second, err := families.VersionEdges(families.Families(docs, nil))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first, json.Deterministic(true))
	b, _ := json.Marshal(second, json.Deterministic(true))
	if !bytes.Equal(a, b) || len(first) == 0 {
		t.Error("the order of the input changed the edges")
	}
}

func topicDoc(path, intent string, refs, headings []string) families.Doc {
	return families.Doc{ID: "u-" + path, Path: path, ContentOID: "c-" + path, Intent: intent, Refs: refs, Headings: headings}
}

func TestSameTopic(t *testing.T) {
	refs := []string{"file:a.go", "file:b.go", "file:c.go", "file:d.go", "file:e.go"}
	heads := []string{"Sensor calibration", "Offsets and gains"}
	docs := []families.Doc{
		topicDoc("docs/b.md", "architecture", refs, heads),
		topicDoc("docs/a.md", "specification", refs[:4], []string{"Calibration of sensor", "Gains"}),
		topicDoc("docs/plan.md", "plan", refs, heads),                                                     // intent family differs
		topicDoc("docs/other.md", "architecture", []string{"file:a.go", "file:z.go", "file:y.go"}, heads), // J = 1/7
		topicDoc("docs/unrelated.md", "architecture", refs, []string{"Release process", "Tagging"}),       // cosine 0
		topicDoc("docs/norefs.md", "architecture", nil, heads),
		topicDoc("docs/gen.md", "generated_reference", refs, heads),
	}
	pairs, st := families.SameTopic(docs, nil)
	if len(pairs) != 1 || pairs[0].A.Path != "docs/a.md" || pairs[0].B.Path != "docs/b.md" || pairs[0].IntentFamily != "design" {
		t.Fatalf("pairs = %+v", pairs)
	}
	if p := pairs[0]; p.RefJaccard != 0.8 || p.HeadingCosine < 0.5 || p.SharedRefs != 4 {
		t.Errorf("pair = %+v", p)
	}
	if st.Candidates < 1 {
		t.Errorf("stats = %+v", st)
	}
	if got, _ := families.SameTopic(docs, func(a, b *families.Doc) bool { return true }); len(got) != 0 {
		t.Errorf("skip ignored: %+v", got)
	}
	edges, err := families.TopicEdges(pairs)
	if err != nil || len(edges) != 1 {
		t.Fatalf("edges = %+v, %v", edges, err)
	}
	e := edges[0]
	d, _ := families.ParseDetail(e.Evidence.Detail)
	if e.Src.ID != "u-docs/b.md" || e.Dst.ID != "u-docs/a.md" || d.ClusterKind != families.KindSameTopic || d.RefJaccard != 0.8 || d.IntentFamily != "design" {
		t.Errorf("edge = %+v detail = %+v", e, d)
	}
}

func TestSameTopicThresholds(t *testing.T) {
	// 3 shared of 5 distinct = 0.6 exactly passes; 2 of 4 = 0.5 does not.
	h := []string{"alpha beta"}
	at := []families.Doc{topicDoc("a.md", "plan", []string{"1", "2", "3", "4"}, h), topicDoc("b.md", "plan", []string{"1", "2", "3", "5"}, h)}
	if got, _ := families.SameTopic(at, nil); len(got) != 1 || got[0].RefJaccard != 0.6 { // 3/5 = 0.6
		t.Errorf("Jaccard 0.6 must pass: %+v", got)
	}
	below := []families.Doc{topicDoc("a.md", "plan", []string{"1", "2", "3"}, h), topicDoc("b.md", "plan", []string{"1", "2", "4"}, h)}
	if got, _ := families.SameTopic(below, nil); len(got) != 0 { // 2/4 = 0.5
		t.Errorf("Jaccard 0.5 must not pass: %+v", got)
	}
	// Heading cosine exactly 0.5: terms {a,b,c,d}x1 vs {a,b,x,y}x1 -> 2/4 = 0.5 passes.
	cos := []families.Doc{
		topicDoc("a.md", "plan", []string{"1"}, []string{"aaa bbb ccc ddd"}), topicDoc("b.md", "plan", []string{"1"}, []string{"aaa bbb xxx yyy"}),
	}
	if got, _ := families.SameTopic(cos, nil); len(got) != 1 {
		t.Errorf("cosine 0.5 must pass: %+v", got)
	}
}

func TestSameTopicSkipsHugeBuckets(t *testing.T) {
	var docs []families.Doc
	for i := range families.MaxBucket + 1 {
		docs = append(docs, topicDoc(fmt.Sprintf("d%03d.md", i), "plan", []string{"file:README.md"}, []string{"alpha beta"}))
	}
	pairs, st := families.SameTopic(docs, nil)
	if len(pairs) != 0 || st.SkippedBuckets != 1 || st.Candidates != 0 {
		t.Errorf("pairs = %d, stats = %+v", len(pairs), st)
	}
}

func TestHeadingTermsAndCosine(t *testing.T) {
	tf := families.HeadingTerms([]string{"The Sensor, and the SENSOR!", "ab Gains-2"})
	if tf["sensor"] != 2 || tf["gains"] != 1 || tf["the"] != 0 || tf["ab"] != 0 {
		t.Errorf("terms = %v", tf)
	}
	if c := families.Cosine(tf, tf); c < 0.999 || c > 1.001 {
		t.Errorf("self cosine = %v", c)
	}
	if families.Cosine(tf, nil) != 0 {
		t.Error("empty cosine must be 0")
	}
}

func TestIntentFamily(t *testing.T) {
	if families.IntentFamily("architecture") != families.IntentFamily("specification") || families.IntentFamily("plan") == families.IntentFamily("architecture") {
		t.Error("families")
	}
	for _, i := range []string{"generated_reference", "lfs_pointer", "nonsense"} {
		if families.IntentFamily(i) != "" {
			t.Errorf("%s has a family", i)
		}
	}
}

func TestRulesAreEdgeOnly(t *testing.T) {
	if len(families.Rules()) != 0 {
		t.Error("edge-only rules have no catalogue entry")
	}
	if families.RuleVersion.String() != "families.version@1" || families.RuleSameTopic.String() != "families.same_topic@1" {
		t.Error("rule ids")
	}
}
