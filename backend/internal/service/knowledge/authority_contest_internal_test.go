package knowledge

import "testing"

// Asked about docs/decisions/0031.md, a dispute between two other documents does not make the answer "unsure"; one
// the asked document is part of still does.
func TestContestIsAboutTheAskedDocument(t *testing.T) {
	asked := "docs/decisions/0031.md"
	if got := contestAbout(asked, [2]string{"docs/decisions/0019.md", "docs/specs/contracts.md"}); got != ([2]string{}) {
		t.Errorf("a dispute between two other documents contested the answer: %v", got)
	}
	both := [2]string{asked, "docs/specs/contracts.md"}
	if got := contestAbout(asked, both); got != both {
		t.Errorf("a dispute the asked document is part of was dropped: %v", got)
	}
}
