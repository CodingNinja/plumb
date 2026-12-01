package proposals_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/proposals"
)

type harness struct {
	t     *testing.T
	env   *daemontest.Env
	cat   *kit.Catalogue
	agent *gen.Principal
	user  *gen.Principal
	n     int
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.OpenPlain(t)
	var contribs []kit.Contribution
	for _, f := range proposals.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	org := string(env.Repo.Record().OrgID)
	return &harness{
		t: t, env: env, cat: cat,
		agent: &gen.Principal{SubjectID: "agent:test", Kind: gen.PrincipalKindAgent, Display: "Test Agent", OrgID: org, Scopes: []string{"repo:read"}},
		user:  &gen.Principal{SubjectID: "local:501", Kind: gen.PrincipalKindUser, Display: "Me", OrgID: org, Scopes: []string{}},
	}
}

// call runs method as p; a write gets a fresh idempotency key unless params carry _meta.
func (h *harness) call(p *gen.Principal, method string, params map[string]any, out any) error {
	h.t.Helper()
	if _, ok := params["_meta"]; !ok {
		h.n++
		params["_meta"] = map[string]any{"idempotency_key": "k" + string(rune('a'+h.n))}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), p, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	return json.Unmarshal(b, out)
}

func (h *harness) list() gen.ProposalsListResult {
	h.t.Helper()
	var res gen.ProposalsListResult
	if err := h.call(h.user, gen.MethodProposalsList, map[string]any{"repo_id": h.env.Repo.ID().String()}, &res); err != nil {
		h.t.Fatal(err)
	}
	return res
}

func code(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	return ""
}

func TestProposalsChangeApplyAndReview(t *testing.T) {
	h := newHarness(t)
	guide := filepath.Join(h.env.Root, "docs", "guide.md")
	before, err := os.ReadFile(guide)
	if err != nil {
		t.Fatal(err)
	}
	newContent := string(before) + "\nA line the agent adds.\n"
	var pc gen.KnowledgeProposeChangeResult
	if err := h.call(h.agent, gen.MethodKnowledgeProposeChange, map[string]any{
		"path": "docs/guide.md", "new_content": newContent,
		"rationale": "The guide misses a line.", "idempotency_key": "one",
	}, &pc); err != nil {
		t.Fatal(err)
	}
	if pc.Status != "queued_for_review" || !pc.AppliesCleanly || pc.Trust != gen.TrustNotice || !strings.HasPrefix(pc.ReviewURL, "plumb://proposal/") {
		t.Fatalf("propose_change = %+v", pc)
	}
	if after, _ := os.ReadFile(guide); string(after) != string(before) {
		t.Fatal("propose_change wrote the file")
	}
	var again gen.KnowledgeProposeChangeResult
	if err := h.call(h.agent, gen.MethodKnowledgeProposeChange, map[string]any{
		"path": "docs/guide.md", "new_content": newContent,
		"rationale": "The guide misses a line.", "idempotency_key": "one",
	}, &again); err != nil || !again.Duplicate || again.ProposalID != pc.ProposalID {
		t.Fatalf("repeat with the same key = %+v, %v", again, err)
	}

	// The agent may not review; the person sees it pending with Apply offered and the patch to copy.
	repo := h.env.Repo.ID().String()
	var rr gen.ProposalReviewResult
	if err := h.call(h.agent, gen.MethodProposalsApply, map[string]any{"repo_id": repo, "proposal_id": pc.ProposalID}, &rr); err == nil {
		t.Fatal("an agent applied a proposal")
	}
	ls := h.list()
	if ls.Pending != 1 || len(ls.Proposals) != 1 || ls.Proposals[0].Status != gen.ProposalStatusPending || !ls.Proposals[0].CanApply {
		t.Fatalf("list = %+v", ls)
	}
	var got gen.ProposalResult
	if err := h.call(h.user, gen.MethodProposalsGet, map[string]any{"repo_id": repo, "proposal_id": pc.ProposalID}, &got); err != nil ||
		!strings.Contains(got.Proposal.Patch, "+A line the agent adds.") {
		t.Fatalf("get = %+v, %v", got.Proposal, err)
	}
	if err := h.call(h.user, gen.MethodProposalsApply, map[string]any{"repo_id": repo, "proposal_id": pc.ProposalID}, &rr); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(guide); string(after) != newContent || rr.Proposal.Status != gen.ProposalStatusApplied {
		t.Fatalf("apply wrote %q, status %s", after, rr.Proposal.Status)
	}
	if err := h.call(h.user, gen.MethodProposalsReject, map[string]any{"repo_id": repo, "proposal_id": pc.ProposalID, "reason": "no"}, &rr); code(err) != gen.PlumbCodeConflict {
		t.Fatalf("reject after apply: %v, want conflict", err)
	}

	// A second change written against the old file is out of date now and cannot be applied.
	var stale gen.KnowledgeProposeChangeResult
	if err := h.call(h.agent, gen.MethodKnowledgeProposeChange, map[string]any{
		"path": "docs/guide.md", "new_content": "x\n",
		"base_blob": strings.Repeat("0", 40), "rationale": "Shorter.",
	}, &stale); err != nil || stale.AppliesCleanly {
		t.Fatalf("stale propose = %+v, %v", stale, err)
	}
	if err := h.call(h.user, gen.MethodProposalsApply, map[string]any{"repo_id": repo, "proposal_id": stale.ProposalID}, &rr); code(err) != gen.PlumbCodeConflict {
		t.Fatalf("apply outdated: %v, want conflict", err)
	}
	if err := h.call(h.user, gen.MethodProposalsReject, map[string]any{"repo_id": repo, "proposal_id": stale.ProposalID, "reason": "Too short."}, &rr); err != nil ||
		rr.Proposal.Status != gen.ProposalStatusRejected || rr.Proposal.DecisionReason != "Too short." {
		t.Fatalf("reject = %+v, %v", rr.Proposal, err)
	}
	if l := h.list(); l.Pending != 0 || len(l.Proposals) != 2 {
		t.Fatalf("after review: pending %d, %d rows", l.Pending, len(l.Proposals))
	}
}

func TestProposalsDecisionSessionAndDefer(t *testing.T) {
	h := newHarness(t)
	repo := h.env.Repo.ID().String()
	var rd gen.KnowledgeRegisterDecisionResult
	params := func() map[string]any {
		return map[string]any{
			"title": "Use SQLite", "statement": "We keep state in SQLite.", "status": "proposed",
			"rationale": "One file, no server.", "options": []map[string]any{{"option": "Postgres", "outcome": "rejected", "reason": "a server"}},
		}
	}
	if err := h.call(h.agent, gen.MethodKnowledgeRegisterDecision, params(), &rd); err != nil {
		t.Fatal(err)
	}
	if rd.Basis != "attested" || rd.Status != "queued_for_review" || !strings.HasPrefix(rd.DecisionKey, "agent-") || len(rd.Duplicates) != 0 {
		t.Fatalf("register_decision = %+v", rd)
	}
	var dup gen.KnowledgeRegisterDecisionResult
	if err := h.call(h.agent, gen.MethodKnowledgeRegisterDecision, params(), &dup); err != nil || len(dup.Duplicates) != 1 {
		t.Fatalf("second register = %+v, %v", dup, err)
	}
	var rr gen.ProposalReviewResult
	if err := h.call(h.user, gen.MethodProposalsAccept, map[string]any{"repo_id": repo, "proposal_id": rd.ProposalID}, &rr); err != nil ||
		rr.Proposal.Status != gen.ProposalStatusAccepted || rr.Proposal.StatusNote == "" {
		t.Fatalf("accept = %+v, %v", rr.Proposal, err)
	}
	if err := h.call(h.user, gen.MethodProposalsDefer, map[string]any{"repo_id": repo, "proposal_id": dup.ProposalID}, &rr); err != nil ||
		rr.Proposal.Status != gen.ProposalStatusDeferred {
		t.Fatalf("defer = %+v, %v", rr.Proposal, err)
	}

	var rs gen.KnowledgeReportSessionResult
	if err := h.call(h.agent, gen.MethodKnowledgeReportSession, map[string]any{
		"summary":    "Updated the guide.",
		"unverified": []map[string]any{{"text": "the timeout value"}}, "session_id": "s1",
	}, &rs); err != nil || !rs.Ack || rs.Gate.Status == "" || rs.Gate.Message == "" {
		t.Fatalf("report_session = %+v, %v", rs, err)
	}
	var sp gen.KnowledgeSupersedeResult
	if err := h.call(h.agent, gen.MethodKnowledgeSupersede, map[string]any{"old": "docs/plan.md", "new": "docs/plan.md", "reason": "same"}, &sp); !errors.Is(err, gen.ErrInvalidParams) {
		t.Fatalf("supersede itself: %v, want invalid_params", err)
	}
	var pending gen.ProposalsListResult
	if err := h.call(h.user, gen.MethodProposalsList, map[string]any{"repo_id": repo, "statuses": []string{"pending"}}, &pending); err != nil ||
		len(pending.Proposals) != 1 || pending.Proposals[0].Kind != gen.ProposalKindSessionReport || !strings.Contains(pending.Proposals[0].Body, "Not checked: the timeout value") {
		t.Fatalf("pending list = %+v, %v", pending, err)
	}
}
