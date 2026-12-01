package refutation

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/claims"
	"plumb.app/backend/internal/engines/engine"
)

func ref(id, s, p, o string) Refutation {
	return Refutation{ID: id, Subject: s, Predicate: p, Object: o, Reason: "nearest-relative image is not identity evidence", At: 10}
}

func claimOf(doc, path, key, text, assertion string) Claim {
	s, p, o, _ := claims.SPO(text, claims.Document)
	return Claim{Doc: doc, Path: path, ClaimKey: key, Text: text, Assertion: assertion, Subject: s, Predicate: p, Object: o,
		PatternKey: claims.PatternKey(s, p, o)}
}

func TestMatchAndRestated(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X part")}, 100)
	cs := []Claim{
		claimOf("d1", "reports/CAPTURE_SUMMARY.md", "k1", "Our binnacle is S12X part.", AssertAsserted),
		claimOf("d2", "reports/HELM_FLASH_PLAN.md", "k2", "Our binnacle is S12X part number.", AssertAsserted),
		claimOf("d3", "reports/INVENTORY.md", "k3", "Our binnacle is probably S12X part.", AssertHedged),
		claimOf("d4", "reports/ENGINE.md", "k4", "The engine is S12X.", AssertAsserted),
	}
	cs[1].SourceOfTruth = true
	ms := MatchClaims(cs, refs)
	if len(ms) != 3 || ms[0].Kind != KindPatternKey || ms[1].Kind != KindSubjectObject || ms[0].Claim != 0 || ms[1].Claim != 1 {
		t.Fatalf("matches = %+v", ms)
	}
	cands, err := Restated(&Input{Claims: cs, Refutations: refs, Matches: ms})
	if err != nil || len(cands) != 2 {
		t.Fatalf("candidates = %d, %v", len(cands), err)
	}
	if cands[0].Severity != engine.Medium || cands[1].Severity != engine.High {
		t.Errorf("severity %v %v", cands[0].Severity, cands[1].Severity)
	}
	if !strings.Contains(cands[0].FixPrompt, "INVENTORY.md") || len(cands[0].Evidence) != 2 {
		t.Errorf("fix prompt lacks the hedged origin: %q", cands[0].FixPrompt)
	}
}

func TestRevokedStopsMatching(t *testing.T) {
	r := ref("r1", "our binnacle", "is", "S12X part")
	r.RevokedAt = 50
	if got := Active([]Refutation{r}, 100); len(got) != 0 {
		t.Fatalf("revoked refutation still active: %v", got)
	}
	if got := Active([]Refutation{r}, 40); len(got) != 1 {
		t.Fatalf("refutation revoked after as_of must stay active")
	}
}

func TestMatchText(t *testing.T) {
	refs := Active([]Refutation{ref("r1", "our binnacle", "is", "S12X part")}, 100)
	got := MatchText("Summary.\nBut your binnacle is S12X part, so this image applies.", refs)
	if len(got) != 1 || got[0].By != "human" || got[0].Kind != KindPatternKey {
		t.Fatalf("matches = %+v", got)
	}
	if len(MatchText("The engine is S12X part.", refs)) != 0 {
		t.Fatal("different subject must not match")
	}
}

func TestRuleTemplatesAreValid(t *testing.T) {
	for _, r := range Rules() {
		if err := engine.CheckTemplate(r.TitleTemplate); err != nil {
			t.Errorf("%s title: %v", r.ID, err)
		}
		if err := engine.CheckTemplate(r.FixPromptTemplate); err != nil {
			t.Errorf("%s fix: %v", r.ID, err)
		}
	}
}
