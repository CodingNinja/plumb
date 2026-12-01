package proposals

import (
	"context"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/knowledge"
)

// reportGate is report_session's documentation check: the gate for the session (or, without a session Plumb
// recorded, the worktree's uncommitted changes), acknowledged by reason when the agent gave one. It is written to
// ledger.gate_results like every gate run, so the session's receipt shows the same verdict.
func reportGate(ctx context.Context, s *submission, sessionID, reason string) gen.KnowledgeSessionGate {
	g := knowledge.DocGate(ctx, s.call.Runtime, &s.t, sessionID, reason, s.actorID)
	out := gen.KnowledgeSessionGate{Status: string(g.Status), Message: g.Message, ImpactedDocs: []string{}}
	for _, d := range g.Docs {
		out.ImpactedDocs = append(out.ImpactedDocs, d.Path)
	}
	return out
}
