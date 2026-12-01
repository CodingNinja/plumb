package knowledge

import (
	"context"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// docGater is the runtime's documentation gate (the daemon's DocGate, as-03): the verdict for a session Plumb
// recorded, else for the worktree's uncommitted changes; it writes ledger.gate_results whenever it judges.
type docGater interface {
	DocGate(ctx context.Context, repoID, worktree, sessionID, reason, who string) gen.DocGate
}

// DocGate is the documentation gate of a call about repository t: sessionID names the agent session (may be empty),
// reason is report_session's no_doc_change_reason and who the caller's subject id. A runtime without the gate
// answers not_checked.
func DocGate(ctx context.Context, rt kit.Runtime, t *Target, sessionID, reason, who string) gen.DocGate {
	g, ok := kit.As[docGater](rt)
	if !ok {
		return gen.DocGate{
			Status: gen.DocGateStatusNotChecked, Docs: []gen.DocGateDoc{},
			Message: "This Plumb cannot check documents against changes: its background service is not running.",
		}
	}
	return g.DocGate(ctx, t.Repo.ID().String(), t.WorktreeRoot, sessionID, reason, who)
}

// impactGate is impact_of_changes' gate: present only when the call names a session.
func impactGate(ctx context.Context, call *kit.Call, t *Target, sessionID string) *gen.DocGate {
	if sessionID == "" {
		return nil
	}
	who := ""
	if call.Principal != nil {
		who = call.Principal.SubjectID
	}
	g := DocGate(ctx, call.Runtime, t, sessionID, "", who)
	return &g
}
