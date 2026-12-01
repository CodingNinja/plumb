package shell

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// The sidebar's Agents badge counts the Agents page's "needs a look": confirmed findings in the instructions and agent
// categories, not the number of instruction files, and not the ones of a turned-off check (the real service's rule).
func TestAgentsBadgeCountsConfirmedAgentProblems(t *testing.T) {
	r := newRig(t, &host.Config{})
	badge := func(repoID string) int64 {
		t.Helper()
		var sum gen.ReposSummary
		r.must(gen.MethodReposSummary, map[string]any{"scope": map[string]any{"repo_id": repoID, "kind": "default"}}, &sum)
		return sum.Counts.AgentContext
	}
	// What the Agents page lists as "needs a look", straight from the findings list.
	page := func(repoID string) (n int64) {
		t.Helper()
		var res gen.FindingsListResult
		r.must(gen.MethodFindingsList, map[string]any{
			"scope": map[string]any{"repo_id": repoID, "kind": "default"}, "states": []string{"confirmed"}, "limit": 200,
		}, &res)
		for i := range res.Findings {
			if c := res.Findings[i].Category; c == gen.FindingCategoryInstructions || c == gen.FindingCategoryAgent {
				n++
			}
		}
		return n
	}
	seen := false
	for i := range r.w.Repos {
		id := r.w.Repos[i].ID
		if got, want := badge(id), page(id); got != want {
			t.Errorf("%s: sidebar Agents badge %d, Agents page %d", r.w.Repos[i].Name, got, want)
		} else if got > 0 {
			seen = true
		}
	}
	if !seen {
		t.Log("no demo repository has a confirmed agent problem, so the badge is 0 everywhere")
	}
	// Turn every check off: nothing is left, on the page and on the badge.
	names := []string{}
	have := map[string]bool{}
	for j := range r.w.Findings {
		id, _ := ruleParts(r.w.Findings[j].Rule)
		if !have[id] {
			have[id] = true
			names = append(names, id)
		}
	}
	r.write(gen.MethodSettingsUpdate, map[string]any{
		"scope": "service", "changes": []map[string]any{{"key": "checks.off", "value": map[string]any{"kind": "string_list", "strings": names}}},
	}, &gen.SettingsUpdateResult{})
	for i := range r.w.Repos {
		id := r.w.Repos[i].ID
		if got, want := badge(id), page(id); got != want {
			t.Errorf("%s, checks off: sidebar Agents badge %d, Agents page %d", r.w.Repos[i].Name, got, want)
		}
		// The user decides: with every check off, the badge and the page are both empty, whatever the severity.
		if got := badge(id); got != 0 {
			t.Errorf("%s, every check off: sidebar Agents badge %d, want 0", r.w.Repos[i].Name, got)
		}
	}
}
