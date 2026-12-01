package repos_test

import (
	"slices"
	"testing"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/findings"
	"plumb.app/backend/internal/service/kit"
)

// The sidebar's Agents badge is the Agents page's "needs a look" count: confirmed problems in the instructions and
// agent categories, with a turned-off check left out. It is read back through findings.list, the op the page uses.
func TestSidebarAgentsBadgeMatchesTheAgentsPage(t *testing.T) {
	var extra []kit.Contribution
	for _, f := range findings.Contributions() {
		extra = append(extra, f())
	}
	h := newHarness(t, extra...)
	page := func() int64 {
		t.Helper()
		var res gen.FindingsListResult
		scope := map[string]any{"repo_id": h.id(), "kind": "default"}
		if err := h.call(gen.MethodFindingsList, map[string]any{"scope": scope, "states": []string{"confirmed"}, "limit": 200}, &res); err != nil {
			t.Fatal(err)
		}
		var n int64
		for i := range res.Findings {
			if c := res.Findings[i].Category; c == gen.FindingCategoryInstructions || c == gen.FindingCategoryAgent {
				n++
			}
		}
		return n
	}
	badge := func() gen.SidebarCounts {
		t.Helper()
		return h.summary("default").Counts
	}
	c := badge()
	if slices.Contains(c.NotComputed, "agent_context") {
		t.Fatalf("agent_context is still named not computed: %v", c.NotComputed)
	}
	want := page()
	t.Logf("confirmed agent problems: %d", want)
	if c.AgentContext != want {
		t.Errorf("sidebar badge %d, Agents page %d", c.AgentContext, want)
	}
	// Turning every check off drops the badge to what the page still shows (Critical and High are never hidden).
	var all []string
	for _, r := range derive.FindingRules() {
		all = append(all, r.ID.Name())
	}
	if _, err := h.env.Daemon.UpdateSettings(t.Context(), cs.ScopeService, "", []cs.Change{{Key: cs.ChecksOff, Value: all}}, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := badge().AgentContext, page(); got != want {
		t.Errorf("with checks off: sidebar badge %d, Agents page %d", got, want)
	}
}
