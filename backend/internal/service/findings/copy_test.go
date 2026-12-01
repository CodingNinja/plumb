package findings

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/topics"
	"plumb.app/backend/internal/indexer/derive"
)

// jargon are the words a reader who has never seen Plumb cannot decode (design/copy/finding-cards.md); none may
// appear in a title or a summary template. The fix prompt is for an AI agent and may use them.
var jargon = []string{"orphan", "island", "provenance", "drift", "reference", "fingerprint", "heuristic", "ledger"}

// needsCopy are the rules that landed without a summary. Each needs its title, summary and done line written to
// design/copy/finding-cards.md. A rule listed here is only checked for the opposite: once it has a SummaryTemplate it
// must leave this list. The M5 rules were all written (b2-03), so the list is empty and every new rule is held to the
// standard from its first commit; add a rule here only when its copy is genuinely pending.
var needsCopy = map[string]bool{}

// TestRuleCopyFollowsStandard holds every registered finding rule to the copy standard: a summary exists, differs
// from the title, ends with the "done" line on its own line, and neither text uses jargon.
func TestRuleCopyFollowsStandard(t *testing.T) {
	rules := derive.FindingRules()
	for _, extra := range topics.Rules() { // registered by the topics engine's own package, not always imported here
		if !slices.ContainsFunc(rules, func(r engine.Rule) bool { return r.ID == extra.ID }) {
			rules = append(rules, extra)
		}
	}
	if len(rules) == 0 {
		t.Fatal("no finding rules are registered")
	}
	for i := range rules {
		r := &rules[i]
		t.Run(r.ID.String(), func(t *testing.T) {
			if needsCopy[r.ID.String()] {
				if r.SummaryTemplate != "" {
					t.Errorf("%s has a SummaryTemplate: remove it from needsCopy in copy_test.go", r.ID)
				}
				return
			}
			if r.SummaryTemplate == "" {
				t.Fatalf("%s has no SummaryTemplate: every rule writes its card body (design/copy/finding-cards.md)", r.ID)
			}
			if r.SummaryTemplate == r.TitleTemplate || strings.HasPrefix(r.SummaryTemplate, r.TitleTemplate) {
				t.Errorf("%s: the summary repeats the title %q", r.ID, r.TitleTemplate)
			}
			_, done, ok := strings.Cut(r.SummaryTemplate, "\n")
			if !ok || strings.TrimSpace(done) == "" {
				t.Errorf("%s: the summary needs a \"done\" line after a newline", r.ID)
			}
			for _, w := range jargon {
				for what, text := range map[string]string{"title": r.TitleTemplate, "summary": r.SummaryTemplate} {
					if strings.Contains(strings.ToLower(text), w) {
						t.Errorf("%s: the %s uses %q, which a new reader cannot decode", r.ID, what, w)
					}
				}
			}
			if err := engine.ValidateRules([]engine.Rule{*r}); err != nil {
				t.Errorf("%s: %v", r.ID, err)
			}
		})
	}
}
