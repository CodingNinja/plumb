package query

import (
	"context"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/store"
)

func TestIsSourcePathCases(t *testing.T) {
	for p, want := range map[string]bool{
		"src/a.go": true, "web/app.ts": true, "lib/x.py": true,
		"src/a_test.go": false, "README.md": false, "docs/x.md": false, "go.sum": false,
		"package-lock.json": false, "Cargo.lock": false, "image.png": false, "": false,
	} {
		if got := isSourcePath(p); got != want {
			t.Errorf("isSourcePath(%q)=%v want %v", p, got, want)
		}
	}
}

func TestGeneratedFromAttributes(t *testing.T) {
	if generatedFromAttributes([]byte("*.go text\n# only comments\n")) != nil {
		t.Fatal("no generated rules must give nil")
	}
	g := generatedFromAttributes([]byte(strings.Join([]string{
		"# comment",
		"/api/gen.go linguist-generated",
		"*.pb.go linguist-generated=true",
		"vendor/** linguist-generated",
		"vendor/keep.go -linguist-generated",
		"docs/*.go linguist-generated=false",
		"single",
	}, "\n")))
	if g == nil {
		t.Fatal("nil matcher")
	}
	for p, want := range map[string]bool{
		"api/gen.go": true, "api/other.go": false, "x/y/z.pb.go": true, "vendor/a/b.go": true,
		"vendor/keep.go": false, "docs/a.go": false, "src/a.go": false, "vendorx/a.go": false,
	} {
		if got := g(p); got != want {
			t.Errorf("generated(%q)=%v want %v", p, got, want)
		}
	}
}

func TestGateCandidateShape(t *testing.T) {
	var missing []gate.ImpactedDoc
	for _, p := range []string{"docs/A.md", "docs/B.md"} {
		d := gate.ImpactedDoc{ID: "id:" + p, Path: p}
		for i := 0; i < 15; i++ {
			d.Sources = append(d.Sources, "src/"+p[5:6]+string(rune('a'+i))+".go")
		}
		missing = append(missing, d)
	}
	res := gate.Result{Outcome: gate.Warn, SourceCount: 7, Missing: missing, Impacted: missing}
	c, err := gateCandidate(&res, &GateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Rule.String() != gate.RuleID || c.Subject.Kind != engine.NodeDoc || c.Subject.Path != "docs/A.md" || c.SubjectKey != "id:docs/A.md" {
		t.Fatalf("%+v", c)
	}
	if len(c.Evidence) != 20 {
		t.Fatalf("evidence must be capped at 20, got %d", len(c.Evidence))
	}
	for _, e := range c.Evidence {
		if e.Kind != engine.EvidenceLocation || !strings.HasPrefix(e.Excerpt, "implicates docs/") {
			t.Fatalf("%+v", e)
		}
	}
	if c.EvidenceKey != "worktree" || c.Severity != engine.Medium || c.Basis != engine.Inferred {
		t.Fatalf("%+v", c)
	}
	if !strings.Contains(c.Explanation.Summary, "docs/A.md, docs/B.md") || !strings.Contains(c.Title, "7 source files") {
		t.Fatalf("%q %q", c.Title, c.Explanation.Summary)
	}
	again, _ := gateCandidate(&res, &GateRequest{})
	if again.Title != c.Title || len(again.Evidence) != len(c.Evidence) {
		t.Fatal("not deterministic")
	}
}

func TestGateCandidateRangeScope(t *testing.T) {
	tip, err := core.ParseObjectID("9e33706" + strings.Repeat("0", 33))
	if err != nil {
		t.Skip("object id parse: " + err.Error())
	}
	res := gate.Result{Outcome: gate.Warn, Missing: []gate.ImpactedDoc{{ID: "d", Path: "docs/A.md", Sources: []string{"a.go"}}}}
	c, err := gateCandidate(&res, &GateRequest{UseRange: true, RangeTip: tip})
	if err != nil || c.EvidenceKey != tip.String() {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestGateImpactedFiltersAndLifecycle(t *testing.T) {
	spec := mustDoc(t, "docs/spec.md", "specification")
	spec.LifecycleBase = "archived"
	file := engine.Node{Kind: engine.NodeFile, ID: "src/x.go"}
	v := &graphView{
		graph: fakeGraph{edges: []engine.Edge{{
			Src: engine.Node{Kind: engine.NodeDoc, ID: spec.Doc.String()}, Type: engine.EdgeReferences, Dst: file, Tier: engine.Direct, Confidence: 1,
		}}},
		docs:  fakeDocs{recs: []store.SnapshotDocumentRecord{spec}},
		score: fakeScores{},
	}
	got, err := v.gateImpacted(context.Background(), store.SnapshotKey{}, []string{"src/x.go"})
	if err != nil || len(got) != 1 || got[0].Lifecycle != "archived" {
		t.Fatalf("%+v %v", got, err)
	}
	// An archived doc does not gate: the verdict passes.
	res := gate.Evaluate(&gate.Input{Source: []string{"a.go", "b.go", "c.go", "d.go", "src/x.go"}, Impacted: got})
	if res.Outcome != gate.Pass {
		t.Fatalf("%+v", res)
	}
	// No seeds reached: no documents.
	none, err := v.gateImpacted(context.Background(), store.SnapshotKey{}, []string{"src/unrelated.go"})
	if err != nil || len(none) != 0 {
		t.Fatalf("%+v %v", none, err)
	}
}
