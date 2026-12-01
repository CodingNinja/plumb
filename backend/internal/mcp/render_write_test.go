package mcp

import (
	"context"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

var writeKeys []string

func (s *stub) KnowledgeProposeChange(_ context.Context, p *gen.Principal, in *gen.KnowledgeProposeChangeParams) (*gen.KnowledgeProposeChangeResult, error) {
	s.mu.Lock()
	writeKeys = append(writeKeys, in.Meta.IdempotencyKey)
	s.mu.Unlock()
	s.record(p, in.RepoPath, nil)
	idx, meta := envelope()
	return &gen.KnowledgeProposeChangeResult{
		Index: idx, Trust: gen.TrustNotice, Meta: meta, ProposalID: "p1",
		Status: "queued_for_review", ReviewURL: "plumb://proposal/p1", AuthorityWarnings: []string{"docs/a.md is a historical record."},
		PriorMatches: []gen.KnowledgePriorMatch{}, RefutedMatches: []gen.KnowledgeRefutedMatch{{
			Statement: "our bus is CAN-FD",
			Reason:    "it is classic CAN", By: "human", Match: "pattern_key", Guidance: "A human recorded this inference as refuted.",
		}},
	}, nil
}

func TestWriteToolQueuesWithAKey(t *testing.T) {
	writeKeys = nil
	st := &stub{}
	socket, _ := startDaemon(t, st, "")
	cs := connect(t, &Config{Socket: socket, Getwd: func() (string, error) { return "/work/repo", nil }})
	args := map[string]any{"path": "docs/a.md", "new_content": "x", "rationale": "why"}
	r1, r2 := call(t, cs, "propose_change", args), call(t, cs, "propose_change", args)
	b := text(t, r1)
	if r1.IsError || r2.IsError || !strings.Contains(b, "nothing was written") || !strings.Contains(b, "does NOT fit") ||
		!strings.Contains(b, "Warning: docs/a.md is a historical record.") || !strings.Contains(b, `Refuted by a person: "our bus is CAN-FD"`) {
		t.Fatalf("propose_change rendering:\n%s", b)
	}
	if len(writeKeys) != 2 || writeKeys[0] == "" || writeKeys[0] == writeKeys[1] {
		t.Fatalf("idempotency keys = %q: each write call needs its own", writeKeys)
	}
}
