package impact

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/markdown/doc"
)

func TestDiamondKeepsBestPath(t *testing.T) {
	edges := []engine.Edge{
		e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 0.5),
		e(d("t"), d("a"), engine.EdgeReferences, engine.Direct, 1), // 0.5*0.6 = 0.3
		e(d("t"), f("x"), engine.EdgeMentions, engine.Direct, 0.9), // 0.9 direct
	}
	r := Impact(input(edges, f("x")))
	for _, it := range r.All() {
		if it.Node.ID == "t" {
			if it.Score < 0.899 || it.Score > 0.901 || len(it.Path) != 1 {
				t.Fatalf("t kept a worse path: %+v", it)
			}
			return
		}
	}
	t.Fatal("t missing")
}

func TestMaxDocHopsSettings(t *testing.T) {
	edges := []engine.Edge{
		e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), d("a"), engine.EdgeReferences, engine.Direct, 1),
		e(d("c"), d("b"), engine.EdgeReferences, engine.Direct, 1),
	}
	cases := []struct {
		hops int
		want []string
	}{{0, []string{"a", "b", "c"}}, {1, []string{"a", "b"}}, {-1, []string{"a"}}, {5, []string{"a", "b", "c"}}}
	for _, c := range cases {
		in := input(edges, f("x"))
		in.MaxDocHops = c.hops
		got := ids(Impact(in).All())
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Fatalf("hops %d: got %v want %v", c.hops, got, c.want)
		}
	}
}

func TestLimitAppliedAfterRanking(t *testing.T) {
	var edges []engine.Edge
	for _, id := range []string{"a", "b", "c", "d1"} {
		edges = append(edges, e(d(id), f("x"), engine.EdgeReferences, engine.Direct, 1))
	}
	in := input(edges, f("x"))
	in.Docs = func(id string) (DocInfo, bool) {
		auth := map[string]int{"a": 10, "b": 90, "c": 50, "d1": 70}[id]
		return DocInfo{Path: id + ".md", Intent: "guide", Authority: auth}, true
	}
	in.Limit = 2
	got := ids(Impact(in).All())
	if !slices.Equal(got, []string{"b", "d1"}) {
		t.Fatalf("got %v", got)
	}
}

func TestUnknownDocsDroppedButTraversed(t *testing.T) {
	edges := []engine.Edge{
		e(d("ghost"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), d("ghost"), engine.EdgeReferences, engine.Direct, 1),
	}
	in := input(edges, f("x"))
	base := in.Docs
	in.Docs = func(id string) (DocInfo, bool) {
		if id == "ghost" {
			return DocInfo{}, false
		}
		return base(id)
	}
	if got := ids(Impact(in).All()); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("got %v", got)
	}
}

func TestSeedsDuplicatesAndKinds(t *testing.T) {
	edges := []engine.Edge{e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 1)}
	r := Impact(input(edges, f("x"), f("x"), f("x")))
	if got := ids(r.All()); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("file seed must not be reported: %v", got)
	}
	// A document seed is itself reported with score 1 and no path.
	r = Impact(input(edges, d("a")))
	all := r.All()
	if len(all) != 1 || all[0].Score != 1 || len(all[0].Path) != 0 || all[0].Line != 0 {
		t.Fatalf("doc seed: %+v", all)
	}
	if got := Impact(input(edges)).All(); len(got) != 0 {
		t.Fatalf("no seeds: %v", got)
	}
}

func TestFollowedEdgeTypes(t *testing.T) {
	for _, ty := range []engine.EdgeType{engine.EdgeReferences, engine.EdgeDocuments, engine.EdgeDescribes, engine.EdgeMentions,
		engine.EdgeInstructs, engine.EdgeMemberOf, engine.EdgeDependsOn} {
		edges := []engine.Edge{e(d("a"), f("x"), ty, engine.Direct, 1)}
		if got := ids(Impact(input(edges, f("x"))).All()); len(got) != 1 {
			t.Fatalf("%s not followed: %v", ty, got)
		}
	}
	edges := []engine.Edge{e(d("a"), f("x"), engine.EdgeCoChanges, engine.Direct, 1)}
	if got := Impact(input(edges, f("x"))).All(); len(got) != 0 {
		t.Fatalf("co_changes followed: %v", got)
	}
}

func TestNonDocIntermediateHasNoDecay(t *testing.T) {
	// file y is documented by a doc, y depends on x: no doc-hop decay and no doc-hop count.
	edges := []engine.Edge{
		e(f("y"), f("x"), engine.EdgeDependsOn, engine.Direct, 1),
		e(d("a"), f("y"), engine.EdgeReferences, engine.Direct, 1),
	}
	r := Impact(input(edges, f("x")))
	all := r.All()
	if len(all) != 1 || all[0].Score != 1 || len(all[0].Path) != 2 || all[0].Path[0].Src.ID != "a" || all[0].Path[1].Src.ID != "y" {
		t.Fatalf("got %+v", all)
	}
}

func TestSensitivityAndRankFormula(t *testing.T) {
	want := map[string]float64{"agent_instructions": 1.3, "api_reference": 1.2, "specification": 1.2, "architecture": 1.1,
		"guide": 1.0, "guide_setup": 1.0, "plan": 0.6, "changelog": 0.2, "session_notes": 0.2, "unlisted": 1.0, "": 1.0}
	for k, v := range want {
		if Sensitivity(k) != v {
			t.Fatalf("%q: %v", k, Sensitivity(k))
		}
	}
	edges := []engine.Edge{e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 0.5)}
	in := input(edges, f("x"))
	in.Docs = func(string) (DocInfo, bool) { return DocInfo{Path: "a.md", Intent: "plan", Authority: 100}, true }
	it := Impact(in).Direct[0]
	if got := 0.5 * 1.0 * 0.6; it.Rank < got-1e-9 || it.Rank > got+1e-9 {
		t.Fatalf("rank %v want %v", it.Rank, got)
	}
}

func TestEqualRankTieBreaksByPath(t *testing.T) {
	edges := []engine.Edge{
		e(d("1"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("2"), f("x"), engine.EdgeReferences, engine.Direct, 1),
	}
	in := input(edges, f("x"))
	in.Docs = func(id string) (DocInfo, bool) {
		return DocInfo{Path: map[string]string{"1": "z.md", "2": "a.md"}[id], Intent: "guide", Authority: 50}, true
	}
	if got := ids(Impact(in).All()); !slices.Equal(got, []string{"2", "1"}) {
		t.Fatalf("got %v", got)
	}
}

func TestSemanticTierGroup(t *testing.T) {
	edges := []engine.Edge{e(d("a"), f("x"), engine.EdgeReferences, engine.Semantic, 1)}
	r := Impact(input(edges, f("x")))
	if len(r.Semantic) != 1 || len(r.Direct)+len(r.Structural) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestReverseInputNotMutatedAndDeterministicOrder(t *testing.T) {
	edges := []engine.Edge{
		e(d("c"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), f("x"), engine.EdgeReferences, engine.Direct, 1),
	}
	orig := slices.Clone(edges)
	in := input(edges, f("x"))
	in.Reverse = func(n engine.Node) []engine.Edge { return edges } // returns the shared slice: engine must not sort it
	got := ids(Impact(in).All())
	if !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("got %v", got)
	}
	if !slices.Equal(edges, orig) {
		t.Fatal("engine mutated the caller's edge slice")
	}
}

func TestSimulateEdgeCases(t *testing.T) {
	base := fakeOracle{files: map[string]bool{"src/x.go": true, "docs/a.md": true, "docs/b.md": true}}
	lk := func(raw, target, from string) linkres.Link {
		return linkres.Link{Kind: doc.LinkInline, Raw: raw, TargetPath: target, FromDocPath: from}
	}
	ext := linkres.Link{Kind: doc.LinkInline, Raw: "[w](https://e.com/src/x.go)", TargetPath: "https://e.com/src/x.go", External: true, FromDocPath: "docs/a.md"}
	edges := []engine.Edge{
		e(d("a"), f("src/x.go"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), f("src/x.go"), engine.EdgeReferences, engine.Direct, 1),
	}
	in := &SimInput{
		Seeds: []engine.Node{f("src/x.go")}, Path: "src/x.go", Base: base, Impact: *input(edges),
		Referrers: []Referrer{
			{Doc: d("b"), Path: "docs/b.md", Links: []Ref{{Line: 2, Link: lk("[x](../src/x.go)", "../src/x.go", "docs/b.md")}}},
			{Doc: d("a"), Path: "docs/a.md", Links: []Ref{
				{Line: 8, Link: lk("[x](../src/x.go)", "../src/x.go", "docs/a.md")},
				{Line: 4, Link: lk("[x](../src/x.go)", "../src/x.go", "docs/a.md")},
				{Line: 6, Link: ext},
				{Line: 7, Link: lk("[gone](../src/gone.go)", "../src/gone.go", "docs/a.md")}, // already broken
			}},
		},
	}
	r := Simulate(in)
	if len(r.Broken) != 3 {
		t.Fatalf("broken %+v", r.Broken)
	}
	order := []struct {
		p string
		l int
	}{{"docs/a.md", 4}, {"docs/a.md", 8}, {"docs/b.md", 2}}
	for i, o := range order {
		if r.Broken[i].DocPath != o.p || r.Broken[i].Line != o.l {
			t.Fatalf("order %+v", r.Broken)
		}
		if !resolves(r.Broken[i].Before) || resolves(r.Broken[i].After) || r.Broken[i].Candidate != "" {
			t.Fatalf("statuses %+v", r.Broken[i])
		}
	}
	for _, s := range []string{"`src/x.go` is removed", "3 reference(s)", "docs/a.md:4", "docs/b.md:2", "Remove or repoint"} {
		if !strings.Contains(r.FixPrompt, s) {
			t.Fatalf("prompt missing %q: %s", s, r.FixPrompt)
		}
	}
	if len(r.Impact.Direct) != 2 {
		t.Fatalf("impact %+v", r.Impact)
	}
	again := Simulate(in)
	if again.FixPrompt != r.FixPrompt || len(again.Broken) != len(r.Broken) {
		t.Fatal("not deterministic")
	}
}

func TestSimulateRenameCandidateAndPrompt(t *testing.T) {
	base := fakeOracle{files: map[string]bool{"src/x.go": true, "docs/a.md": true}}
	l := linkres.Link{Kind: doc.LinkInline, Raw: "[x](../src/x.go)", TargetPath: "../src/x.go", FromDocPath: "docs/a.md"}
	in := &SimInput{
		Seeds: []engine.Node{f("src/x.go")}, Path: "src/x.go", RenameTo: "src/y.go", Base: base, Impact: *input(nil),
		Referrers: []Referrer{{Doc: d("a"), Path: "docs/a.md", Links: []Ref{{Line: 1, Link: l}}}},
	}
	r := Simulate(in)
	if len(r.Broken) != 1 || r.Broken[0].Candidate != "src/y.go" {
		t.Fatalf("%+v", r.Broken)
	}
	if !strings.Contains(r.FixPrompt, "renamed to `src/y.go`") || !strings.Contains(r.FixPrompt, "Update each reference") {
		t.Fatalf("prompt %q", r.FixPrompt)
	}
	// No broken links: the prompt has no instruction line.
	in.Referrers = nil
	if p := Simulate(in).FixPrompt; strings.Contains(p, "Update each") || !strings.Contains(p, "0 reference(s)") {
		t.Fatalf("prompt %q", p)
	}
}

func TestOverlayRenameAndRemove(t *testing.T) {
	base := fakeOracle{files: map[string]bool{"a.md": true}}
	rm := &overlay{base: base, old: "a.md"}
	if _, ok := rm.InTree("a.md"); ok || rm.DefaultTreeHasExact("a.md") {
		t.Fatal("removed path still present")
	}
	if _, ok := rm.RenameSuccessor("a.md"); ok {
		t.Fatal("successor of removed")
	}
	rn := &overlay{base: base, old: "a.md", to: "b.md"}
	if _, ok := rn.InTree("b.md"); !ok {
		t.Fatal("rename target missing")
	}
	if _, ok := rn.InTree("a.md"); ok {
		t.Fatal("rename source present")
	}
	if got := rn.PathsEndingWith("b.md"); !slices.Equal(got, []string{"b.md"}) {
		t.Fatalf("suffix %v", got)
	}
	if got := rn.Stems("b"); !slices.Equal(got, []string{"b.md"}) {
		t.Fatalf("stems %v", got)
	}
	if got := rn.CaseFold("B.md"); !slices.Equal(got, []string{"b.md"}) {
		t.Fatalf("casefold %v", got)
	}
	if !base.files["a.md"] || len(base.files) != 1 {
		t.Fatal("base mutated")
	}
}

func TestRulesCatalogue(t *testing.T) {
	if r := Rules(); len(r) != 1 || r[0] != "impact.simulate@1" {
		t.Fatalf("%v", r)
	}
}
