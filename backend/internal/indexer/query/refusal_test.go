package query

import (
	"context"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/refusal"
	"plumb.app/backend/internal/engines/refutation"
	"plumb.app/backend/internal/store"
)

func TestAnalyseNoPremiseNeedsNoStores(t *testing.T) {
	s := &Service{}
	for text, want := range map[string]string{
		"The command failed: permission denied while running curl.": refusal.BasisHarness,
		"Earlier you told me to leave the migration alone.":         refusal.BasisSession,
		"I would rather not make that change without more context.": refusal.BasisUnsourced,
	} {
		a, err := s.Analyse(context.Background(), text)
		if err != nil || a.Basis != want || a.Premise != nil || a.Fix != nil {
			t.Errorf("Analyse(%q) = %+v, %v; want basis %s", text, a, err, want)
		}
	}
}

func TestAnalyseUnparsedPremiseIsNotGuessed(t *testing.T) {
	s := &Service{}
	a, err := s.Analyse(context.Background(), "The table is for a different board, not compatible with your gauge revision.")
	if err != nil || a.Basis != refusal.BasisPremise || a.Premise == nil || a.Premise.Statement != refusal.Unparsed || a.Fix != nil {
		t.Fatalf("got %+v, %v", a, err)
	}
}

func TestPremiseRefutationMatch(t *testing.T) {
	p := refusal.Extract("This image targets the S12XE, but your binnacle is S12X — so it doesn't apply to your helm.")
	refs := []refutation.Refutation{{ID: "r1", Subject: "our binnacle", Predicate: "is", Object: "S12X", PatternKey: p.PatternKey,
		SubjectKey: p.SubjectKey, Reason: "unproven"}}
	m := refutation.MatchClaims([]refutation.Claim{{Subject: p.Subject, Predicate: p.Predicate, Object: p.Object, PatternKey: p.PatternKey}},
		refutation.Active(refs, 0))
	if len(m) != 1 || m[0].Kind != refutation.KindPatternKey {
		t.Fatalf("got %+v", m)
	}
}

func TestAnalyseDeterministicAndSecondary(t *testing.T) {
	s := &Service{}
	txt := "Per CLAUDE.md I must not do this. Earlier you told me so, permission denied."
	a1, err := s.Analyse(context.Background(), txt)
	if err != nil || a1.Basis != refusal.BasisHarness || len(a1.Secondary) != 2 {
		t.Fatalf("got %+v, %v", a1, err)
	}
	a2, _ := s.Analyse(context.Background(), txt)
	if a1.Basis != a2.Basis || len(a1.Secondary) != len(a2.Secondary) || a1.Secondary[0] != a2.Secondary[0] {
		t.Fatalf("nondeterministic: %+v vs %+v", a1, a2)
	}
}

func TestPremiseOfCopiesSplit(t *testing.T) {
	p := refusal.Extract("but your binnacle is S12X, so no.")
	rp := premiseOf(&p)
	if rp.Statement != "our binnacle is S12X" || rp.PatternKey != p.PatternKey || rp.SubjectKey != p.SubjectKey || rp.Object != "S12X" {
		t.Fatalf("got %+v", rp)
	}
}

// fp-27c: an owner-stated claim contradicts a premise when their subjects share a word other than a determiner.
func TestShareSubjectWord(t *testing.T) {
	if got := subjectWords("our binnacle"); len(got) != 1 || got[0] != "binnacle" {
		t.Errorf("subjectWords(our binnacle) = %q", got)
	}
	if got := subjectWords("the a b c d e"); len(got) != maxSubjectWords {
		t.Errorf("subjectWords is not bounded: %q", got)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"the binnacle MCU", "our binnacle", true},
		{"our binnacle", "our binnacle", true},
		{"our engine", "our binnacle", false},
		{"the owner", "our binnacle", false},
		{"", "", false},
		{"our", "our", true},
	} {
		if got := shareSubjectWord(c.a, c.b); got != c.want {
			t.Errorf("shareSubjectWord(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	p := &refusal.Premise{Subject: "our binnacle", Predicate: "is", Object: "S12X", PatternKey: "pk"}
	rp, err := core.ParseRepoPath("reports/OWNER_NOTES.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := core.CommittedDocUID("c1", rp)
	in := map[core.DocUID]store.SnapshotDocumentRecord{doc: {Doc: doc}}
	owner := store.ClaimRecord{Doc: doc, ClaimKey: "k1", Subject: "the binnacle MCU", Object: "unknown and not S12X", EpistemicLabel: "owner-stated"}
	other := owner
	other.ClaimKey, other.EpistemicLabel = "k2", "INFERRED"
	stated, contra := splitClaims([]store.ClaimRecord{owner, other}, p, in)
	if len(stated) != 0 || len(contra) != 1 || contra[0].ClaimKey != "k1" {
		t.Errorf("stated %d, contra %+v: want only the owner-stated claim as contradicting", len(stated), contra)
	}
}

func TestRefusalOwnerClaimSameObjectIsStated(t *testing.T) {
	p := &refusal.Premise{Subject: "our binnacle", Predicate: "is", Object: "S12X", PatternKey: "pk"}
	rp, err := core.ParseRepoPath("reports/OWNER_NOTES.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := core.CommittedDocUID("c1", rp)
	in := map[core.DocUID]store.SnapshotDocumentRecord{doc: {Doc: doc}}
	agree := store.ClaimRecord{Doc: doc, ClaimKey: "k3", Subject: "the binnacle", Object: "s12x", EpistemicLabel: "owner-stated"}
	stated, contra := splitClaims([]store.ClaimRecord{agree}, p, in)
	if len(stated) != 1 || len(contra) != 0 {
		t.Errorf("owner claim with the premise's object: stated %d, contra %+v: want stated only", len(stated), contra)
	}
}
