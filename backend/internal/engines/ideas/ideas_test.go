package ideas

import (
	"testing"
	"time"

	"plumb.app/backend/internal/markdown/doc"
)

const investigation = `# Investigation: live updates

## Findings

- Readings arrive every second.

## Alternatives considered

- Polling: chosen. The dashboard asks the API every five seconds.
- Subscriptions: deferred. Revisit once the BLE link supports notification batching.
- Hybrid of polling and push: rejected. Two code paths for one feed, with no gain at this rate.

## Decision

We chose polling.
`

func secs() []doc.Section {
	return []doc.Section{
		{Ordinal: 0, Level: 1, Heading: "Investigation: live updates", Anchor: "investigation", Range: doc.SourceRange{StartLine: 1, EndLine: 14}, HeadingRange: doc.SourceRange{StartLine: 1, EndLine: 1}},
		{Ordinal: 1, Level: 2, Heading: "Findings", Anchor: "findings", Range: doc.SourceRange{StartLine: 3, EndLine: 6}, HeadingRange: doc.SourceRange{StartLine: 3, EndLine: 3}},
		{Ordinal: 2, Level: 2, Heading: "Alternatives considered", Anchor: "alternatives-considered", Range: doc.SourceRange{StartLine: 7, EndLine: 12}, HeadingRange: doc.SourceRange{StartLine: 7, EndLine: 7}},
		{Ordinal: 3, Level: 2, Heading: "Decision", Anchor: "decision", Range: doc.SourceRange{StartLine: 13, EndLine: 16}, HeadingRange: doc.SourceRange{StartLine: 13, EndLine: 13}},
	}
}

func byTitle(is []Idea, t string) *Idea {
	for i := range is {
		if is[i].Title == t {
			return &is[i]
		}
	}
	return nil
}

func TestAlternativesSection(t *testing.T) {
	d := &Doc{Path: "docs/inv.md", Text: investigation, Sections: secs()}
	got := Derive(d, time.Time{})
	if len(got) != 2 {
		t.Fatalf("got %d ideas, want 2 (the chosen option is no idea): %+v", len(got), got)
	}
	s := byTitle(got, "Subscriptions")
	if s == nil || s.Status != Deferred || s.RevisitCondition != "the BLE link supports notification batching" || s.Line != 10 || s.Basis != "inferred" {
		t.Errorf("subscriptions: %+v", s)
	}
	h := byTitle(got, "Hybrid of polling and push")
	if h == nil || h.Status != Rejected || h.WhyNot == "" || h.Anchor != "alternatives-considered" {
		t.Errorf("hybrid: %+v", h)
	}
}

func TestMADROptionsMerge(t *testing.T) {
	d := &Doc{Text: investigation, Sections: secs(), Options: []Option{
		{DecisionKey: "adr:1", Title: "Polling", Outcome: "chosen"},
		{DecisionKey: "adr:1", Title: "Hybrid of polling and push", Outcome: "rejected", Reason: "x"},
		{DecisionKey: "adr:1", Title: "Long poll", Outcome: "rejected", Reason: "ties up threads", Line: 3},
	}}
	got := Derive(d, time.Time{})
	if h := byTitle(got, "Hybrid of polling and push"); h == nil || h.RelatedDecisionKey != "adr:1" {
		t.Errorf("merge: %+v", h)
	}
	if l := byTitle(got, "Long poll"); l == nil || l.Extractor != ExtractorMADR || l.Basis != "observed" || l.WhyNot != "ties up threads" {
		t.Errorf("madr: %+v", l)
	}
	if len(got) != 3 {
		t.Errorf("got %d ideas, want 3", len(got))
	}
}

func TestCompletedPlanTasks(t *testing.T) {
	text := "# Plan\n\n- [x] done\n- [ ] never done\n\n```\n- [ ] in code\n```\n"
	d := &Doc{Text: text, Lifecycle: "completed"}
	got := Derive(d, time.Time{})
	if len(got) != 1 || got[0].Status != Abandoned || got[0].Title != "never done" || got[0].Line != 4 {
		t.Errorf("got %+v", got)
	}
	d.Lifecycle = "active"
	if got := Derive(d, time.Time{}); len(got) != 0 {
		t.Errorf("active plan: %+v", got)
	}
}

func TestAbandonedRule(t *testing.T) {
	tip := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	mk := func(last time.Time, linked bool) Status {
		d := &Doc{Text: investigation, Sections: secs(), LastChange: last, Linked: linked}
		return byTitle(Derive(d, tip), "Subscriptions").Status
	}
	if s := mk(tip.AddDate(0, 0, -91), false); s != Abandoned {
		t.Errorf("old, unlinked: %s", s)
	}
	if s := mk(tip.AddDate(0, 0, -91), true); s != Deferred {
		t.Errorf("linked: %s", s)
	}
	if s := mk(tip.AddDate(0, 0, -89), false); s != Deferred {
		t.Errorf("recent: %s", s)
	}
	d := &Doc{Text: investigation, Sections: secs(), LastChange: tip.AddDate(-1, 0, 0)}
	if h := byTitle(Derive(d, tip), "Hybrid of polling and push"); h.Status != Rejected {
		t.Errorf("a rejected idea stays rejected: %s", h.Status)
	}
}

func TestExtractedPassThroughAndHeadingStatus(t *testing.T) {
	text := "## Open questions\n\n- Should we shard the index?\n\n## Out of scope\n\n- Windows support\n"
	s := []doc.Section{
		{Level: 2, Heading: "Open questions", Anchor: "open-questions", Range: doc.SourceRange{StartLine: 1, EndLine: 4}, HeadingRange: doc.SourceRange{StartLine: 1, EndLine: 1}},
		{Level: 2, Heading: "Out of scope", Anchor: "out-of-scope", Range: doc.SourceRange{StartLine: 5, EndLine: 7}, HeadingRange: doc.SourceRange{StartLine: 5, EndLine: 5}},
	}
	d := &Doc{Text: text, Sections: s, Extracted: []Idea{{Key: "todo:x#a", Title: "a", Status: Deferred, Line: 9}}}
	got := Derive(d, time.Time{})
	if byTitle(got, "Should we shard the index?").Status != OpenQuestion || byTitle(got, "Windows support").Status != Rejected || byTitle(got, "a") == nil {
		t.Errorf("got %+v", got)
	}
}
