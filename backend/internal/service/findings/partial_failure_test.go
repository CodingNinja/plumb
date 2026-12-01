package findings_test

import (
	"errors"
	"testing"

	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
)

func (h *harness) state(id string) gen.FindingDetail {
	h.t.Helper()
	var d gen.FindingDetail
	h.must(gen.MethodFindingsGet, map[string]any{"finding_id": id}, &d)
	return d
}

func codeOf(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	if errors.Is(err, gen.ErrInvalidParams) {
		return gen.PlumbCodeInvalidParams
	}
	return ""
}

// TestADecisionWithAFailingPartChangesNothingInThatCall (b2-51): the Mac sends a multi-item answer as findings.setState
// calls. Inside one call it is all or nothing: if any finding is unknown, or its evidence changed since the person
// saw it, nothing is written for any of them, and the error says which kind of failure it was (so the app can offer
// Try Again for a failure, but not for a conflict that would only conflict again).
func TestADecisionWithAFailingPartChangesNothingInThatCall(t *testing.T) {
	h := newHarness(t)
	res := h.list("confirmed", "suspected")
	if len(res.Findings) < 2 {
		t.Skip("the fixture's index holds fewer than two open findings")
	}
	a, b := res.Findings[0], res.Findings[1]
	before := h.state(a.FindingID)
	bogus := h.env.Repo.ID().String() + ".no-such-fingerprint"

	// An unknown finding among the ids: not found, and the valid one is untouched.
	var out gen.JudgmentResult
	err := h.call(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{a.FindingID, bogus}, "state": "dismissed", "extent": "item"}, &out)
	if err == nil || codeOf(err) != gen.PlumbCodeNotFound {
		t.Fatalf("setState with an unknown finding = %v, want not_found", err)
	}
	if got := h.state(a.FindingID); got.Finding.State != before.Finding.State || got.Finding.StateActor != before.Finding.StateActor {
		t.Errorf("a failed call changed the valid finding: %s by %q, was %s by %q", got.Finding.State, got.Finding.StateActor, before.Finding.State, before.Finding.StateActor)
	}

	// A conflict on the second: a conflict code (no Try Again offered by the app), nothing written for the first.
	err = h.call(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{a.FindingID, b.FindingID}, "state": "dismissed", "extent": "item",
		"expected_evidence_hash": map[string]string{b.FindingID: "something-else"},
	}, &out)
	if codeOf(err) != gen.PlumbCodeConflict {
		t.Fatalf("setState with a stale hash = %v, want conflict", err)
	}
	if got := h.state(a.FindingID); got.Finding.State != before.Finding.State {
		t.Errorf("a conflicting call changed the first finding to %s", got.Finding.State)
	}
	if got := h.state(b.FindingID); got.Finding.State != b.State {
		t.Errorf("a conflicting call changed the second finding to %s", got.Finding.State)
	}

	// An agent is refused outright, before anything is looked at.
	agent := h.user
	agent.Kind = gen.PrincipalKindAgent
	agent.ActingFor = h.user.SubjectID
	h.user = agent
	err = h.call(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{a.FindingID}, "state": "dismissed", "extent": "item"}, &out)
	if !errors.Is(err, dispatch.ErrForbidden) {
		t.Errorf("an agent dismissing a finding = %v, want forbidden", err)
	}
}

// TestAnEarlierSavedAnswerSurvivesALaterFailedOne (b2-51): when a decision is sent as separate calls and a later one
// fails, the earlier one stays saved (the daemon does not roll it back; the app learns of it from the daemon's
// events), the failed one is retried with the same words and then succeeds, and undo of the saved one still works.
func TestAnEarlierSavedAnswerSurvivesALaterFailedOne(t *testing.T) {
	h := newHarness(t)
	res := h.list("confirmed", "suspected")
	if len(res.Findings) < 2 {
		t.Skip("the fixture's index holds fewer than two open findings")
	}
	a, b := res.Findings[0], res.Findings[1]
	var first gen.JudgmentResult
	h.must(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{a.FindingID}, "state": "dismissed", "extent": "item"}, &first)

	var out gen.JudgmentResult
	if err := h.call(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{b.FindingID}, "state": "dismissed", "extent": "item", "expected_evidence_hash": map[string]string{b.FindingID: "stale"},
	}, &out); codeOf(err) != gen.PlumbCodeConflict {
		t.Fatalf("the second call = %v, want conflict", err)
	}
	if got := h.state(a.FindingID); got.Finding.State != gen.FindingStateDismissed {
		t.Errorf("the first answer is %s after the second one failed, want dismissed", got.Finding.State)
	}
	if got := h.state(b.FindingID); got.Finding.State != b.State {
		t.Errorf("the failed answer left the second finding %s, want it as it was (%s)", got.Finding.State, b.State)
	}

	// Try Again: the same action, extent and reason, now with the evidence as it is, succeeds.
	d := h.state(b.FindingID)
	var retry gen.JudgmentResult
	h.must(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{b.FindingID}, "state": "dismissed", "extent": "item", "expected_evidence_hash": map[string]string{b.FindingID: d.EvidenceHash},
	}, &retry)
	if retry.JudgmentID == "" || retry.JudgmentID == first.JudgmentID {
		t.Errorf("the retry's judgment %q, the first's %q: want a new one", retry.JudgmentID, first.JudgmentID)
	}
	if got := h.state(b.FindingID); got.Finding.State != gen.FindingStateDismissed {
		t.Errorf("after Try Again the second finding is %s", got.Finding.State)
	}
	var undone gen.JudgmentResult
	h.must(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": first.JudgmentID}, &undone)
	if got := h.state(a.FindingID); got.Finding.State != a.State {
		t.Errorf("after undoing the first answer it is %s, want %s", got.Finding.State, a.State)
	}
}
