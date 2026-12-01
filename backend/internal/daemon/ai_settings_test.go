package daemon_test

import (
	"testing"
	"time"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/protocol/gen"
)

// TestAISettingsTurnAIOff: the service's ai.enabled and a repository's ai.repo_enabled each turn AI off for the
// repository (nothing queued, availability disabled), and turning it back on queues again.
func TestAISettingsTurnAIOff(t *testing.T) {
	t.Cleanup(daemon.SetAIFeedForTest(time.Hour, nil))
	env := daemontest.OpenPlain(t)
	repoID := env.Repo.ID().String()
	r := env.Daemon.AIRouter()
	request := func() *gen.AIRequestResult {
		t.Helper()
		res, err := aiOp(t, env, gen.MethodAiRequest, map[string]any{"repo_id": repoID, "task": "doc.summarize",
			"subject": map[string]any{"kind": "doc", "id": firstDocUID(t, env)}})
		if err != nil {
			t.Fatal(err)
		}
		return res.(*gen.AIRequestResult)
	}
	set := func(scope cs.Scope, id, key string, on bool) {
		t.Helper()
		if _, err := env.Daemon.UpdateSettings(t.Context(), scope, id, []cs.Change{{Key: key, Value: on}}, ""); err != nil {
			t.Fatalf("%s=%v: %v", key, on, err)
		}
	}
	off := func(what string) {
		t.Helper()
		if got := request(); got.SkipReason != intelligence.SkipAIOff || got.JobID != "" {
			t.Fatalf("%s: ai.request %+v", what, got)
		}
		if ok, reason := r.Availability(t.Context(), repoID); ok || reason != "disabled" {
			t.Fatalf("%s: availability %v %q", what, ok, reason)
		}
	}
	set(cs.ScopeService, "", cs.AIEnabled, false)
	off("service off")
	set(cs.ScopeService, "", cs.AIEnabled, true)
	set(cs.ScopeRepo, repoID, cs.AIRepoEnabled, false)
	off("repository off")
	set(cs.ScopeRepo, repoID, cs.AIRepoEnabled, true)
	if got := request(); got.Route != gen.AIRoute(intelligence.RouteQueued) {
		t.Fatalf("back on: %+v", got)
	}
}
