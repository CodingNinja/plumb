package proposals_test

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

func TestReportSessionRunsTheGateAndRecordsTheReason(t *testing.T) {
	h := newHarness(t)
	var rs gen.KnowledgeReportSessionResult
	if err := h.call(h.agent, gen.MethodKnowledgeReportSession, map[string]any{
		"repo_path": h.env.Root, "summary": "Renamed internal helpers.", "session_id": "sess-report",
		"no_doc_change_reason": "internal rename only",
	}, &rs); err != nil || !rs.Ack {
		t.Fatalf("report_session = %+v, %v", rs, err)
	}
	if rs.Gate.Status != string(gen.DocGateStatusPass) || rs.Gate.Message == "" || strings.Contains(rs.Gate.Message, "does not check") || rs.Gate.ImpactedDocs == nil {
		t.Fatalf("gate = %+v; want the real gate (pass: nothing in the folder changed)", rs.Gate)
	}
	var n int
	var reason, who string
	err := h.env.Daemon.Files().Ledger().Readers().QueryRowContext(t.Context(),
		`SELECT COUNT(*), COALESCE(MAX(ack_reason),'') FROM gate_results WHERE session_id = 'sess-report'`).Scan(&n, &reason)
	if err != nil || n != 1 || reason != "internal rename only" {
		t.Fatalf("gate_results rows = %d, reason %q, %v; want one row acknowledged by the report", n, reason, err)
	}
	// The row's change-feed entry names the agent, so a follower (notifications) sees who asked.
	err = h.env.Daemon.Files().Ledger().Readers().QueryRowContext(t.Context(),
		`SELECT COALESCE(actor_id,'') FROM change_feed WHERE entity_kind = 'gate_result' ORDER BY seq DESC LIMIT 1`).Scan(&who)
	if err != nil || who != "agent:test" {
		t.Fatalf("change feed actor = %q, %v", who, err)
	}
}
