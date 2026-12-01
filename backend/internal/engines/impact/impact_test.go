package impact

import (
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/markdown/doc"
)

func d(id string) engine.Node { return engine.Node{Kind: engine.NodeDoc, ID: id} }
func f(id string) engine.Node { return engine.Node{Kind: engine.NodeFile, ID: id} }

func e(src, dst engine.Node, t engine.EdgeType, tier engine.Tier, conf float64) engine.Edge {
	return engine.Edge{Src: src, Type: t, Dst: dst, Tier: tier, Confidence: conf}
}

func input(edges []engine.Edge, seeds ...engine.Node) *Input {
	return &Input{
		Seeds: seeds,
		Reverse: func(n engine.Node) []engine.Edge {
			var out []engine.Edge
			for _, x := range edges {
				if x.Dst == n {
					out = append(out, x)
				}
			}
			return out
		},
		Docs: func(id string) (DocInfo, bool) {
			return DocInfo{Path: id + ".md", Intent: "guide", Authority: 50}, true
		},
	}
}

func ids(items []Item) []string {
	var s []string
	for _, i := range items {
		s = append(s, i.Node.ID)
	}
	return s
}

func TestFloorAndHopDecay(t *testing.T) {
	edges := []engine.Edge{
		e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), d("a"), engine.EdgeReferences, engine.Direct, 1),   // 0.6
		e(d("c"), d("b"), engine.EdgeReferences, engine.Direct, 1),   // 0.36
		e(d("dd"), d("c"), engine.EdgeReferences, engine.Direct, 1),  // third doc hop: stopped by maxDocHops
		e(d("low"), f("x"), engine.EdgeMentions, engine.Direct, 0.1), // below floor
		e(d("cl"), f("x"), engine.EdgeCoChanges, engine.Direct, 1),   // not a followed type
	}
	r := Impact(input(edges, f("x")))
	got := ids(r.All())
	want := map[string]bool{"a": true, "b": true, "c": true}
	if len(got) != 3 {
		t.Fatalf("got %v", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Fatalf("unexpected %s in %v", g, got)
		}
	}
	for _, it := range r.All() {
		if it.Node.ID == "b" && (it.Score < 0.599 || it.Score > 0.601) {
			t.Fatalf("b score %v", it.Score)
		}
	}
}

func TestFloorKeepsExactBoundary(t *testing.T) {
	edges := []engine.Edge{
		e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 0.25),
		e(d("b"), d("a"), engine.EdgeReferences, engine.Direct, 1), // 0.25*0.6 = 0.15
	}
	if got := ids(Impact(input(edges, f("x"))).All()); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestTierWeakensAlongPath(t *testing.T) {
	edges := []engine.Edge{
		e(d("a"), f("x"), engine.EdgeReferences, engine.Structural, 1),
		e(d("b"), d("a"), engine.EdgeReferences, engine.Direct, 1),
	}
	r := Impact(input(edges, f("x")))
	if len(r.Direct) != 0 || len(r.Structural) != 2 {
		t.Fatalf("direct=%v structural=%v", ids(r.Direct), ids(r.Structural))
	}
}

func TestRankingAndEvidenceLine(t *testing.T) {
	ev := &engine.Evidence{Kind: engine.EvidenceLink, StartLine: 7, Excerpt: "see x"}
	ea := e(d("spec"), f("x"), engine.EdgeReferences, engine.Direct, 1)
	ea.Evidence = ev
	edges := []engine.Edge{ea, e(d("plan"), f("x"), engine.EdgeReferences, engine.Direct, 1)}
	in := input(edges, f("x"))
	in.Docs = func(id string) (DocInfo, bool) {
		if id == "spec" {
			return DocInfo{Path: "spec.md", Intent: "specification", Authority: 80}, true
		}
		return DocInfo{Path: "plan.md", Intent: "plan", Authority: 80}, true
	}
	r := Impact(in)
	got := r.Direct
	if len(got) != 2 || got[0].Node.ID != "spec" || got[0].Line != 7 || got[0].Excerpt != "see x" {
		t.Fatalf("got %+v", got)
	}
	if got[0].Rank <= got[1].Rank {
		t.Fatal("rank order")
	}
	if len(got[0].Path) != 1 || got[0].Path[0].Src.ID != "spec" {
		t.Fatalf("path %+v", got[0].Path)
	}
}

func TestDeterministicWithCyclesAndTies(t *testing.T) {
	edges := []engine.Edge{
		e(d("a"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), f("x"), engine.EdgeReferences, engine.Direct, 1),
		e(d("a"), d("b"), engine.EdgeReferences, engine.Direct, 1),
		e(d("b"), d("a"), engine.EdgeReferences, engine.Direct, 1),
	}
	first := ids(Impact(input(edges, f("x"))).All())
	for range 20 {
		again := ids(Impact(input(edges, f("x"))).All())
		if len(again) != 2 || again[0] != first[0] || again[1] != first[1] {
			t.Fatalf("%v vs %v", first, again)
		}
	}
}

type fakeOracle struct{ files map[string]bool }

func (o fakeOracle) InTree(p string) (linkres.Availability, bool) { return linkres.OnDisk, o.files[p] }
func (o fakeOracle) IsDir(string) bool                            { return false }
func (o fakeOracle) CaseFold(string) []string                     { return nil }
func (o fakeOracle) DefaultTreeHasExact(p string) bool            { return o.files[p] }
func (o fakeOracle) IgnoredOnDisk(string) bool                    { return false }
func (o fakeOracle) Anchors(string) (map[string]struct{}, bool)   { return nil, false }
func (o fakeOracle) DocAt(string) string                          { return "" }
func (o fakeOracle) Stems(string) []string                        { return nil }
func (o fakeOracle) RenameSuccessor(string) (string, bool)        { return "", false }
func (o fakeOracle) SymbolsNamed(string) []string                 { return nil }
func (o fakeOracle) Commands() linkres.Commands                   { return linkres.Commands{} }
func (o fakeOracle) PathsEndingWith(string) []string              { return nil }

func TestSimulateRemoveAndRename(t *testing.T) {
	base := fakeOracle{files: map[string]bool{"src/x.go": true, "docs/a.md": true, "docs/b.md": true}}
	link := func(from string) Ref {
		return Ref{Line: 3, Link: linkres.Link{Kind: doc.LinkInline, Raw: "[x](../src/x.go)", TargetPath: "../src/x.go", FromDocPath: from}}
	}
	other := Ref{Line: 9, Link: linkres.Link{Kind: doc.LinkInline, Raw: "[b](b.md)", TargetPath: "b.md", FromDocPath: "docs/a.md"}}
	edges := []engine.Edge{e(d("a"), f("src/x.go"), engine.EdgeReferences, engine.Direct, 1)}
	mk := func(to string) *SimInput {
		return &SimInput{
			Seeds: []engine.Node{f("src/x.go")}, Path: "src/x.go", RenameTo: to, Base: base,
			Referrers: []Referrer{{Doc: d("a"), Path: "docs/a.md", Links: []Ref{link("docs/a.md"), other}}},
			Impact:    *input(edges),
		}
	}
	r := Simulate(mk(""))
	if len(r.Broken) != 1 || r.Broken[0].Line != 3 || r.Broken[0].After != linkres.MissingFile || r.Rule != RuleID {
		t.Fatalf("remove: %+v", r.Broken)
	}
	if len(r.Impact.Direct) != 1 || r.FixPrompt == "" {
		t.Fatalf("impact %+v prompt %q", r.Impact, r.FixPrompt)
	}
	// A rename breaks the old reference too, but a link already using the new path does not.
	rn := mk("src/y.go")
	rn.Referrers[0].Links = append(rn.Referrers[0].Links, Ref{Line: 5, Link: linkres.Link{Kind: doc.LinkInline, Raw: "[y](../src/y.go)", TargetPath: "../src/y.go", FromDocPath: "docs/a.md"}})
	if got := Simulate(rn).Broken; len(got) != 1 {
		t.Fatalf("rename: %+v", got)
	}
	// Determinism: the base oracle is untouched.
	if !base.files["src/x.go"] {
		t.Fatal("base mutated")
	}
}
