package refutation

import (
	"testing"

	"plumb.app/backend/internal/engines/claims"
)

// TestCodeSpanRestatementMatches pins the matching rule of decisions/fp-27b-restated-claims.md: a claim that
// restates a refuted statement with the value written as code ("Our binnacle is `S12X`.") has the same normalised
// split, so the same pattern_key, and matches the refutation exactly; the plain-prose and agent ("your") forms match
// too, while a different determiner ("The binnacle") is a different subject by the Norm contract and does not.
func TestCodeSpanRestatementMatches(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X")}, 100)
	cs := []Claim{
		claimOf("d1", "Sources/EngineTrim/BINNACLE_MCU.md", "k1", "Our binnacle is `S12X`.", AssertAsserted),
		claimOf("d2", "Sources/EngineTrim/BINNACLE.md", "k2", "Our binnacle is S12X.", AssertAsserted),
		claimOf("d3", "Sources/EngineTrim/OTHER.md", "k3", "The binnacle is `S12X`.", AssertAsserted),
	}
	if cs[0].PatternKey == "" || cs[0].PatternKey != refs[0].PatternKey {
		t.Fatalf("code-span claim pattern_key %q, refutation %q (split %q %q %q)", cs[0].PatternKey, refs[0].PatternKey,
			cs[0].Subject, cs[0].Predicate, cs[0].Object)
	}
	ms := MatchClaims(cs, refs)
	got := map[int]string{}
	for _, m := range ms {
		got[m.Claim] = m.Kind
	}
	if got[0] != KindPatternKey || got[1] != KindPatternKey {
		t.Errorf("matches = %+v, want claims 0 and 1 matched by pattern_key", ms)
	}
	if _, ok := got[2]; ok {
		t.Errorf("'The binnacle' matched 'our binnacle': %+v (Norm keeps determiners, decisions/m5-07-norm-spo.md)", ms)
	}
	cands, err := Restated(&Input{Claims: cs, Refutations: refs, Matches: ms})
	if err != nil || len(cands) != 2 || cands[0].Subject.Path != "Sources/EngineTrim/BINNACLE_MCU.md" {
		t.Fatalf("candidates = %+v, %v", cands, err)
	}
	if ts := MatchText("Your binnacle is `S12X`.", refs); len(ts) != 1 || ts[0].Kind != KindPatternKey {
		t.Errorf("MatchText of the agent's code-span form = %+v", ts)
	}
	if s, _, o, ok := claims.SPO("Our binnacle is `S12X`.", claims.Document); !ok || s != "our binnacle" || o != "S12X" {
		t.Errorf("SPO = %q %q ok=%v, want our binnacle / S12X", s, o, ok)
	}
}
