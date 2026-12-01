package proposals_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

const undoPatch = "--- a/docs/undo.md\n+++ b/docs/undo.md\n@@ -1,3 +1,3 @@\n one\n-two\n+TWO\n three\n\\ No newline at end of file\n"

// proposeAndApply writes before to docs/undo.md (mode 0600), has the agent propose undoPatch and the person apply
// it. It returns the file's path and the proposal id.
func (h *harness) proposeAndApply(before string) (string, string) {
	h.t.Helper()
	path := filepath.Join(h.env.Root, "docs", "undo.md")
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		h.t.Fatal(err)
	}
	var pc gen.KnowledgeProposeChangeResult
	if err := h.call(h.agent, gen.MethodKnowledgeProposeChange, map[string]any{
		"path": "docs/undo.md", "patch": undoPatch, "rationale": "Shout the second line.",
	}, &pc); err != nil || !pc.AppliesCleanly {
		h.t.Fatalf("propose_change = %+v, %v", pc, err)
	}
	var rr gen.ProposalReviewResult
	if err := h.call(h.user, gen.MethodProposalsApply, map[string]any{"repo_id": h.env.Repo.ID().String(), "proposal_id": pc.ProposalID}, &rr); err != nil {
		h.t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "one\r\nTWO\r\nthree" || !rr.Proposal.CanUndo {
		h.t.Fatalf("apply wrote %q, can_undo %v", got, rr.Proposal.CanUndo)
	}
	return path, pc.ProposalID
}

func TestUndoRestoresTheFileApplyChanged(t *testing.T) {
	h := newHarness(t)
	before := "one\r\ntwo\r\nthree" // CRLF, no trailing newline
	path, id := h.proposeAndApply(before)
	undo := map[string]any{"repo_id": h.env.Repo.ID().String(), "proposal_id": id, "_meta": map[string]any{"idempotency_key": "undo-1"}}
	if err := h.call(h.agent, gen.MethodProposalsUndo, map[string]any{"repo_id": undo["repo_id"], "proposal_id": id}, new(gen.ProposalReviewResult)); err == nil {
		t.Fatal("an agent undid an applied change")
	}
	var rr gen.ProposalReviewResult
	if err := h.call(h.user, gen.MethodProposalsUndo, undo, &rr); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != before || fi.Mode().Perm() != 0o600 {
		t.Fatalf("undo left %q mode %v; want %q mode 0600", got, fi.Mode().Perm(), before)
	}
	if rr.Proposal.Status != gen.ProposalStatusUndone || rr.Proposal.CanUndo || rr.Proposal.CanApply {
		t.Fatalf("undo answered %+v", rr.Proposal)
	}
	var again gen.ProposalReviewResult
	if err := h.call(h.user, gen.MethodProposalsUndo, undo, &again); err != nil || again.Proposal.Status != gen.ProposalStatusUndone {
		t.Fatalf("repeat with the same key = %+v, %v; want the first result", again.Proposal, err)
	}
	undo["_meta"] = map[string]any{"idempotency_key": "undo-2"}
	if err := h.call(h.user, gen.MethodProposalsUndo, undo, &again); code(err) != gen.PlumbCodeConflict {
		t.Fatalf("a second undo with a new key: %v, want conflict", err)
	}
}

func TestUndoRefusesWhenTheFileChangedSinceApply(t *testing.T) {
	h := newHarness(t)
	path, id := h.proposeAndApply("one\r\ntwo\r\nthree")
	edited := "one\r\nTWO\r\nthree\r\nmy own line\r\n"
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	var rr gen.ProposalReviewResult
	err := h.call(h.user, gen.MethodProposalsUndo, map[string]any{"repo_id": h.env.Repo.ID().String(), "proposal_id": id}, &rr)
	var rpc *gen.RPCError
	if code(err) != gen.PlumbCodeConflict || !errors.As(err, &rpc) ||
		rpc.Message != "The file changed after Plumb applied this. Undo would lose those changes." {
		t.Fatalf("undo after an edit: %v, want the plain conflict", err)
	}
	if got, _ := os.ReadFile(path); string(got) != edited {
		t.Fatalf("undo touched the edited file: %q", got)
	}
}
