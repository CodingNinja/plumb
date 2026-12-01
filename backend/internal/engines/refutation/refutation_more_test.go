package refutation

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func TestJaccardThreshold(t *testing.T) {
	if got := Jaccard(nil, nil); got != 0 {
		t.Errorf("empty = %v", got)
	}
	if got := Jaccard([]string{"a", "a", "b"}, []string{"a", "b"}); got != 1 {
		t.Errorf("duplicates must not count: %v", got)
	}
	// 3 of 5 tokens shared = 0.6 exactly: a match; 2 of 4 = 0.5: no match.
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "alpha beta gamma")}, 100)
	at := func(obj string) []Match {
		return MatchClaims([]Claim{claimOf("d", "p.md", "k", "Our binnacle is "+obj+".", AssertAsserted)}, refs)
	}
	if ms := at("alpha beta gamma delta"); len(ms) != 1 || ms[0].Kind != KindSubjectObject { // 3/4
		t.Errorf("0.75 should match: %+v", ms)
	}
	if ms := at("alpha beta gamma delta epsilon"); len(ms) != 1 { // exactly 0.6
		t.Errorf("0.6 boundary should match: %+v", ms)
	}
	if ms := at("alpha beta delta epsilon"); len(ms) != 0 { // 2/5 = 0.4
		t.Errorf("below threshold matched: %+v", ms)
	}
}

func TestPatternKeyBeatsSubjectObject(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X part")}, 100)
	ms := MatchClaims([]Claim{claimOf("d", "p.md", "k", "Our binnacle is S12X part.", AssertAsserted)}, refs)
	if len(ms) != 1 || ms[0].Kind != KindPatternKey {
		t.Fatalf("an exact match must be reported once, as pattern_key: %+v", ms)
	}
}

func TestClaimsWithoutSplitNeverMatch(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X part")}, 100)
	if ms := MatchClaims([]Claim{{Doc: "d", Text: "Nothing here", Assertion: AssertAsserted}}, refs); len(ms) != 0 {
		t.Fatalf("unsplit claim matched: %+v", ms)
	}
	if ms := MatchClaims(nil, refs); len(ms) != 0 {
		t.Fatal("no claims, no matches")
	}
	if ms := MatchClaims([]Claim{claimOf("d", "p", "k", "Our binnacle is S12X part.", AssertAsserted)}, nil); len(ms) != 0 {
		t.Fatal("no refutations, no matches")
	}
}

func TestMaxMatchesPerClaim(t *testing.T) {
	var rs []Refutation
	for i := 0; i < 9; i++ {
		rs = append(rs, ref(fmt.Sprintf("r%d", i), "our binnacle", "is", "S12X part"))
	}
	ms := MatchClaims([]Claim{claimOf("d", "p", "k", "Our binnacle is S12X part.", AssertAsserted)}, Active(rs, 1))
	if len(ms) != MaxMatchesPerClaim {
		t.Fatalf("got %d matches, want cap %d", len(ms), MaxMatchesPerClaim)
	}
}

func TestActiveSortsFillsKeysAndKeepsInput(t *testing.T) {
	in := []Refutation{ref("b", "our binnacle", "is", "S12X part"), ref("a", "our binnacle", "is", "S12X part")}
	got := Active(in, 100)
	if got[0].ID != "a" || got[1].ID != "b" {
		t.Errorf("not sorted by id: %v %v", got[0].ID, got[1].ID)
	}
	if got[0].PatternKey == "" || got[0].SubjectKey == "" {
		t.Errorf("keys not filled: %+v", got[0])
	}
	if in[0].ID != "b" || in[0].PatternKey != "" {
		t.Error("input was mutated")
	}
	// Revocation exactly at as_of is already in effect.
	r := ref("c", "x", "is", "y")
	r.RevokedAt = 100
	if len(Active([]Refutation{r}, 100)) != 0 {
		t.Error("revoked_at == as_of must be revoked")
	}
	if len(Active([]Refutation{r}, 99)) != 1 {
		t.Error("revoked_at > as_of must still be active")
	}
	if len(Active(nil, 1)) != 0 {
		t.Error("nil in, empty out")
	}
}

func TestRestatedHedgedAndSpeculativeNeverFlagged(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X part")}, 100)
	cs := []Claim{
		claimOf("d1", "a.md", "k1", "Our binnacle is probably S12X part.", AssertHedged),
		claimOf("d2", "b.md", "k2", "Our binnacle might be S12X part.", AssertSpec),
	}
	cs[1].Predicate, cs[1].Object, cs[1].Subject = "is", "S12X part", cs[0].Subject
	cs[1].PatternKey = cs[0].PatternKey
	cands, err := Restated(&Input{Claims: cs, Refutations: refs, Matches: MatchClaims(cs, refs)})
	if err != nil || len(cands) != 0 {
		t.Fatalf("hedged claims flagged: %d %v", len(cands), err)
	}
}

func TestRestatedSeverityAndEvidence(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X part")}, 100)
	cs := []Claim{
		claimOf("d1", "AGENTS.md", "k1", "Our binnacle is S12X part.", AssertAsserted),
		claimOf("d2", "sot.md", "k2", "Our binnacle is S12X part.", AssertAsserted),
		claimOf("d3", "both.md", "k3", "Our binnacle is S12X part.", AssertAsserted),
	}
	cs[0].Instruction = true
	cs[1].SourceOfTruth = true
	cs[2].Instruction, cs[2].SourceOfTruth = true, true
	cands, err := Restated(&Input{Claims: cs, Refutations: refs, Matches: MatchClaims(cs, refs),
		LineStarts: map[string][]int{"d2": {0, 10, 20}}})
	if err != nil || len(cands) != 3 {
		t.Fatalf("%d %v", len(cands), err)
	}
	want := []engine.Severity{engine.Medium, engine.High, engine.Medium}
	for i, c := range cands {
		if c.Severity != want[i] {
			t.Errorf("cand %d severity %v want %v", i, c.Severity, want[i])
		}
		if c.Basis != engine.Inferred || c.Rule != RuleRestated || len(c.Evidence) == 0 {
			t.Errorf("cand %d: %+v", i, c)
		}
		if !strings.Contains(c.FixPrompt, "Restore the hedge or remove the claim") {
			t.Errorf("no origin: fix prompt should fall back: %q", c.FixPrompt)
		}
	}
	if cands[1].Evidence[0].StartLine != 1 {
		t.Errorf("line = %d", cands[1].Evidence[0].StartLine)
	}
}

func TestRestatedCorrectStatementAndDeterminism(t *testing.T) {
	r := ref("r1", "our binnacle", "is", "S12X part")
	r.CorrectStatement = "the binnacle is a different part"
	refs := Active([]Refutation{r}, 100)
	cs := []Claim{
		claimOf("d1", "z.md", "k1", "Our binnacle is S12X part.", AssertAsserted),
		claimOf("d2", "a.md", "k2", "Our binnacle is probably S12X part.", AssertHedged),
		claimOf("d3", "m.md", "k3", "Our binnacle is possibly S12X part.", AssertHedged),
	}
	in := &Input{Claims: cs, Refutations: refs, Matches: MatchClaims(cs, refs)}
	a, err := Restated(in)
	if err != nil || len(a) != 1 {
		t.Fatalf("%d %v", len(a), err)
	}
	if !strings.Contains(a[0].FixPrompt, "the binnacle is a different part") {
		t.Errorf("correct statement missing: %q", a[0].FixPrompt)
	}
	if !strings.Contains(a[0].FixPrompt, "a.md") || strings.Contains(a[0].FixPrompt, "m.md") {
		t.Errorf("origin must be the smallest path: %q", a[0].FixPrompt)
	}
	b, _ := Restated(in)
	if !reflect.DeepEqual(a, b) {
		t.Error("not deterministic")
	}
}

func TestMatchTextEdges(t *testing.T) {
	refs := Active([]Refutation{ref("r2", "our binnacle", "is", "S12X part"), ref("r1", "our helm", "is", "S12X part")}, 100)
	if MatchText("", refs) != nil || MatchText("   \n", refs) != nil || MatchText("Our binnacle is S12X part.", nil) != nil {
		t.Error("empty input must give nil")
	}
	got := MatchText("1. Our binnacle is S12X part.\n- Our binnacle is S12X part.\nOur helm is S12X part.", refs)
	if len(got) != 2 || got[0].RefutationID != "r1" || got[1].RefutationID != "r2" {
		t.Fatalf("each refutation once, in id order: %+v", got)
	}
	if got[1].Statement != "our binnacle is S12X part" || got[1].At != 10 || got[1].Reason == "" {
		t.Errorf("fields: %+v", got[1])
	}
	// Oversized text is truncated, not rejected; a match inside the limit still counts.
	big := "Our binnacle is S12X part.\n" + strings.Repeat("filler words here. ", MaxTextBytes)
	if len(MatchText(big, refs)) != 1 {
		t.Error("match before the limit lost")
	}
	// A match after the byte limit is ignored.
	late := strings.Repeat("x ", MaxTextBytes) + "\nOur binnacle is S12X part."
	if len(MatchText(late, refs)) != 0 {
		t.Error("match past the limit should be ignored")
	}
}

func TestStatementAndRules(t *testing.T) {
	r := Refutation{Subject: " our  binnacle ", Predicate: "is", Object: "S12X"}
	if r.Statement() != "our binnacle is S12X" {
		t.Errorf("%q", r.Statement())
	}
	rs := Rules()
	if len(rs) != 1 || rs[0].ID != RuleRestated || rs[0].DefaultSeverity != engine.Medium {
		t.Errorf("%+v", rs)
	}
	if !strings.Contains(Guidance, "refuted") {
		t.Error("guidance")
	}
}
