package decay

import (
	"math"
	"testing"
)

// history: 12 commits, one per day-ish (10 days apart so only the commit window applies). src changes at 0..9
// of "src/a.go"; doc changes follow the first 8 within the window.
func build(t *testing.T) (*History, map[string]bool) {
	t.Helper()
	docs := map[string]bool{"TRIM.md": true}
	var cs []Commit
	day := int64(24 * 3600)
	for i := 0; i < 10; i++ {
		p := []string{"src/a.go"}
		if i < 8 {
			p = append(p, "TRIM.md") // same commit
		}
		cs = append(cs, Commit{Time: int64(i) * 20 * day, Paths: p})
	}
	// the last two source changes (index 8, 9) are not followed; add 1 more not following
	return NewHistory(cs, docs), docs
}

func TestStatsAndSentence(t *testing.T) {
	h, docs := build(t)
	// two more source changes after the last doc change give m = 2 (indexes 8 and 9 are already after 7).
	st := h.Stats("TRIM.md", "architecture", []Scope{{Kind: ScopeSubsystem, ID: "trim", Prefixes: []string{"src"}}}, docs)[0]
	if st.N != 10 || st.K != 8 || st.M != 2 {
		t.Fatalf("n,k,m = %d,%d,%d", st.N, st.K, st.M)
	}
	if want := 9.0 / 14.0; math.Abs(st.P-want) > 1e-9 {
		t.Fatalf("p = %v", st.P)
	}
	if st.Lift < MinLift {
		// doc base rate equals p here (same source commits), so lift is 1: not reported.
		if got := Sentence(st, "Engine Trim"); got != "" {
			t.Fatalf("sentence %q", got)
		}
	}
	rep := Stat{N: 13, K: 8, M: 3, P: 0.7, Lift: 2}
	if got, want := Sentence(rep, "Engine Trim"), "Updated after 8 of 10 past changes to Engine Trim; 3 changes since."; got != want {
		t.Fatalf("sentence %q", got)
	}
	r, ok := rep.Risk()
	if !ok || math.Abs(r-(1-math.Pow(0.3, 3))) > 1e-9 {
		t.Fatalf("risk %v %v", r, ok)
	}
}

func TestPriorsAndThresholds(t *testing.T) {
	h := NewHistory([]Commit{{Time: 0, Paths: []string{"a.go"}}, {Time: 100 * 86400, Paths: []string{"a.go"}}}, nil)
	st := h.Stats("PLAN.md", "plan", []Scope{{Kind: ScopeFile, ID: "a.go", Paths: []string{"a.go"}}}, nil)[0]
	if !st.Prior || st.P != 0.8 || st.N != 2 {
		t.Fatalf("%+v", st)
	}
	if _, ok := st.Risk(); ok {
		t.Fatal("risk reported below n=5")
	}
}

func TestWindowAndDocOnly(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	day := int64(86400)
	cs := []Commit{
		{Time: 0, Paths: []string{"D.md"}},
		{Time: day, Paths: []string{"s.go"}},      // doc follows within 7 days
		{Time: 2 * day, Paths: []string{"D.md"}},  // doc-only commit
		{Time: 60 * day, Paths: []string{"s.go"}}, // never followed
	}
	h := NewHistory(cs, docs)
	st := h.Stats("D.md", "guide", []Scope{{Kind: ScopeFile, ID: "s.go", Paths: []string{"s.go"}}}, docs)[0]
	if st.N != 2 || st.K != 1 || st.M != 1 {
		t.Fatalf("%+v", st)
	}
}
