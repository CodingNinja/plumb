package cli

import (
	"bytes"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// A decision-watch finding is about a decision, which has no document of its own to name; the words are in another
// file. Its row in check names that file and line, and the decision it trips is named in the text.
func TestCheckDecisionWatchRowNamesWhereTheWordsAre(t *testing.T) {
	row := gen.FindingRow{
		FindingID: "w", RuleID: "decision.tripwire_hit@1", Severity: gen.SeverityInfo,
		Title:             "setup.md matches ioredis, which decision adr:0012 rejected or deferred",
		StrongestEvidence: gen.EvidenceLine{Evidence: []gen.EvidenceRef{{Path: "docs/setup.md", LineStart: 3}}},
	}
	var out bytes.Buffer
	a := &app{Env: &Env{Out: &out, Err: &out}}
	if err := a.writeFindings("text", &gen.RepoRow{Name: "r"}, []gen.FindingRow{row}, 0, "high", indexAge{}); err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(out.String(), "\n")
	if want := "info     docs/setup.md:3  setup.md matches ioredis, which decision adr:0012"; !strings.HasPrefix(first, want) {
		t.Errorf("row %q, want it to start %q", first, want)
	}
}
