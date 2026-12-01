package gate

import (
	"fmt"
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func files(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("src/f%02d.go", i)
	}
	return out
}

func spec() ImpactedDoc {
	return ImpactedDoc{ID: "d1", Path: "docs/SPEC.md", Intent: "specification", Lifecycle: "active", Tier: engine.Direct, Sources: []string{"src/f00.go"}}
}

func TestWarn(t *testing.T) {
	r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{spec()}})
	if r.Outcome != Warn || len(r.Missing) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestAcknowledgedPasses(t *testing.T) {
	r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{spec()}, Acknowledged: true, Reason: "rename"})
	if r.Outcome != Pass {
		t.Fatalf("%+v", r)
	}
}

func TestDocChangedPasses(t *testing.T) {
	r := Evaluate(&Input{Source: files(6), Docs: []string{"docs/SPEC.md"}, Impacted: []ImpactedDoc{spec()}})
	if r.Outcome != Pass {
		t.Fatalf("%+v", r)
	}
}

func TestBelowThresholdAndFilters(t *testing.T) {
	if r := Evaluate(&Input{Source: files(4), Impacted: []ImpactedDoc{spec()}}); r.Outcome != Pass {
		t.Fatal(r.Outcome)
	}
	plan := spec()
	plan.Intent = "plan"
	old := spec()
	old.Path, old.Lifecycle = "docs/OLD.md", "archived"
	sem := spec()
	sem.Path, sem.Tier = "docs/SEM.md", engine.Semantic
	r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{plan, old, sem}})
	if r.Outcome != Pass || len(r.Impacted) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestInfoAndLockfiles(t *testing.T) {
	if r := Evaluate(&Input{Source: files(15)}); r.Outcome != Info {
		t.Fatal(r.Outcome)
	}
	src := append(files(14), "go.sum", "Cargo.lock")
	if r := Evaluate(&Input{Source: src}); r.Outcome != Pass || r.SourceCount != 14 {
		t.Fatalf("%+v", r)
	}
}
