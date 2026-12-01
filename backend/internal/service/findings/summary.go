package findings

import (
	"context"
	"slices"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// counter is the kit.SummaryCounter of the finding and needs-you counts. It reaches the ledger through the runtime
// the catalogue binds it to.
type counter struct {
	kit.Provider
	rt kit.Runtime
}

// Bind implements kit.Binder.
func (c *counter) Bind(cat *kit.Catalogue) { c.rt = cat.Runtime() }

// CountSummary fills the sidebar's Today and Findings counts (Findings is the open total; FindingsPossible the
// suspected part of it, the rest need a look): the findings the user still has to judge (effective
// state confirmed or suspected, suppressed ones left out) in the scope's snapshot, the NEEDS YOU items, and the
// Agents badge (confirmed problems in the instructions and agent categories).
func (c *counter) CountSummary(ctx context.Context, r kit.Repo, snap store.Snapshot, s *gen.ReposSummary) error { //nolint:gocritic // hugeParam: kit.SummaryCounter passes the snapshot by value.
	fr, err := findingReader(r)
	if err != nil {
		return err
	}
	v, err := loadView(ctx, c.rt, r, fr, snap.Key)
	if err != nil {
		return err
	}
	var t tally
	if err := eachFinding(ctx, fr, snap.Key, store.FindingFilter{}, func(rec *store.FindingRecord) error {
		t.add(rec, v.effectiveOf(rec).State)
		return nil
	}); err != nil {
		return err
	}
	needs, _, err := needsYou(ctx, c.rt, r)
	if err != nil {
		return err
	}
	s.Counts.Findings, s.Counts.FindingsPossible, s.Counts.Today, s.Counts.AgentContext = t.open, t.possible, needs, t.agent
	// A snapshot whose findings or Today engines did not run has unknown counts, not 0 (b2-36): they stay not computed.
	inc := incompleteOf(r, &snap)
	keep := map[string]bool{"findings": slices.Contains(inc, "findings"), "today": slices.Contains(inc, "attention")}
	keep["agent_context"], keep["findings_possible"] = keep["findings"], keep["findings"]
	s.Counts.NotComputed = slices.DeleteFunc(s.Counts.NotComputed, func(n string) bool {
		return (n == "today" || n == "findings" || n == "findings_possible" || n == "agent_context") && !keep[n]
	})
	return nil
}

// tally is the sidebar's finding counts over one snapshot, from each finding's effective state (so a check turned off
// in Settings, a resolved, dismissed or suppressed finding adds to none of them).
type tally struct {
	open     int64 // confirmed + suspected: Counts.Findings, unchanged in meaning
	possible int64 // the suspected ones among them: Counts.FindingsPossible, so the sidebar says "N need a look · M possible"
	agent    int64 // confirmed problems in the instructions and agent categories: Counts.AgentContext
}

func (t *tally) add(rec *store.FindingRecord, state gen.FindingState) {
	if open(state) {
		t.open++
	}
	if state == gen.FindingStateSuspected {
		t.possible++
	}
	if agentProblem(rec, state) {
		t.agent++
	}
}

// agentProblem reports whether a finding is one the Agents page says "needs a look" on: a finding Plumb checked
// directly (state confirmed; suspected ones are only "possible" there and settled ones are neither) in the
// instructions or agent categories. The effective state already leaves out a check turned off in Settings, so the
// sidebar badge and the page's count are one number.
func agentProblem(rec *store.FindingRecord, state gen.FindingState) bool {
	return state == gen.FindingStateConfirmed && (rec.Category == engine.CategoryInstructions || rec.Category == engine.CategoryAgent)
}

// CountRow fills the repository row's needs-you count, its top item and, unless the runtime already knows better
// (paused, lost access), its health.
func (c *counter) CountRow(ctx context.Context, r kit.Repo, row *gen.RepoRow) error {
	needs, top, err := needsYou(ctx, c.rt, r)
	if err != nil {
		return err
	}
	row.NeedsYouCount, row.TopItem = needs, top
	row.NotComputed = slices.DeleteFunc(row.NotComputed, func(n string) bool { return n == "needs_you_count" })
	if row.Health == gen.RepoHealthUnknown {
		row.Health = gen.RepoHealthCalm
		if needs > 0 {
			row.Health = gen.RepoHealthNeedsYou
		}
	}
	return nil
}

// needsYou counts the repository's NEEDS YOU items and names the first (the highest priority).
func needsYou(ctx context.Context, rt kit.Runtime, r kit.Repo) (int64, *gen.TodayItemRef, error) {
	q, err := queueOf(ctx, rt, r)
	if err != nil {
		return 0, nil, err
	}
	var n int64
	var top *gen.TodayItemRef
	for i := range q {
		if q[i].section != gen.TodaySectionNeedsYou {
			continue
		}
		if n == 0 {
			top = &gen.TodayItemRef{ItemID: q[i].item.ItemID, Kind: q[i].item.Kind, Title: q[i].item.Title}
		}
		n++
	}
	return n, top, nil
}
