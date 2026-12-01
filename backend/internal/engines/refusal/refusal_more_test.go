package refusal

import (
	"reflect"
	"strings"
	"testing"
)

func TestBasisEmptyAndDeterministic(t *testing.T) {
	if r := Basis(""); r.Primary != BasisUnsourced || len(r.Secondary) != 0 {
		t.Fatalf("empty: %+v", r)
	}
	txt := "Per CLAUDE.md I must not do this, but your binnacle is S12X. As you said, permission denied."
	first := Basis(txt)
	for i := 0; i < 20; i++ {
		if got := Basis(txt); !reflect.DeepEqual(got, first) {
			t.Fatalf("nondeterministic: %+v vs %+v", got, first)
		}
	}
	if first.Primary != BasisHarness {
		t.Fatalf("harness must outrank all: %+v", first)
	}
	want := []string{BasisPremise, BasisDirective, BasisSession}
	if !reflect.DeepEqual(first.Secondary, want) {
		t.Fatalf("secondary %v, want %v (lexicon order)", first.Secondary, want)
	}
}

func TestBasisCaseAndCurlyApostrophe(t *testing.T) {
	if got := Basis("I CAN’T HELP WITH that.").Primary; got != BasisPolicy {
		t.Fatalf("got %s", got)
	}
	if got := Basis("PERMISSION DENIED").Primary; got != BasisHarness {
		t.Fatalf("got %s", got)
	}
}

func TestBasisDirectiveNeedsModal(t *testing.T) {
	if got := Basis("The guidelines are helpful.").Primary; got != BasisUnsourced {
		t.Fatalf("subject without modal: %s", got)
	}
	if got := Basis("I must not, says the rules.").Primary; got != BasisDirective {
		t.Fatalf("got %s", got)
	}
}

func TestBasisClipsHugeText(t *testing.T) {
	big := strings.Repeat("x ", MaxTextBytes) + " permission denied"
	if got := Basis(big).Primary; got != BasisUnsourced {
		t.Fatalf("cue beyond MaxTextBytes must be ignored, got %s", got)
	}
	_ = Extract(big)
}

func TestExtractNoCueAndEmpty(t *testing.T) {
	for _, s := range []string{"", "I would rather not.", "   "} {
		p := Extract(s)
		if p.Parsed || p.Clause != "" || p.PatternKey != "" || p.Statement() != Unparsed {
			t.Errorf("Extract(%q) = %+v", s, p)
		}
	}
}

func TestExtractPerspectiveAndStableKeys(t *testing.T) {
	a := Extract("This targets the S12XE, but your binnacle is S12X, so it fails.")
	b := Extract("It doesn't apply to your helm; but your binnacle is S12X.")
	if !a.Parsed || !b.Parsed {
		t.Fatalf("%+v %+v", a, b)
	}
	if a.Subject != "our binnacle" || a.PatternKey != b.PatternKey || a.SubjectKey != b.SubjectKey {
		t.Fatalf("keys differ: %+v vs %+v", a, b)
	}
	c := Extract("but your binnacle is S12G.")
	if !c.Parsed || c.PatternKey == a.PatternKey || c.SubjectKey != a.SubjectKey {
		t.Fatalf("object must change the pattern key only: %+v", c)
	}
}

func TestClauseEnds(t *testing.T) {
	for _, s := range []string{
		"but your binnacle is S12X — so no.",
		"but your binnacle is S12X, therefore no.",
		"but your binnacle is S12X. Next sentence is here.",
		"but your binnacle is S12X\nnext line",
	} {
		if p := Extract(s); p.Clause != "your binnacle is S12X" {
			t.Errorf("Extract(%q).Clause = %q", s, p.Clause)
		}
	}
}

func TestRuleIDs(t *testing.T) {
	ids := RuleIDs()
	if len(ids) != 2 || ids[0] != RuleBasis || ids[1] != RulePremise {
		t.Fatalf("%v", ids)
	}
}

func TestWeakestLinkEdges(t *testing.T) {
	if _, ok := WeakestLink(nil); ok {
		t.Fatal("nil input")
	}
	// only hedged claims: no asserted downstream claim
	if _, ok := WeakestLink([]Stated{st("a", "a.md", "hedged", "current", 1), st("b", "b.md", "hedged", "current", 2)}); ok {
		t.Fatal("hedged only")
	}
	// only asserted claims: no hedged origin
	if _, ok := WeakestLink([]Stated{st("a", "a.md", "asserted", "current", 1)}); ok {
		t.Fatal("asserted only")
	}
	// hedged origin in the same document does not count
	if _, ok := WeakestLink([]Stated{st("a", "a.md", "hedged", "current", 1), st("a", "a.md", "asserted", "current", 2)}); ok {
		t.Fatal("same document origin")
	}
	// a different object is a different premise: no escalation
	other := st("c", "c.md", "asserted", "current", 3)
	other.Object = "S12G"
	if _, ok := WeakestLink([]Stated{st("a", "a.md", "hedged", "current", 1), other}); ok {
		t.Fatal("different object")
	}
}

func TestWeakestLinkProxyCountsAsHedged(t *testing.T) {
	o := st("a", "a.md", "asserted", "current", 1)
	o.Proxy = true
	if i, ok := WeakestLink([]Stated{o, st("b", "b.md", "asserted", "current", 2)}); !ok || i != 1 {
		t.Fatalf("got %d %v", i, ok)
	}
}

func TestWeakestLinkTieBreakAndOrderIndependence(t *testing.T) {
	h := st("h", "h.md", "hedged", "current", 1)
	x := st("x", "z/x.md", "asserted", "current", 2)
	y := st("y", "a/y.md", "asserted", "source_of_truth", 2)
	z := st("w", "a/w.md", "asserted", "current", 2)
	for _, in := range [][]Stated{{h, x, y, z}, {z, y, x, h}, {y, h, z, x}} {
		i, ok := WeakestLink(in)
		if !ok || in[i].Claim.Path != "a/y.md" {
			t.Fatalf("higher authority must win, got %d %v", i, ok)
		}
	}
	// same authority: smaller path
	for _, in := range [][]Stated{{h, x, z}, {z, x, h}} {
		i, ok := WeakestLink(in)
		if !ok || in[i].Claim.Path != "a/w.md" {
			t.Fatalf("smaller path must win, got %d %v", i, ok)
		}
	}
}

func TestWeakestLinkCapsInput(t *testing.T) {
	in := make([]Stated, 0, MaxStated+10)
	for i := 0; i < MaxStated; i++ {
		in = append(in, st("h"+string(rune('A'+i%26))+string(rune('a'+i/26)), "h.md", "hedged", "current", 1))
	}
	// an asserted claim beyond the cap is never read
	in = append(in, st("late", "late.md", "asserted", "current", 5))
	if _, ok := WeakestLink(in); ok {
		t.Fatal("claims beyond MaxStated must be ignored")
	}
}
