package briefing

import (
	"fmt"
	"sort"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/judged"
	"plumb.app/backend/internal/intelligence/judge"
)

// Place is one spot a card points at.
type Place struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

// Card is one finding on the Briefing: one cause, with every place it shows up listed (design point 6).
type Card struct {
	Rule     string          `json:"rule"`
	Title    string          `json:"title"`
	Why      string          `json:"why,omitempty"`
	Severity engine.Severity `json:"severity"`
	State    judged.State    `json:"state"`
	Label    string          `json:"label"`
	Places   []Place         `json:"places"`
}

// cause names what the candidate is about: the thing after the last ": " in the title ("...doesn't exist:
// docs/plans/marathon-log.md"), else the title itself.
func cause(c *judge.Candidate) string {
	if i := strings.LastIndex(c.Title, ": "); i >= 0 {
		return strings.TrimSpace(c.Title[i+2:])
	}
	return c.Title
}

// Rollup turns the judged items that belong on the Briefing into cards ranked by consequence: severity as judged
// (the verdict's, else the rule's), then confirmed before unchecked, then the number of places, then the title.
// Candidates of one rule that share a cause become one card, so nine mentions of one missing file are one card
// listing nine places, not nine cards.
func Rollup(items []judge.Item) []Card {
	by := map[string]*Card{}
	var order []string
	for i := range items {
		it := &items[i]
		if !judged.OnBriefing(it.State) {
			continue
		}
		c := &it.Candidate
		key := judged.RuleName(c.Rule) + "|" + cause(c)
		card := by[key]
		if card == nil {
			sev := c.Severity
			if it.Verdict != nil && it.Verdict.Severity.Valid() {
				sev = it.Verdict.Severity
			}
			card = &Card{Rule: judged.RuleName(c.Rule), Title: c.Title, Why: it.Help, Severity: sev,
				State: it.State, Label: it.Label}
			by[key] = card
			order = append(order, key)
		}
		if it.State == judged.Confirmed {
			card.State, card.Label = it.State, it.Label
		}
		card.Places = append(card.Places, Place{Path: c.SubjectPath, Line: c.SubjectLine})
	}
	cards := make([]Card, 0, len(order))
	for _, k := range order {
		card := by[k]
		sort.Slice(card.Places, func(i, j int) bool {
			a, b := card.Places[i], card.Places[j]
			return a.Path < b.Path || (a.Path == b.Path && a.Line < b.Line)
		})
		if n := len(card.Places); n > 1 {
			card.Title = fmt.Sprintf("%s is mentioned in %d places", cause(&judge.Candidate{Title: card.Title}), n)
		}
		cards = append(cards, *card)
	}
	sort.SliceStable(cards, func(i, j int) bool {
		a, b := cards[i], cards[j]
		if c := a.Severity.Compare(b.Severity); c != 0 {
			return c > 0
		}
		if (a.State == judged.Confirmed) != (b.State == judged.Confirmed) {
			return a.State == judged.Confirmed
		}
		if len(a.Places) != len(b.Places) {
			return len(a.Places) > len(b.Places)
		}
		return a.Title < b.Title
	})
	return cards
}
