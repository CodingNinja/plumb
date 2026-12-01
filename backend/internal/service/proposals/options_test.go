package proposals_test

import (
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// A decision registered with three options comes back on get and list with them in order, the agent's pick marked
// and each why kept; accepting with a choice records that option, the others as considered; own words are recorded.
func TestProposalDecisionOptionsAndChoice(t *testing.T) {
	h := newHarness(t)
	repo := h.env.Repo.ID().String()
	register := func(title string) gen.KnowledgeRegisterDecisionResult {
		var rd gen.KnowledgeRegisterDecisionResult
		err := h.call(h.agent, gen.MethodKnowledgeRegisterDecision, map[string]any{
			"title": title, "statement": "Which store?", "status": "proposed", "rationale": "Need one.",
			"options": []map[string]any{
				{"option": "SQLite: one file, no server", "outcome": "chosen", "reason": "simplest"},
				{"option": "Postgres", "outcome": "rejected", "reason": "needs a server"},
				{"option": "Files", "outcome": "deferred"},
			},
		}, &rd)
		if err != nil {
			t.Fatal(err)
		}
		return rd
	}
	a, b := register("Pick a store"), register("Pick another store")

	var got gen.ProposalResult
	if err := h.call(h.user, gen.MethodProposalsGet, map[string]any{"repo_id": repo, "proposal_id": a.ProposalID}, &got); err != nil {
		t.Fatal(err)
	}
	o := got.Proposal.Options
	if len(o) != 3 || o[0].Label != "SQLite" || o[0].Summary != "one file, no server" || !o[0].Recommended || o[0].Why != "simplest" ||
		o[1].Label != "Postgres" || o[1].Recommended || o[1].Why != "needs a server" || o[2].Label != "Files" || o[2].Recommended {
		t.Fatalf("options = %+v", o)
	}
	if l := h.list(); len(l.Proposals) != 2 || len(l.Proposals[0].Options) != 3 {
		t.Fatalf("list options = %+v", l.Proposals)
	}

	var rr gen.ProposalReviewResult
	if err := h.call(h.user, gen.MethodProposalsAccept, map[string]any{"repo_id": repo, "proposal_id": a.ProposalID, "option_id": o[1].ID}, &rr); err != nil ||
		rr.Proposal.Status != gen.ProposalStatusAccepted || rr.Proposal.ChosenOptionID != o[1].ID {
		t.Fatalf("accept with choice = %+v, %v", rr.Proposal, err)
	}
	for _, x := range rr.Proposal.Options {
		if want := map[bool]string{true: "chosen", false: "considered"}[x.ID == o[1].ID]; x.Outcome != want {
			t.Fatalf("option %s outcome %q, want %q", x.ID, x.Outcome, want)
		}
	}
	if err := h.call(h.user, gen.MethodProposalsGet, map[string]any{"repo_id": repo, "proposal_id": a.ProposalID}, &got); err != nil || got.Proposal.ChosenOptionID != o[1].ID {
		t.Fatalf("stored choice = %+v, %v", got.Proposal, err)
	}

	if err := h.call(h.user, gen.MethodProposalsAccept, map[string]any{"repo_id": repo, "proposal_id": b.ProposalID, "option_id": "o9"}, &rr); err == nil {
		t.Fatal("an unknown option was accepted")
	}
	rr = gen.ProposalReviewResult{}
	if err := h.call(h.user, gen.MethodProposalsAccept, map[string]any{"repo_id": repo, "proposal_id": b.ProposalID, "own_words": "Use both."}, &rr); err != nil ||
		rr.Proposal.OwnWords != "Use both." || rr.Proposal.ChosenOptionID != "" || rr.Proposal.Options[0].Outcome != "considered" {
		t.Fatalf("accept in own words = %+v, %v", rr.Proposal, err)
	}
}
