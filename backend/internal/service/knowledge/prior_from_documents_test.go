package knowledge_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// tideDecisions is an invented tide-table app that keeps its decisions only as ADR files: nothing was registered
// through Plumb's write tools. The first decision was replaced by a later one and is written up at length; the two
// others stand (accepted) and turned options down or put them off, written as "Name. Rejected: why." bullets.
var tideDecisions = map[string]string{
	"docs/decisions/0001-ship-the-tide-chart-before-the-rest.md": "---\nstatus: superseded\n---\n\n" +
		"# 1. Ship the tide chart before the rest of the plan\n\n" +
		"Superseded on 2026-10-20 by [ADR-0003](0003-run-ingest-from-cron.md).\n\n" +
		"## Context and Problem Statement\n\n" +
		"The harbour master wants something to look at early, and our earliest users are skippers who check the " +
		"water level as they leave the marina. A drawing of high and low water is the part of the app they would " +
		"open every morning, so making it early gives us feedback on the units, the colours and the way the next " +
		"turns of the water are shown. Downloads from the national service, alarms for spring tides and the small " +
		"web page for the harbour office can wait until the drawing is right, because none of them is useful " +
		"without something to show.\n\n" +
		"## Decision Drivers\n\n" +
		"- Skippers read the screen on a phone in bright sunlight, so contrast and type size matter more than detail.\n" +
		"- The harbour office has one laptop and no one to look after a server.\n" +
		"- Predictions are published a year ahead, so a hand-made sample is enough to draw from.\n" +
		"- Volunteers do the work in the evenings, so each piece has to be small enough to finish in a week.\n" +
		"- Skippers already use paper cards from the chandlery and will only switch for something clearer.\n\n" +
		"## Decision Outcome\n\n" +
		"The drawing comes out on day one, made from a sample prediction file; downloads and alarms follow. " +
		"We will look at the order again once skippers have used it for a month.\n",
	"docs/decisions/0002-keep-readings-in-sqlite.md": "---\nstatus: accepted\n---\n\n" +
		"# 2. Keep readings in SQLite\n\n" +
		"## Context and Problem Statement\n\nWhich database keeps a year of predictions per harbour and reads them back fast?\n\n" +
		"## Considered Options\n\n" +
		"- SQLite. Chosen: one file next to the app, nothing to run.\n" +
		"- PostgreSQL, with TimescaleDB. Rejected: a server to run, patch and back up for one table.\n" +
		"- Dagster. Deferred: until ingest has more than one step.\n\n" +
		"## Decision Outcome\n\nChosen option: SQLite, because one file holds a year of tides.\n",
	"docs/decisions/0003-run-ingest-from-cron.md": "---\nstatus: accepted\n---\n\n" +
		"# 3. Run ingest from cron\n\n" +
		"## Context and Problem Statement\n\nPredictions change once a day, so ingest runs on a timer.\n\n" +
		"## Considered Options\n\n" +
		"- Cron. Chosen: already on every server.\n" +
		"- Dagster. Deferred: until there is more than one daily job.\n" +
		"- A long-running worker. Rejected: one more process to watch.\n" +
		"- Systemd timers. Deferred: only some servers have them.\n" +
		"- A hosted scheduler. Rejected: costs money every month.\n" +
		"- Manual downloads. Rejected: someone forgets.\n\n" +
		"## Decision Outcome\n\nChosen option: cron, because a daily job needs nothing more.\n",
	"README.md": "# Tidewatch\n\nNext high and low tides for a harbour.\n",
}

// oneDecisionElsewhere is a repository with a single decision file outside any ADR folder and without a number.
var oneDecisionElsewhere = map[string]string{
	"decisions/where-the-tides-live.md": "# Where the tides live\n\nStatus: Accepted\n\n" +
		"## Context\n\nThe tide tables need one home that the app reads at start-up.\n\n" +
		"## Considered Options\n\n" +
		"- One JSON file per harbour. Chosen: easy to read and to diff.\n" +
		"- MongoDB. Rejected: a service to run for a few kilobytes of tides.\n\n" +
		"## Decision\n\nWe keep one JSON file per harbour.\n",
	"README.md": "# Tides\n\nA small tide app.\n",
}

// TestPriorDecisionsFromDocuments: a decision that exists only in the repository's documents is a prior decision.
// check_prior_decisions reaches every rejected or deferred option of every decision record by the option's name,
// and a superseded decision by its title however long its write-up; find_decisions matches the words of options.
// A proposal nothing was decided against, or one that shares only everyday words, finds nothing.
func TestPriorDecisionsFromDocuments(t *testing.T) {
	h := newHarness(t)
	dir := h.readToolsRepoWith(tideDecisions)
	elsewhere := h.readToolsRepoWith(oneDecisionElsewhere)

	check := func(t *testing.T, repo, proposal string, deps ...string) gen.KnowledgeCheckPriorResult {
		t.Helper()
		params := map[string]any{"repo_path": repo, "proposal": proposal}
		if len(deps) > 0 {
			params["dependencies"] = deps
		}
		var r gen.KnowledgeCheckPriorResult
		if err := h.call(gen.MethodKnowledgeCheckPriorDecisions, params, &r); err != nil {
			t.Fatal(err)
		}
		if r.NoneFound != (len(r.PriorMatches) == 0) {
			t.Fatalf("none_found %v with %d matches", r.NoneFound, len(r.PriorMatches))
		}
		return r
	}
	find := func(r gen.KnowledgeCheckPriorResult, kind, status, title string) *gen.KnowledgePriorMatch {
		for i := range r.PriorMatches {
			m := &r.PriorMatches[i]
			if m.Kind == kind && m.Status == status && strings.Contains(m.Title, title) {
				return m
			}
		}
		return nil
	}

	t.Run("superseded decision by its title", func(t *testing.T) {
		r := check(t, dir, "Ship the tide chart first before the rest of the plan")
		m := find(r, "decision", "superseded", "Ship the tide chart")
		if m == nil || m.ID != "adr:0001" || m.Similarity < 0.72 {
			t.Fatalf("superseded decision not found: %+v", r.PriorMatches)
		}
	})
	t.Run("rejected option of an accepted decision", func(t *testing.T) {
		r := check(t, dir, "Use PostgreSQL as the database")
		m := find(r, "option", "rejected", "PostgreSQL")
		if m == nil {
			t.Fatalf("rejected option not found: %+v", r.PriorMatches)
		}
		if m.ID != "adr:0002" || !strings.Contains(m.OriginalReasoning, "a server to run") || m.TripwireHit != "postgresql" ||
			len(m.Sources) != 1 || m.Sources[0].Path != "docs/decisions/0002-keep-readings-in-sqlite.md" {
			t.Errorf("option match = %+v", *m)
		}
		if !slices.ContainsFunc(m.Alternatives, func(o gen.KnowledgeDecisionOption) bool { return o.Title == "SQLite" && o.Outcome == "chosen" }) {
			t.Errorf("the match does not say what was chosen instead: %+v", m.Alternatives)
		}
	})
	t.Run("options named in a longer proposal and its dependencies", func(t *testing.T) {
		r := check(t, dir, "Store the tide tables in PostgreSQL and orchestrate the pipeline with Dagster", "postgresql", "dagster")
		if find(r, "option", "rejected", "PostgreSQL") == nil || find(r, "option", "deferred", "Dagster") == nil {
			t.Fatalf("want the rejected PostgreSQL and a deferred Dagster option: %+v", r.PriorMatches)
		}
	})
	t.Run("a decision file in another folder", func(t *testing.T) {
		r := check(t, elsewhere, "Keep the tide tables in MongoDB")
		if m := find(r, "option", "rejected", "MongoDB"); m == nil || !strings.Contains(m.OriginalReasoning, "a service to run") {
			t.Fatalf("rejected option of the only decision not found: %+v", r.PriorMatches)
		}
	})
	t.Run("nothing decided against", func(t *testing.T) {
		for _, p := range []string{
			"Render the sea surface temperature layer with a perceptually uniform colour ramp",
			"Use the data store for the tables",
		} {
			if r := check(t, dir, p); !r.NoneFound {
				t.Errorf("%q matched: %+v", p, r.PriorMatches)
			}
		}
	})

	t.Run("find_decisions matches option words", func(t *testing.T) {
		var r gen.KnowledgeFindDecisionsResult
		if err := h.call(gen.MethodKnowledgeFindDecisions, map[string]any{"repo_path": dir, "query": "Dagster", "limit": 3, "omit_options": true}, &r); err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, d := range r.Decisions {
			keys = append(keys, d.Key)
			if d.Options != nil {
				t.Errorf("omit_options ignored: %+v", d)
			}
		}
		slices.Sort(keys)
		if r.Total != 2 || !slices.Equal(keys, []string{"adr:0002", "adr:0003"}) {
			t.Fatalf("find_decisions Dagster = total %d, keys %v", r.Total, keys)
		}
		if err := h.call(gen.MethodKnowledgeFindDecisions, map[string]any{"repo_path": dir, "query": "database"}, &r); err != nil {
			t.Fatal(err)
		}
		if len(r.Decisions) == 0 || r.Decisions[0].Key != "adr:0002" {
			t.Fatalf("find_decisions database = %+v", r.Decisions)
		}
		want := []gen.KnowledgeDecisionOption{
			{Title: "SQLite", Outcome: "chosen", Reason: "one file next to the app, nothing to run."},
			{Title: "PostgreSQL, with TimescaleDB", Outcome: "rejected", Reason: "a server to run, patch and back up for one table."},
			{Title: "Dagster", Outcome: "deferred", Reason: "until ingest has more than one step."},
		}
		if got := r.Decisions[0].Options; !slices.Equal(got, want) {
			t.Errorf("options = %+v, want %+v", got, want)
		}
	})
}
