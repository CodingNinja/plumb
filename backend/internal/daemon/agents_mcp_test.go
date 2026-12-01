package daemon_test

import (
	"encoding/json/jsontext"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store/storetest"
)

func mcpCall(root, client, tool string) jsontext.Value {
	return jsontext.Value(fmt.Sprintf(`{"repo_path":%q,"_meta":{"trace_id":"t","mcp":{"tool":%q,"client":%q,"client_version":"1"}}}`, root, tool, client))
}

var bridge = &gen.Principal{SubjectID: "agent:plumb-mcp", Kind: gen.PrincipalKindAgent}

func TestMCPSessionOpensFromCallsWhenThereAreNoHooks(t *testing.T) {
	env := daemontest.OpenPlain(t)
	d := env.Daemon
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "claude-code", "search"))
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "claude-code", "search"))
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.getContext", mcpCall(env.Root, "claude-code", "get_context"))
	res, err := d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root})
	if err != nil || len(res.Sessions) != 1 {
		t.Fatalf("sessions = %+v, %v", res, err)
	}
	s := res.Sessions[0]
	if s.Detection != gen.AgentDetectionMCP || s.Confidence != 0.8 || !s.Live || s.Agent != "claude-code" || s.SessionID[:4] != "mcp_" {
		t.Fatalf("session = %+v", s)
	}
	if len(s.MCPTools) != 2 || s.MCPTools[0].Tool != "search" || s.MCPTools[0].Calls != 2 || s.DetectionReason == "" {
		t.Fatalf("receipt = %+v", s)
	}
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "cursor", "search"))
	if res, _ = d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root}); len(res.Sessions) != 2 {
		t.Fatalf("another client should have its own session: %d", len(res.Sessions))
	}
}

func TestMCPSessionEndsAfterFifteenIdleMinutesAndTheNextCallOpensANewOne(t *testing.T) {
	env := daemontest.OpenPlain(t)
	d, clk := env.Daemon, env.Config.Clock.(*storetest.Clock)
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "claude-code", "search"))
	clk.Advance(16 * time.Minute)
	res, _ := d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root})
	if len(res.Sessions) != 1 || res.Sessions[0].Live || res.Sessions[0].EndedAt.IsZero() {
		t.Fatalf("want one ended session: %+v", res.Sessions)
	}
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "claude-code", "search"))
	if res, _ = d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root}); len(res.Sessions) != 2 {
		t.Fatalf("want a second session: %d", len(res.Sessions))
	}
}

func TestMCPSessionIsAbsorbedByAHookedSessionInTheSameWindow(t *testing.T) {
	env := daemontest.OpenPlain(t)
	d := env.Daemon
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "claude-code", "search"))
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	now := d.Clock().Now().UnixMilli()
	line := fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":"hooked-1","cwd":%q,"hook_event_name":"SessionStart"}}`+"\n", now-1000, env.Root)
	if err := os.WriteFile(filepath.Join(spool, "2026-11-28.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root})
	if err != nil || len(res.Sessions) != 1 || res.Sessions[0].SessionID != "hooked-1" {
		t.Fatalf("the hooked session should absorb the MCP one: %+v, %v", res, err)
	}
	// While a hooked session is live a new MCP call opens nothing.
	d.ObserveAgentCall(t.Context(), bridge, "knowledge.search", mcpCall(env.Root, "claude-code", "search"))
	if res, _ = d.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root}); len(res.Sessions) != 1 {
		t.Fatalf("sessions = %d", len(res.Sessions))
	}
}
