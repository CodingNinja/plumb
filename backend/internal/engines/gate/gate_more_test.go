package gate

import (
	"reflect"
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func doc(path, intent string) ImpactedDoc {
	return ImpactedDoc{ID: "id:" + path, Path: path, Intent: intent, Lifecycle: "active", Tier: engine.Direct, Sources: []string{"src/f00.go"}}
}

func TestThresholdBoundaries(t *testing.T) {
	for _, tc := range []struct {
		n    int
		want Outcome
	}{{4, Pass}, {5, Warn}, {6, Warn}} {
		r := Evaluate(&Input{Source: files(tc.n), Impacted: []ImpactedDoc{spec()}})
		if r.Outcome != tc.want {
			t.Errorf("n=%d: %s want %s", tc.n, r.Outcome, tc.want)
		}
	}
	for _, tc := range []struct {
		n    int
		docs []string
		want Outcome
	}{{14, nil, Pass}, {15, nil, Info}, {16, nil, Info}, {15, []string{"notes.md"}, Pass}} {
		r := Evaluate(&Input{Source: files(tc.n), Docs: tc.docs})
		if r.Outcome != tc.want {
			t.Errorf("n=%d docs=%v: %s want %s", tc.n, tc.docs, r.Outcome, tc.want)
		}
	}
}

func TestWarnBeatsInfo(t *testing.T) {
	r := Evaluate(&Input{Source: files(20), Impacted: []ImpactedDoc{spec()}})
	if r.Outcome != Warn {
		t.Fatal(r.Outcome)
	}
}

func TestAcknowledgedKeepsInfoAndReason(t *testing.T) {
	r := Evaluate(&Input{Source: files(15), Acknowledged: true, Reason: "mechanical"})
	if r.Outcome != Info || !r.Acknowledged || r.Reason != "mechanical" {
		t.Fatalf("%+v", r)
	}
}

func TestPartialDocChangeStillPasses(t *testing.T) {
	// "I and D disjoint": touching any impacted doc satisfies the gate.
	a, b := doc("docs/A.md", "architecture"), doc("docs/B.md", "readme")
	r := Evaluate(&Input{Source: files(8), Docs: []string{"docs/B.md"}, Impacted: []ImpactedDoc{a, b}})
	if r.Outcome != Pass || len(r.Impacted) != 2 || len(r.Missing) != 1 || r.Missing[0].Path != "docs/A.md" {
		t.Fatalf("%+v", r)
	}
}

func TestUnrelatedDocChangeStillWarns(t *testing.T) {
	r := Evaluate(&Input{Source: files(8), Docs: []string{"docs/other.md"}, Impacted: []ImpactedDoc{spec()}})
	if r.Outcome != Warn || r.DocCount != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestIntentsLifecyclesTiers(t *testing.T) {
	for in := range GatingIntents {
		if r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{doc("d/"+in+".md", in)}}); r.Outcome != Warn {
			t.Errorf("intent %s: %s", in, r.Outcome)
		}
	}
	for _, in := range []string{"plan", "decision", "investigation", "note", ""} {
		if r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{doc("d/x.md", in)}}); r.Outcome != Pass {
			t.Errorf("intent %q should not gate: %s", in, r.Outcome)
		}
	}
	for lc, want := range map[string]Outcome{"active": Warn, "needs_review": Warn, "": Warn, "archived": Pass, "superseded": Pass, "draft": Pass} {
		d := spec()
		d.Lifecycle = lc
		if r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{d}}); r.Outcome != want {
			t.Errorf("lifecycle %q: %s want %s", lc, r.Outcome, want)
		}
	}
	for tier, want := range map[engine.Tier]Outcome{engine.Direct: Warn, engine.Structural: Warn, engine.Semantic: Pass} {
		d := spec()
		d.Tier = tier
		if r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{d}}); r.Outcome != want {
			t.Errorf("tier %v: %s want %s", tier, r.Outcome, want)
		}
	}
}

func TestSameDocMergesSourcesAndSorts(t *testing.T) {
	a := doc("docs/Z.md", "specification")
	a.Sources = []string{"src/b.go", "src/a.go"}
	b := doc("docs/Z.md", "specification")
	b.Sources = []string{"src/c.go", "src/a.go"}
	c := doc("docs/A.md", "readme")
	r := Evaluate(&Input{Source: files(5), Impacted: []ImpactedDoc{a, c, b}})
	if len(r.Impacted) != 2 || r.Impacted[0].Path != "docs/A.md" || r.Impacted[1].Path != "docs/Z.md" {
		t.Fatalf("%+v", r.Impacted)
	}
	if got := r.Impacted[1].Sources; !reflect.DeepEqual(got, []string{"src/a.go", "src/b.go", "src/c.go"}) {
		t.Fatalf("%v", got)
	}
}

func TestDeterministicAndDedupes(t *testing.T) {
	src := append(files(5), files(5)...)
	in := Input{Source: src, Docs: []string{"b.md", "a.md", "a.md"}, Impacted: []ImpactedDoc{doc("docs/B.md", "readme"), doc("docs/A.md", "readme")}}
	first := Evaluate(&in)
	if first.SourceCount != 5 || first.DocCount != 2 {
		t.Fatalf("%+v", first)
	}
	for i := 0; i < 20; i++ {
		if got := Evaluate(&in); !reflect.DeepEqual(got, first) {
			t.Fatal("not deterministic")
		}
	}
	// the input is not mutated
	if len(in.Source) != 10 || in.Docs[0] != "b.md" {
		t.Fatal("input mutated")
	}
}

func TestLockfiles(t *testing.T) {
	for _, p := range []string{"go.sum", "a/b/package-lock.json", "Cargo.lock", "yarn.lock", "x/Gemfile.lock", "Package.resolved", "pnpm-lock.yaml", "foo.lock"} {
		if !IsLockfile(p) {
			t.Errorf("%s should be a lockfile", p)
		}
	}
	for _, p := range []string{"main.go", "lockfile.go", "src/lock.go", "docs/locks.md"} {
		if IsLockfile(p) {
			t.Errorf("%s is not a lockfile", p)
		}
	}
}

func TestEmptyInputPasses(t *testing.T) {
	r := Evaluate(&Input{})
	if r.Outcome != Pass || r.SourceCount != 0 || len(r.Impacted) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestRules(t *testing.T) {
	if got := Rules(); len(got) != 1 || got[0] != RuleID || RuleID != "agent.source_without_docs@1" {
		t.Fatal(got)
	}
	if _, err := engine.ParseRuleID(RuleID); err != nil {
		t.Fatal(err)
	}
}
