package query

import (
	"context"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
)

// tideCorpus is an invented tide-table app's decisions as the store returns them: one superseded decision written up
// at length, two accepted decisions that turned options down or put them off, and the ideas the options also gave.
func tideCorpus() store.PriorCorpus {
	long := strings.Repeat("Skippers check the tide on a phone in bright sunlight before they leave the marina, "+
		"so contrast and type size matter more than detail. ", 12)
	return store.PriorCorpus{
		Decisions: []store.DecisionRecord{{
			Key: "adr:0001", Title: "Ship the tide chart before the rest of the plan", Status: store.DecisionSuperseded,
			Context: long, Decision: "We ship the tide chart first and build ingest and alerts after it.",
			SourcePath: "docs/decisions/0001.md",
		}},
		Weighed: []store.DecisionRecord{
			{
				Key: "adr:0002", Title: "Keep readings in SQLite", Status: store.DecisionAccepted, SourcePath: "docs/decisions/0002.md",
				Options: []store.DecisionOption{
					{Title: "SQLite", Outcome: store.OptionChosen, Reason: "one file next to the app"},
					{Title: "PostgreSQL, with TimescaleDB", Outcome: store.OptionRejected, Reason: "a server to run, patch and back up"},
					{Title: "Dagster", Outcome: store.OptionDeferred, Reason: "until ingest has more than one step"},
					{Title: "Data store", Outcome: store.OptionRejected, Reason: "too vague"},
				},
			},
			{
				Key: "adr:0003", Title: "Run ingest from cron", Status: store.DecisionAccepted, SourcePath: "docs/decisions/0003.md",
				Options: []store.DecisionOption{
					{Title: "Cron", Outcome: store.OptionChosen, Reason: "already on every server"},
					{Title: "Dagster", Outcome: store.OptionDeferred, Reason: "until there is more than one daily job"},
				},
			},
		},
		Ideas: []store.IdeaRecord{
			{Key: "idea:dagster", Title: "Dagster", Status: store.IdeaDeferred, WhyNot: "until ingest has more than one step", RelatedDecision: "adr:0002"},
			{Key: "idea:postgresql-with-timescaledb", Title: "PostgreSQL, with TimescaleDB", Status: store.IdeaRejected, RelatedDecision: "adr:0002"},
			{Key: "idea:fathoms", Title: "Fathoms as a unit", Status: store.IdeaDeferred, WhyNot: "no reader asked"},
			{Key: "idea:moon", Title: "Moon phase in the answer", Status: store.IdeaDeferred, WhyNot: "not needed yet"},
			{Key: "idea:rust", Title: "Rust for the hot loop", Status: store.IdeaDeferred, WhyNot: "only when measured"},
			{Key: "idea:widget", Title: "Home screen widget", Status: store.IdeaAbandoned, WhyNot: "the web page is enough"},
			{Key: "idea:sms", Title: "Text message alerts", Status: store.IdeaRejected, WhyNot: "costs per message"},
			{Key: "idea:print", Title: "Printed tide cards", Status: store.IdeaAbandoned, WhyNot: "the office stopped printing"},
		},
	}
}

func checkTide(t *testing.T, text string) []PriorMatch {
	t.Helper()
	got, err := checkPrior(context.Background(), fakeDecisions{c: tideCorpus()}, store.SnapshotKey{}, text, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestCheckPriorReachesOptionsOfStandingDecisions: a rejected or deferred option of an accepted decision is a prior
// decision, reached by its name even when the proposal says more than the name.
func TestCheckPriorReachesOptionsOfStandingDecisions(t *testing.T) {
	got := checkTide(t, "Use PostgreSQL as the database")
	if len(got) != 1 {
		t.Fatalf("got %+v, want the rejected PostgreSQL option alone", got)
	}
	m := got[0]
	if m.Kind != "option" || m.Key != "adr:0002" || m.Status != "rejected" || m.Title != "PostgreSQL, with TimescaleDB" ||
		m.Reasoning != "a server to run, patch and back up" || m.Tripwire != "postgresql" || len(m.Alternatives) != 4 ||
		len(m.Sources) != 1 || m.Sources[0].Path != "docs/decisions/0002.md" {
		t.Errorf("match = %+v", m)
	}

	got = checkTide(t, "Store the tide tables in PostgreSQL and orchestrate the pipeline with Dagster postgresql dagster")
	var titles []string
	for _, m := range got {
		if m.Kind != "option" {
			t.Errorf("an idea that repeats an option, or a decision, was listed: %+v", m)
		}
		titles = append(titles, m.Key+" "+m.Title)
	}
	if len(got) != 3 || !strings.Contains(strings.Join(titles, "|"), "PostgreSQL") || !strings.Contains(strings.Join(titles, "|"), "Dagster") {
		t.Fatalf("got %v, want PostgreSQL listed beside the Dagster options", titles)
	}
}

// TestCheckPriorSupersededDecisionByTitle: a superseded decision is found by its title however long its write-up is.
func TestCheckPriorSupersededDecisionByTitle(t *testing.T) {
	got := checkTide(t, "Ship the tide chart first before the rest of the plan")
	if len(got) == 0 || got[0].Kind != "decision" || got[0].Key != "adr:0001" || got[0].Status != "superseded" {
		t.Fatalf("got %+v, want the superseded decision", got)
	}
}

// TestCheckPriorEverydayWordsFindNothing: a proposal nothing was decided against, or one that shares only everyday
// words with an option ("Data store"), finds nothing.
func TestCheckPriorEverydayWordsFindNothing(t *testing.T) {
	for _, p := range []string{
		"Render the sea surface temperature layer with a perceptually uniform colour ramp",
		"Use the data in the store to draw the chart",
		"Run the ingest step once a day",
	} {
		if got := checkTide(t, p); len(got) != 0 {
			t.Errorf("%q matched %+v", p, got)
		}
	}
}
