package query

import (
	"testing"

	"plumb.app/backend/internal/engines/ledgerview"
)

func TestRefutedMatches(t *testing.T) {
	rows := []ledgerview.Refutation{
		{ID: "r1", SubjectText: "our binnacle", PredicateText: "is", ObjectText: "S12X", Reason: "not identity evidence", At: 5, ActorKind: ledgerview.Human},
		{ID: "r2", SubjectText: "our helm", PredicateText: "is", ObjectText: "S12X", Reason: "revoked", At: 5, RevokedAt: 8, ActorKind: ledgerview.Human},
	}
	got := refutedMatches("This image targets Y, but your binnacle is S12X.\nOur helm is S12X.", rows, 10)
	if len(got) != 1 || got[0].By != "human" || got[0].Guidance != RefutedGuidance || got[0].Reason != "not identity evidence" {
		t.Fatalf("matches = %+v", got)
	}
	if got := refutedMatches("Our binnacle is fine.", rows, 10); len(got) != 0 {
		t.Fatalf("unrelated text matched: %+v", got)
	}
}
