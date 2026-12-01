package capsule

import (
	"strings"
	"testing"
)

// TestRulesLeadTheConstraints (P3): the instruction-file rules that name the area come first, in file order and
// with their file and line, then the statements that name the area's files, then the rest, however much evidence
// the rest has.
func TestRulesLeadTheConstraints(t *testing.T) {
	in := &Inputs{Constraints: []Constraint{
		{Text: "A mined claim with lots of evidence.", State: "supported", EvidenceLoc: "src/a.go:3", EvidenceRows: 9, Rank: RankMined},
		{Text: "The contract names src/units.go.", Source: "contracts/units.md", Rank: RankNamed},
		{Text: "When converting units: only through src/units.go.", Source: "CLAUDE.md:7", Rule: true, Rank: RankRule},
		{Text: "When writing under data/: go through src/writers.go.", Source: "CLAUDE.md:5", Rule: true, Rank: RankRule},
	}}
	md := Build(in, 1500).Markdown
	want := []string{
		`- "When converting units: only through src/units.go." — CLAUDE.md:7 [instruction]`,
		`- "When writing under data/: go through src/writers.go." — CLAUDE.md:5 [instruction]`,
		`- "The contract names src/units.go." — contracts/units.md`,
		`- "A mined claim with lots of evidence." [supported: src/a.go:3]`,
	}
	at := -1
	for _, w := range want {
		i := strings.Index(md, w+"\n")
		if i < 0 || i < at {
			t.Fatalf("missing or out of order %q in:\n%s", w, md)
		}
		at = i
	}
}
