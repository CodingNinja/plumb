package decay

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

const day = int64(86400)

func src(i int, t int64) Commit { return Commit{Time: t, Paths: []string{"s.go"}} }

// filler builds n unrelated commits spaced far apart, so only the commit window can apply.
func filler(n int, start int64) []Commit {
	out := make([]Commit, n)
	for i := range out {
		out[i] = Commit{Time: start + int64(i+1)*100*day, Paths: []string{"other.go"}}
	}
	return out
}

func fileScope() []Scope { return []Scope{{Kind: ScopeFile, ID: "s.go", Paths: []string{"s.go"}}} }

func TestFollowCommitWindowBoundary(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cases := []struct {
		between int
		wantK   int
	}{{0, 1}, {3, 1}, {4, 1}, {5, 0}, {6, 0}}
	for _, c := range cases {
		cs := []Commit{{Time: 0, Paths: []string{"D.md"}}, {Time: 1000 * day, Paths: []string{"s.go"}}}
		cs = append(cs, filler(c.between, 1000*day)...)
		cs = append(cs, Commit{Time: 1000*day + int64(c.between+2)*100*day, Paths: []string{"D.md"}})
		st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
		if st.N != 1 || st.K != c.wantK {
			t.Fatalf("between=%d: n=%d k=%d want k=%d", c.between, st.N, st.K, c.wantK)
		}
	}
}

func TestFollowTimeWindowBoundary(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	for _, c := range []struct {
		delta int64
		wantK int
	}{{WindowSeconds, 1}, {WindowSeconds + 1, 0}, {1, 1}} {
		cs := []Commit{{Time: 0, Paths: []string{"D.md"}}, {Time: 1000, Paths: []string{"s.go"}}}
		for i := 0; i < 7; i++ { // push the doc change beyond the commit window
			cs = append(cs, Commit{Time: 1000 + c.delta - 100 + int64(i), Paths: []string{"o.go"}})
		}
		cs = append(cs, Commit{Time: 1000 + c.delta, Paths: []string{"D.md"}})
		st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
		if st.K != c.wantK {
			t.Fatalf("delta=%d: k=%d want %d", c.delta, st.K, c.wantK)
		}
	}
}

func TestSameCommitCounts(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cs := []Commit{{Time: 0, Paths: []string{"s.go", "D.md"}}}
	st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
	if st.N != 1 || st.K != 1 || st.M != 0 {
		t.Fatalf("%+v", st)
	}
}

func TestDocWithNoChangesCountsWholeWindow(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cs := []Commit{src(0, 0), src(1, 100*day), src(2, 200*day)}
	st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
	if st.N != 3 || st.K != 0 || st.M != 3 {
		t.Fatalf("%+v", st)
	}
	if want := 1.0 / 7.0; math.Abs(st.P-want) > 1e-12 {
		t.Fatalf("p=%v", st.P)
	}
}

// Source changes before the document's first change count only within the follow window of that first change
// (the changes the new document answers); older ones do not (decisions/m5-35-fixture-fixes.md).
func TestChangesBeforeDocFirstChangeNotCounted(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cs := []Commit{src(0, 0)}
	for i := range WindowCommits + 1 {
		cs = append(cs, Commit{Time: int64(i+1) * 10 * day, Paths: []string{"other.go"}})
	}
	cs = append(cs, src(1, 100*day), Commit{Time: 101 * day, Paths: []string{"D.md"}}, src(2, 300*day))
	st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
	if st.N != 2 || st.K != 1 || st.M != 1 {
		t.Fatalf("%+v", st)
	}
}

func TestEmptyHistory(t *testing.T) {
	h := NewHistory(nil, nil)
	if h.Len() != 0 {
		t.Fatal("len")
	}
	st := h.Stats("D.md", "guide", fileScope(), nil)[0]
	if st.N != 0 || st.K != 0 || st.M != 0 || st.Reported() {
		t.Fatalf("%+v", st)
	}
	if _, ok := Sensitivity([]Stat{st}, "guide"); ok {
		t.Fatal("sensitivity without prior or changes")
	}
	if got, ok := Sensitivity([]Stat{st}, "plan"); !ok || got != 0.8 {
		t.Fatalf("%v %v", got, ok)
	}
	if _, _, ok := MaxRisk([]Stat{st}); ok {
		t.Fatal("risk")
	}
}

func TestThresholdsExact(t *testing.T) {
	// n=4 never reported, n=5 with lift exactly 1.5 reported, lift just below not.
	if (Stat{N: 4, Lift: 9}).Reported() {
		t.Fatal("n=4 reported")
	}
	if !(Stat{N: 5, Lift: 1.5}).Reported() {
		t.Fatal("n=5 lift=1.5 not reported")
	}
	if (Stat{N: 5, Lift: 1.4999}).Reported() {
		t.Fatal("lift below 1.5 reported")
	}
	if r, ok := (Stat{N: 5, Lift: 2, P: 0.5, M: 0}).Risk(); !ok || r != 0 {
		t.Fatalf("m=0 risk %v %v", r, ok)
	}
	if _, ok := (Stat{N: 3, Lift: 2, P: 0.5, M: 3}).Risk(); ok {
		t.Fatal("risk below n=5")
	}
}

func TestRiskMonotonicInM(t *testing.T) {
	prev := -1.0
	for m := 0; m < 20; m++ {
		r, ok := (Stat{N: 10, Lift: 2, P: 0.3, M: m}).Risk()
		if !ok || r < prev || r < 0 || r >= 1 {
			t.Fatalf("m=%d r=%v prev=%v", m, r, prev)
		}
		prev = r
	}
}

func TestIntentPriors(t *testing.T) {
	want := map[string]float64{"plan": .8, "api_reference": .6, "architecture": .35, "policy": .05}
	for in, p := range want {
		if got, ok := IntentPrior(in); !ok || got != p {
			t.Fatalf("%s: %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "guide", "PLAN"} {
		if _, ok := IntentPrior(in); ok {
			t.Fatalf("%q has a prior", in)
		}
	}
	// n >= MinSamples: the prior does not replace p.
	docs := map[string]bool{"D.md": true}
	cs := []Commit{{Time: 0, Paths: []string{"D.md"}}}
	for i := 0; i < 5; i++ {
		cs = append(cs, src(i, int64(i+1)*100*day))
	}
	st := NewHistory(cs, docs).Stats("D.md", "plan", fileScope(), docs)[0]
	if st.Prior || st.N != 5 {
		t.Fatalf("%+v", st)
	}
}

func TestSensitivityHighestPWithChanges(t *testing.T) {
	got, ok := Sensitivity([]Stat{{N: 3, P: 0.2}, {N: 0, P: 0.99}, {N: 6, P: 0.5}}, "plan")
	if !ok || got != 0.5 {
		t.Fatalf("%v %v", got, ok)
	}
}

func TestMaxRiskTieBreaksOnID(t *testing.T) {
	a := Stat{Kind: ScopeFile, ID: "b", N: 6, Lift: 2, P: 0.5, M: 2}
	b := Stat{Kind: ScopeFile, ID: "a", N: 6, Lift: 2, P: 0.5, M: 2}
	for _, in := range [][]Stat{{a, b}, {b, a}} {
		r, from, ok := MaxRisk(in)
		if !ok || from.ID != "a" || math.Abs(r-0.75) > 1e-12 {
			t.Fatalf("%v %+v %v", r, from, ok)
		}
	}
	// unreported scopes are ignored even with a higher raw risk.
	if _, from, _ := MaxRisk([]Stat{{ID: "x", N: 2, Lift: 9, P: 0.9, M: 9}, a}); from.ID != "b" {
		t.Fatalf("%+v", from)
	}
}

func TestSentenceSingularAndEmpty(t *testing.T) {
	s := Stat{N: 6, K: 1, M: 1, P: 0.4, Lift: 2}
	if got, want := Sentence(s, "X"), "Updated after 1 of 5 past changes to X; 1 change since."; got != want {
		t.Fatalf("%q", got)
	}
	s.M = 0
	if got := Sentence(s, "X"); !strings.HasSuffix(got, "0 changes since.") {
		t.Fatalf("%q", got)
	}
	if Sentence(Stat{N: 4, Lift: 5}, "X") != "" {
		t.Fatal("unreported sentence not empty")
	}
}

func TestPrefixScopes(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cs := []Commit{
		{Time: 0, Paths: []string{"D.md"}},
		{Time: 100 * day, Paths: []string{"Sources/EngineTrim/a.go"}},
		{Time: 200 * day, Paths: []string{"Sources/EngineTrimmer/b.go"}}, // sibling with shared name prefix: not covered
		{Time: 300 * day, Paths: []string{"Sources/EngineTrim"}},         // the path itself
		{Time: 400 * day, Paths: []string{"Sources/EngineTrim/sub/c.go", "Sources/EngineTrim/a.go"}},
	}
	h := NewHistory(cs, docs)
	for _, pre := range []string{"Sources/EngineTrim", "Sources/EngineTrim/"} {
		st := h.Stats("D.md", "guide", []Scope{{Kind: ScopeSubsystem, ID: "t" + pre, Prefixes: []string{pre}}}, docs)[0]
		if st.N != 3 {
			t.Fatalf("prefix %q: n=%d", pre, st.N)
		}
	}
	root := h.Stats("D.md", "guide", []Scope{{Kind: ScopeSubsystem, ID: "root", Prefixes: []string{"."}}}, docs)[0]
	if root.N != 4 { // the doc-only commit is excluded; document paths never count
		t.Fatalf("root n=%d", root.N)
	}
}

func TestDocPathsNeverSourceInScope(t *testing.T) {
	docs := map[string]bool{"D.md": true, "src/N.md": true}
	cs := []Commit{{Time: 0, Paths: []string{"D.md"}}, {Time: 100 * day, Paths: []string{"src/N.md"}}}
	h := NewHistory(cs, docs)
	st := h.Stats("D.md", "guide", []Scope{{Kind: ScopeSubsystem, ID: "s", Prefixes: []string{"src"}}}, docs)[0]
	if st.N != 0 {
		t.Fatalf("%+v", st)
	}
	if got := h.BaseRate("D.md"); got != 0.25 { // no source commits: (0+1)/(0+4)
		t.Fatalf("base rate %v", got)
	}
}

func TestDuplicatePathsInCommitCountOnce(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cs := []Commit{{Time: 0, Paths: []string{"D.md"}}, {Time: 100 * day, Paths: []string{"s.go", "s.go"}}}
	st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
	if st.N != 1 {
		t.Fatalf("%+v", st)
	}
}

func TestLiftAndReportedEndToEnd(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	cs := []Commit{{Time: 0, Paths: []string{"D.md"}}}
	// 6 s.go changes, every one followed by a doc change in the same commit; 20 unrelated source changes that are not.
	tm := int64(0)
	for i := 0; i < 6; i++ {
		tm += 100 * day
		cs = append(cs, Commit{Time: tm, Paths: []string{"s.go", "D.md"}})
	}
	for i := 0; i < 20; i++ {
		tm += 100 * day
		cs = append(cs, Commit{Time: tm, Paths: []string{"other.go"}})
	}
	tm += 100 * day
	cs = append(cs, Commit{Time: tm, Paths: []string{"s.go"}})
	st := NewHistory(cs, docs).Stats("D.md", "guide", fileScope(), docs)[0]
	if st.N != 7 || st.K != 6 || st.M != 1 {
		t.Fatalf("%+v", st)
	}
	if st.Lift < MinLift || !st.Reported() {
		t.Fatalf("lift %v", st.Lift)
	}
	if got := Sentence(st, "S"); got != "Updated after 6 of 6 past changes to S; 1 change since." {
		t.Fatalf("%q", got)
	}
}

func TestDeterministic(t *testing.T) {
	docs := map[string]bool{"D.md": true}
	var cs []Commit
	for i := 0; i < 40; i++ {
		p := []string{"src/a.go", "src/b/c.go"}[i%2 : i%2+1]
		if i%3 == 0 {
			p = append(append([]string{}, p...), "D.md")
		}
		cs = append(cs, Commit{Time: int64(i) * 2 * day, Paths: p})
	}
	scopes := []Scope{
		{Kind: ScopeSubsystem, ID: "s", Prefixes: []string{"src"}},
		{Kind: ScopeFile, ID: "f", Paths: []string{"src/a.go"}},
	}
	first := NewHistory(cs, docs).Stats("D.md", "plan", scopes, docs)
	for i := 0; i < 5; i++ {
		h := NewHistory(cs, docs)
		got := h.Stats("D.md", "plan", scopes, docs)
		again := h.Stats("D.md", "plan", scopes, docs) // cached scope lists
		if !reflect.DeepEqual(first, got) || !reflect.DeepEqual(first, again) {
			t.Fatalf("not deterministic: %+v vs %+v", first, got)
		}
	}
	if first[0].Kind != ScopeSubsystem || first[1].Kind != ScopeFile {
		t.Fatal("output order must follow scopes")
	}
}
