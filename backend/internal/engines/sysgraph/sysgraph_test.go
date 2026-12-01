package sysgraph

import (
	"fmt"
	"reflect"
	"testing"
)

func systems() []System {
	return []System{
		{Key: "auth", Title: "Sign-in", Roots: []string{"services/auth"}},
		{Key: "billing", Title: "Billing", Roots: []string{"services/billing/"}},
		{Key: "billing.invoices", Title: "Invoices", Parent: "billing", Roots: []string{"services/billing/invoices"}},
		{Key: "web", Title: "Website", Roots: []string{"web"}},
	}
}

func docs(paths ...string) []Doc {
	var out []Doc
	for _, p := range paths {
		out = append(out, Doc{ID: "uid:" + p, Path: p})
	}
	return out
}

func edgeKeys(g Graph) []string {
	var out []string
	for _, e := range g.Edges {
		out = append(out, fmt.Sprintf("%s>%s:%d", e.From, e.To, e.Count))
	}
	return out
}

func TestDeriveConnectsSystemsByDocumentLinks(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs:    docs("services/auth/README.md", "services/billing/README.md", "web/index.md"),
		Refs: []Ref{
			{Doc: "uid:services/auth/README.md", DstDoc: "uid:services/billing/README.md", Line: 7},
			{Doc: "uid:web/index.md", DstPath: "services/auth/login.go", Line: 3}, // a file inside a root
			{Doc: "uid:web/index.md", DstDoc: "uid:services/billing/README.md"},
		},
	}
	g := Derive(in)
	got := edgeKeys(g)
	// Equal counts sort by from, then to.
	want := []string{"auth>billing:1", "web>auth:1", "web>billing:1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("edges %v, want %v", got, want)
	}
	e := g.Edges[0]
	if e.Basis != BasisDocLinks || e.Strength != 1 || e.Label != "Sign-in's documents refer to Billing" {
		t.Errorf("edge %+v", e)
	}
	if len(e.Evidence) != 1 || e.Evidence[0].Text != "services/auth/README.md (line 7) points to services/billing/README.md" ||
		e.Evidence[0].Kind != KindDocLink || e.Evidence[0].TargetDocUID != "uid:services/billing/README.md" {
		t.Errorf("evidence %+v", e.Evidence)
	}
	if g.More != 0 {
		t.Errorf("More = %d", g.More)
	}
}

func TestDeriveSkipRules(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs: docs("services/billing/README.md", "services/billing/invoices/README.md", "services/auth/a.md",
			"misc/loose.md", "services/billing/other.md"),
		Members: []Member{
			// a.md belongs to both auth and web, so a link to web is not a connection from auth to web
			{System: "auth", Doc: "uid:services/auth/a.md", Weight: 1},
			{System: "web", Doc: "uid:services/auth/a.md", Weight: 0.5},
		},
		Refs: []Ref{
			// parent <-> child: not a connection between two systems, in either direction
			{Doc: "uid:services/billing/README.md", DstDoc: "uid:services/billing/invoices/README.md"},
			{Doc: "uid:services/billing/invoices/README.md", DstPath: "services/billing/other.md"},
			// inside the same system
			{Doc: "uid:services/billing/README.md", DstDoc: "uid:services/billing/other.md"},
			// member of both
			{Doc: "uid:services/auth/a.md", DstPath: "web/page.md"},
			// the source is in no system
			{Doc: "uid:misc/loose.md", DstPath: "web/page.md"},
			// the target is in no system
			{Doc: "uid:services/auth/a.md", DstPath: "elsewhere/x.md"},
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:misc/loose.md"},
			// an unknown document
			{Doc: "uid:ghost", DstPath: "web/page.md"},
		},
	}
	if g := Derive(in); len(g.Edges) != 0 || g.More != 0 {
		t.Errorf("edges = %v", edgeKeys(g))
	} else if g.Edges == nil {
		t.Error("Edges must be an empty list, not nil (it is serialised)")
	}
}

func TestDeriveCountsDistinctReferencesAndKeepsEarliestLine(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs:    docs("services/auth/a.md", "services/auth/b.md", "web/x.md"),
		Refs: []Ref{
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:web/x.md", Line: 30},
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:web/x.md", Line: 4}, // same pair of documents: one reference
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:web/x.md"},          // no line never beats a line
			{Doc: "uid:services/auth/b.md", DstDoc: "uid:web/x.md", Line: 9},
		},
	}
	g := Derive(in)
	if len(g.Edges) != 1 || g.Edges[0].Count != 2 {
		t.Fatalf("edges %+v", g.Edges)
	}
	if ev := g.Edges[0].Evidence; len(ev) != 2 || ev[0].Line != 4 || ev[1].Line != 9 {
		t.Errorf("evidence %+v", ev)
	}
}

func TestDeriveMemberPlacementBeatsPathAndStrongestWins(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs:    docs("docs/guide.md", "docs/target.md"),
		Members: []Member{
			{System: "web", Doc: "uid:docs/guide.md", Weight: 0.2},
			{System: "auth", Doc: "uid:docs/guide.md", Weight: 0.9},
			{System: "billing", Doc: "uid:docs/target.md", Weight: 0.4},
			{System: "web", Doc: "uid:docs/target.md", Weight: 0.7}, // strongest: the target's system
		},
		Refs: []Ref{{Doc: "uid:docs/guide.md", DstDoc: "uid:docs/target.md", Line: 1}},
	}
	// guide is in auth and web; the target's strongest system is web, which the guide also belongs to: skipped.
	if g := Derive(in); len(g.Edges) != 0 {
		t.Errorf("edges %v", edgeKeys(g))
	}
	in.Members[3].Weight = 0.3 // now the target's strongest is billing
	g := Derive(in)
	if got, want := edgeKeys(g), []string{"auth>billing:1", "web>billing:1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("edges %v, want %v", got, want)
	}
}

func TestEvidenceCapOneDocumentFirst(t *testing.T) {
	in := &Input{Systems: systems()}
	for i := range 4 { // doc a0 has 4 targets, then 5 more documents with one each
		in.Docs = append(in.Docs, Doc{ID: fmt.Sprintf("t%d", i), Path: fmt.Sprintf("web/t%d.md", i)})
		in.Refs = append(in.Refs, Ref{Doc: "a0", DstDoc: fmt.Sprintf("t%d", i), Line: i + 1})
	}
	in.Docs = append(in.Docs, Doc{ID: "a0", Path: "services/auth/a0.md"})
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("a%d", i)
		in.Docs = append(in.Docs, Doc{ID: id, Path: fmt.Sprintf("services/auth/%s.md", id)})
		in.Refs = append(in.Refs, Ref{Doc: id, DstDoc: "t0", Line: 1})
	}
	g := Derive(in)
	if len(g.Edges) != 1 || g.Edges[0].Count != 9 {
		t.Fatalf("edges %+v", edgeKeys(g))
	}
	ev := g.Edges[0].Evidence
	if len(ev) != MaxEvidence {
		t.Fatalf("evidence %d, want %d", len(ev), MaxEvidence)
	}
	seen := map[string]bool{}
	for _, e := range ev {
		seen[e.DocUID] = true
	}
	if len(seen) != MaxEvidence {
		t.Errorf("evidence comes from %d documents, want %d (one per document before repeats): %v", len(seen), MaxEvidence, seen)
	}
}

func TestStrengthIsRelativeToStrongest(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs:    docs("services/auth/a.md", "services/auth/b.md", "web/x.md", "web/y.md", "services/billing/z.md"),
		Refs: []Ref{
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:web/x.md"},
			{Doc: "uid:services/auth/b.md", DstDoc: "uid:web/x.md"},
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:web/y.md"},
			{Doc: "uid:services/auth/a.md", DstDoc: "uid:services/billing/z.md"},
		},
	}
	g := Derive(in)
	if len(g.Edges) != 2 || g.Edges[0].Count != 3 || g.Edges[0].Strength != 1 || g.Edges[1].Strength != 1.0/3 {
		t.Errorf("edges %+v", g.Edges)
	}
}

func TestMaxEdgesLeavesWeakerOnesInMore(t *testing.T) {
	in := &Input{}
	n := MaxEdges + 5
	for i := range n {
		key := fmt.Sprintf("s%04d", i)
		in.Systems = append(in.Systems, System{Key: key, Title: key, Roots: []string{"r/" + key}})
		in.Docs = append(in.Docs, Doc{ID: key, Path: "r/" + key + "/a.md"})
	}
	for i := 1; i < n; i++ {
		in.Refs = append(in.Refs, Ref{Doc: "s0000", DstDoc: fmt.Sprintf("s%04d", i)})
	}
	g := Derive(in)
	if len(g.Edges) != MaxEdges || g.More != n-1-MaxEdges {
		t.Errorf("edges %d more %d, want %d and %d", len(g.Edges), g.More, MaxEdges, n-1-MaxEdges)
	}
}

func TestDecisionCounts(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs:    docs("adr/1.md", "adr/2.md"),
		Members: []Member{{System: "web", Doc: "uid:adr/2.md", Weight: 1}},
		Decisions: []Decision{
			{Key: "d1", System: "auth"},                              // the store's own answer wins
			{Key: "d1", System: "auth"},                              // a repeated key counts once
			{Key: "d2", DocID: "uid:adr/2.md"},                       // a member of web
			{Key: "d3", Path: "services/billing/invoices/design.md"}, // a path inside the deepest root
			{Key: "d4", System: "nope", DocID: "uid:adr/2.md"},       // unknown stored system falls back to the document
			{Key: "d5", Path: "somewhere/else.md"},                   // in no system: not counted
		},
	}
	got := Derive(in).DecisionCounts
	want := map[string]int{"auth": 1, "web": 2, "billing.invoices": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counts %v, want %v", got, want)
	}
	if c := Derive(&Input{Systems: systems(), Decisions: []Decision{{Key: "x", Path: "nowhere"}}}).DecisionCounts; c != nil {
		t.Errorf("no counts should be nil, got %v", c)
	}
}

// Attribute writes decisions.subsystem_key (pp-05): the strongest member system of the source document, else the
// system whose root holds the path; the stored value is not an input.
func TestAttribute(t *testing.T) {
	in := &Input{
		Systems: systems(),
		Docs:    docs("adr/1.md", "adr/2.md", "services/auth/doc.md"),
		Members: []Member{
			{System: "web", Doc: "uid:adr/1.md", Weight: 0.3},
			{System: "billing", Doc: "uid:adr/1.md", Weight: 0.8},
			{System: "web", Doc: "uid:adr/2.md", Weight: 0.5},
			{System: "auth", Doc: "uid:adr/2.md", Weight: 0.5}, // a tie goes to the smaller key
		},
		Decisions: []Decision{
			{Key: "member-beats-path", DocID: "uid:adr/1.md", Path: "web/x.md"},
			{Key: "tie", DocID: "uid:adr/2.md"},
			{Key: "by-doc-path", DocID: "uid:services/auth/doc.md"},
			{Key: "by-path", Path: "services/billing/invoices/x.md"},
			{Key: "stored-ignored", System: "web", Path: "services/auth/y.md"},
			{Key: "none", Path: "outside/z.md"},
			{Key: "no-doc-no-path"},
			{Key: "member-beats-path", DocID: "uid:adr/2.md"}, // a repeated key keeps the first
			{Key: "", Path: "web/x.md"},
		},
	}
	want := map[string]string{
		"member-beats-path": "billing", "tie": "auth", "by-doc-path": "auth", "by-path": "billing.invoices",
		"stored-ignored": "auth",
	}
	if got := Attribute(in); !reflect.DeepEqual(got, want) {
		t.Errorf("Attribute = %v, want %v", got, want)
	}
}

func TestSharedRootGoesToSmallerKeyAndDeepestRootWins(t *testing.T) {
	in := &Input{
		Systems: []System{
			{Key: "b", Title: "B", Roots: []string{"shared"}},
			{Key: "a", Title: "A", Roots: []string{"shared", "/a-only/"}},
			{Key: "deep", Title: "Deep", Roots: []string{"shared/inner"}},
		},
		Decisions: []Decision{{Key: "1", Path: "shared/x.md"}, {Key: "2", Path: "shared/inner/y.md"}, {Key: "3", Path: "a-only/z.md"}, {Key: "4", Path: "."}},
	}
	want := map[string]string{"1": "a", "2": "deep", "3": "a"}
	if got := Attribute(in); !reflect.DeepEqual(got, want) {
		t.Errorf("Attribute = %v, want %v", got, want)
	}
}
