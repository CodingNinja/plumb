package decisions

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestMergeEmptyAndSingle(t *testing.T) {
	if got := Merge(nil); len(got) != 0 {
		t.Fatalf("nil: %+v", got)
	}
	got := Merge([]Candidate{{Key: "a", Statement: "x", DecidedMs: 7}})
	if len(got) != 1 || got[0].DecidedMs != 7 || len(got[0].Absorbed) != 0 {
		t.Fatalf("single: %+v", got)
	}
}

func TestMergeDeterministicUnderShuffle(t *testing.T) {
	base := []Candidate{
		{Key: "adr:1", Source: "adr", Observed: true, Path: "d/1.md", Statement: "cache parsed results in memory store"},
		{Key: "c:1", Source: "commit_trailer", Observed: true, Touches: []string{"d/1.md"}, Statement: "cache parsed results in memory store", DecidedMs: 50},
		{Key: "c:2", Source: "commit_pattern", Links: []string{"c:1"}, Statement: "cache parsed results memory store", DecidedMs: 20},
		{Key: "x:1", Source: "doc_section", Statement: "totally unrelated wording here"},
	}
	want := Merge(base)
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 50; i++ {
		in := slices.Clone(base)
		rng.Shuffle(len(in), func(a, b int) { in[a], in[b] = in[b], in[a] })
		if got := Merge(in); !reflect.DeepEqual(got, want) {
			t.Fatalf("order dependent:\n%+v\n%+v", got, want)
		}
	}
	if len(want) != 2 || want[0].Winner.Key != "adr:1" || !slices.Equal(want[0].Absorbed, []string{"c:1", "c:2"}) || want[0].DecidedMs != 20 {
		t.Fatalf("transitive merge: %+v", want)
	}
}

func TestMergeDoesNotMutateInputAndDedupesKeys(t *testing.T) {
	in := []Candidate{{Key: "b", Statement: "one"}, {Key: "a", Statement: "two"}, {Key: "a", Statement: "two"}}
	got := Merge(in)
	if in[0].Key != "b" {
		t.Fatal("input reordered")
	}
	if len(got) != 2 {
		t.Fatalf("duplicate key kept: %+v", got)
	}
}

func TestMergeUnknownSubsystemMatchesAny(t *testing.T) {
	a := Candidate{Key: "a", Source: "adr", Path: "a.md", Statement: "use queue for jobs", Subsystem: "x"}
	b := Candidate{Key: "b", Source: "doc_section", Links: []string{"a.md"}, Statement: "use queue for jobs", Subsystem: ""}
	if got := Merge([]Candidate{a, b}); len(got) != 1 {
		t.Fatalf("unknown subsystem should match: %+v", got)
	}
}

func TestMergeJaccardThresholdExact(t *testing.T) {
	// 3 shared of 5 distinct tokens = 0.6: merges; 2 of 4 = 0.5 below.
	a := Candidate{Key: "a", Source: "adr", Path: "a.md", Statement: "alpha beta gamma delta"}
	ok := Candidate{Key: "b", Source: "doc_section", Links: []string{"a.md"}, Statement: "alpha beta gamma epsilon"}
	if j := Jaccard(Tokens(a.Statement), Tokens(ok.Statement)); j != 0.6 {
		t.Fatalf("setup jaccard %v", j)
	}
	if got := Merge([]Candidate{a, ok}); len(got) != 1 {
		t.Fatal("jaccard exactly 0.6 must merge")
	}
	no := Candidate{Key: "c", Source: "doc_section", Links: []string{"a.md"}, Statement: "alpha beta zeta eta"}
	if got := Merge([]Candidate{a, no}); len(got) != 2 {
		t.Fatal("jaccard 0.5 must not merge")
	}
}

func TestMergeWinnerRankAndBasis(t *testing.T) {
	a := Candidate{Key: "z", Source: "commit_pattern", Observed: false, Path: "p", Statement: "same words here"}
	b := Candidate{Key: "a", Source: "code_comment", Observed: true, Links: []string{"z"}, Statement: "same words here"}
	got := Merge([]Candidate{a, b})
	if len(got) != 1 || got[0].Winner.Key != "a" {
		t.Fatalf("code_comment outranks commit_pattern: %+v", got)
	}
	c := Candidate{Key: "m", Source: "doc_section", Observed: false, Path: "q", Statement: "same words here"}
	d := Candidate{Key: "n", Source: "doc_section", Observed: true, Links: []string{"m"}, Statement: "same words here"}
	if got := Merge([]Candidate{c, d}); got[0].Winner.Key != "n" {
		t.Fatalf("observed beats inferred at equal rank: %+v", got)
	}
}

func TestMergeLinear(t *testing.T) {
	var cs []Candidate
	for i := 0; i < 20000; i++ {
		cs = append(cs, Candidate{Key: fmt.Sprintf("k%06d", i), Statement: fmt.Sprintf("word%d other%d", i, i)})
	}
	if got := Merge(cs); len(got) != len(cs) {
		t.Fatalf("got %d", len(got))
	}
}

func TestTokens(t *testing.T) {
	got := Tokens("The Use of SQLite, sqlite & go! it a")
	want := []string{"sqlite"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	if got := Tokens(""); len(got) != 0 {
		t.Fatal("empty")
	}
	if got := Tokens("Überträger ünd 42"); !slices.Equal(got, []string{"überträger", "ünd"}) {
		t.Fatalf("unicode: %v", got)
	}
}

func TestJaccardIdentityAndDisjoint(t *testing.T) {
	a := Tokens("alpha beta")
	if Jaccard(a, a) != 1 {
		t.Fatal("identity")
	}
	if Jaccard(a, Tokens("gamma delta")) != 0 {
		t.Fatal("disjoint")
	}
	if Jaccard(a, nil) != 0 {
		t.Fatal("one empty")
	}
}

func TestRefs(t *testing.T) {
	got := Refs("see `Makefile target` and docs/a/b.md plus v1.2.3, then 2.0; docs/a/b.md again")
	want := []string{"Makefile target", "docs/a/b.md", "v1.2.3", "2.0"}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	long := strings.Repeat("a/b.md ", 1) // dedupe
	_ = long
	var sb strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&sb, "f%d.go ", i)
	}
	if got := Refs(sb.String()); len(got) != MaxRefsPerAssumption {
		t.Fatalf("cap: %d", len(got))
	}
	if got := Refs("nothing checkable here"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestAssumptionsCuesAndCap(t *testing.T) {
	for _, cue := range []string{"because x.go", "Since x.go", "given x.go", "we assume x.go", "assumption: x.go", "until x.go", "as long as x.go"} {
		if as := Assumptions("We pick A "+cue+" holds.", nil); len(as) != 1 {
			t.Errorf("cue %q: %d", cue, len(as))
		}
	}
	if as := Assumptions("We pick A. It is good.", nil); len(as) != 0 {
		t.Fatal("no cue, no assumption")
	}
	if as := Assumptions("", nil); len(as) != 0 {
		t.Fatal("empty")
	}
	text := strings.Repeat("because it is so.\n", 50)
	if as := Assumptions(text, nil); len(as) != MaxAssumptions {
		t.Fatalf("cap: %d", len(as))
	}
}

func TestAssumptionsNilResolverUnknown(t *testing.T) {
	as := Assumptions("because `a.go` is stable", nil)
	if len(as) != 1 || as[0].State != StateUnknown || as[0].EvidenceIDs == nil || len(as[0].EvidenceIDs) != 0 {
		t.Fatalf("%+v", as)
	}
}

func TestAssumptionsAllResolvedHolds(t *testing.T) {
	r := func(s string) (string, bool) { return "h", true }
	as := Assumptions("because `a.go` and b/c.go agree", r)
	if len(as) != 1 || as[0].State != StateHolds || len(as[0].EvidenceIDs) != 2 {
		t.Fatalf("%+v", as)
	}
}

func TestMarshalParseEdges(t *testing.T) {
	if s, err := Marshal(nil); s != "" || err != nil {
		t.Fatal("empty marshal")
	}
	if as, err := Parse(""); as != nil || err != nil {
		t.Fatal("empty parse")
	}
	if _, err := Parse("{not json"); err == nil {
		t.Fatal("bad json must error")
	}
	in := []Assumption{{Text: "t", EvidenceIDs: []string{"a@b@c"}, State: StateHolds}}
	s, _ := Marshal(in)
	if s2, _ := Marshal(in); s != s2 {
		t.Fatal("marshal not deterministic")
	}
	back, err := Parse(s)
	if err != nil || !reflect.DeepEqual(back, in) {
		t.Fatalf("%v %v", back, err)
	}
}

func TestSplitEvidence(t *testing.T) {
	for _, c := range []struct{ in, ref, hash string }{
		{"a.go@h1", "a.go", "h1"}, {"user@host/x@h2", "user@host/x", "h2"}, {"nohash", "nohash", ""}, {"a@", "a", ""},
	} {
		if r, h := SplitEvidence(c.in); r != c.ref || h != c.hash {
			t.Errorf("%q -> %q %q", c.in, r, h)
		}
	}
}

func TestRecheckStates(t *testing.T) {
	cur := func(string) (string, bool) { return "", false }
	if st, ch := Recheck(Assumption{}, cur); st != StateUnknown || ch != nil {
		t.Fatalf("no evidence: %s %v", st, ch)
	}
	a := Assumption{EvidenceIDs: []string{"a@1", "b@2"}}
	m := map[string]string{"a": "1", "b": "2"}
	f := func(r string) (string, bool) { h, ok := m[r]; return h, ok }
	if st, ch := Recheck(a, f); st != StateHolds || ch != nil {
		t.Fatalf("%s %v", st, ch)
	}
	m["a"], m["b"] = "x", "y"
	if st, ch := Recheck(a, f); st != StateChanged || !slices.Equal(ch, []string{"a", "b"}) {
		t.Fatalf("%s %v", st, ch)
	}
}

func TestSupersessionEdges(t *testing.T) {
	in := []Row{
		{Key: "a", Status: "accepted", SupersededBy: "a"},
		{Key: "b", Status: "rejected", SupersededBy: "c"},
		{Key: "d", Status: "reverted", SupersededBy: "c"},
		{Key: "e", Status: "proposed", SupersededBy: "c"},
		{Key: "c", Status: "accepted"},
	}
	orig := slices.Clone(in)
	out := ApplySupersession(in)
	if !reflect.DeepEqual(in, orig) {
		t.Fatal("input mutated")
	}
	want := map[string]string{"a": "accepted", "b": "rejected", "d": "reverted", "e": "superseded", "c": "accepted"}
	for _, r := range out {
		if want[r.Key] != r.Status {
			t.Errorf("%s: %s", r.Key, r.Status)
		}
	}
}

func TestEffectiveEdges(t *testing.T) {
	rows := []Row{
		{Key: "z", Status: "proposed", Basis: "attested"}, {Key: "z", Status: "proposed", Basis: "attested"},
		{Key: "a", Status: "proposed", Basis: "attested"}, {Key: "i", Status: "proposed", Basis: "inferred"},
	}
	eff := EffectiveRows(rows, []Registration{
		{Key: "z", Status: "rejected", AtMs: 1}, {Key: "z", Status: "accepted", AtMs: 9}, {Key: "z", Status: "deferred", AtMs: 3},
		{Key: "a", Status: "bogus", AtMs: 5}, {Key: "i", Status: "accepted", AtMs: 5},
	})
	if len(eff) != 3 || eff[0].Key != "a" || eff[1].Key != "i" || eff[2].Key != "z" {
		t.Fatalf("order/dedupe: %+v", eff)
	}
	if eff[0].Basis != "attested" || eff[0].Status != "proposed" {
		t.Fatalf("invalid status ignored: %+v", eff[0])
	}
	if eff[1].Basis != "inferred" {
		t.Fatalf("inferred never judged: %+v", eff[1])
	}
	if eff[2].Basis != "judged" || eff[2].Status != "accepted" || eff[2].AcceptedMs != 9 {
		t.Fatalf("latest wins: %+v", eff[2])
	}
	if got := EffectiveRows(nil, nil); len(got) != 0 {
		t.Fatal("empty")
	}
}

func TestFindingsVanishedEvidenceAndOrder(t *testing.T) {
	mk := func(k string) Decided {
		return Decided{Key: k, Title: "t", Path: "p.md", Line: 1, Assumptions: []Assumption{
			{Text: "because gone.go exists", EvidenceIDs: []string{"gone.go@h"}, State: StateHolds},
			{Text: "because ok.go exists", EvidenceIDs: []string{"ok.go@h"}, State: StateHolds},
			{Text: "no evidence", State: StateUnknown},
		}}
	}
	in := &FindingsInput{Decisions: []Decided{mk("adr:2"), mk("adr:1")}, Current: map[string]string{"ok.go": "h"}}
	got, err := Findings(in)
	if err != nil || len(got) != 2 {
		t.Fatalf("%d %v", len(got), err)
	}
	if got[0].SubjectKey != "adr:1" || got[1].SubjectKey != "adr:2" {
		t.Fatal("order by key")
	}
	if in.Decisions[0].Key != "adr:2" {
		t.Fatal("input reordered")
	}
	if got[0].Basis != "inferred" && string(got[0].Basis) != "inferred" {
		t.Fatalf("basis %v", got[0].Basis)
	}
	last := got[0].Evidence[len(got[0].Evidence)-1]
	if last.Excerpt != "no longer present" {
		t.Fatalf("vanished evidence: %+v", last)
	}
	again, _ := Findings(in)
	if !reflect.DeepEqual(got, again) {
		t.Fatal("not deterministic")
	}
	if none, err := Findings(&FindingsInput{}); err != nil || len(none) != 0 {
		t.Fatal("empty input")
	}
}

func TestFindingsLongExcerptTruncated(t *testing.T) {
	long := "because x.go " + strings.Repeat("é", 5000)
	got, err := Findings(&FindingsInput{
		Decisions: []Decided{{Key: "k", Path: "p", Line: 1, Assumptions: []Assumption{{Text: long, EvidenceIDs: []string{"x.go@a"}}}}},
		Current:   map[string]string{"x.go": "b"},
	})
	if err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	if n := len([]rune(got[0].Evidence[0].Excerpt)); n >= len([]rune(long)) {
		t.Fatalf("not truncated: %d", n)
	}
}

func TestRulesValid(t *testing.T) {
	rs := Rules()
	if len(rs) != 1 || rs[0].ID != RuleAssumptionChanged {
		t.Fatalf("%+v", rs)
	}
}
