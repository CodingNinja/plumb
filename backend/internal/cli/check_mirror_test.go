package cli

import (
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

func conflictRow(id, path string, line int64, otherPath string, otherLine int64) gen.FindingRow {
	return gen.FindingRow{
		FindingID: id, RuleID: "consistency.claim_value_conflict@1", Title: path + " disagrees", Subject: &gen.DocRef{Path: path}, Line: line,
		StrongestEvidence: gen.EvidenceLine{Evidence: []gen.EvidenceRef{{Path: path, LineStart: line}, {Path: otherPath, LineStart: otherLine}}},
	}
}

// One disagreement between two documents is one row in check, however many documents report it.
func TestCheckListsADisagreementOnce(t *testing.T) {
	rows := []gen.FindingRow{
		conflictRow("a", "docs/spec.md", 10, "contracts/README.md", 4),
		conflictRow("b", "contracts/README.md", 4, "docs/spec.md", 10), // the same disagreement, from the other side
		conflictRow("c", "docs/spec.md", 20, "contracts/README.md", 9), // another disagreement between the same files
		{FindingID: "d", RuleID: "orphan.no_inbound@1", Title: "x isn't linked", Subject: &gen.DocRef{Path: "docs/x.md"}},
		{FindingID: "e", RuleID: "orphan.no_inbound@1", Title: "y isn't linked", Subject: &gen.DocRef{Path: "docs/y.md"}},
	}
	got, mirrors := collapseMirrors(rows)
	var ids []string
	for _, f := range got {
		ids = append(ids, f.FindingID)
	}
	if len(got) != 4 || ids[0] != "a" || ids[1] != "c" || ids[2] != "d" || ids[3] != "e" {
		t.Fatalf("kept %v, want a, c, d, e", ids)
	}
	if len(mirrors["a"]) != 1 || mirrors["a"][0] != "b" {
		t.Errorf("mirrors = %v, want a -> b", mirrors)
	}
	if want := "docs/spec.md disagrees (also reported on contracts/README.md)"; got[0].Title != want {
		t.Errorf("title %q, want %q", got[0].Title, want)
	}
}
