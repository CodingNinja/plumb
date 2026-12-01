package knowledge_test

import (
	"maps"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestReadToolsRest runs the six read tools m89-05 added last over one small repository: each answers, says what
// it read, and leaves the repository unchanged.
func TestReadToolsRest(t *testing.T) {
	files := maps.Clone(readToolFiles)
	files["docs/rate-limiting.md"] = "# Rate limiting overview\n\n## How rate limiting works\n\nThe limiter counts requests per client.\n"
	files["src/go.mod"] = "module example.com/src\n\ngo 1.24\n"
	files["CLAUDE.md"] = "# Agent rules\n\n- Always run the tests before you commit.\n- Use pnpm, never npm.\n"
	h := newHarness(t)
	dir := h.readToolsRepoWith(files)
	before := treeHash(t, dir)

	var auth gen.KnowledgeAuthoritativeResult
	if err := h.call(gen.MethodKnowledgeGetAuthoritative, map[string]any{"repo_path": dir, "topic": "rate limiting"}, &auth); err != nil {
		t.Fatal(err)
	}
	if auth.Trust != gen.TrustNotice || auth.Message == "" || (len(auth.Candidates) == 0 && auth.SourceOfTruth == nil && len(auth.Avoid) == 0) {
		t.Fatalf("get_authoritative = %+v", auth)
	}
	if err := h.call(gen.MethodKnowledgeGetAuthoritative, map[string]any{"repo_path": dir}, &auth); err == nil {
		t.Error("get_authoritative without topic, subsystem or path accepted")
	}

	var fresh gen.KnowledgeFreshnessResult
	if err := h.call(gen.MethodKnowledgeCheckFreshness, map[string]any{"repo_path": dir, "paths": []string{"docs/design.md", "docs/missing.md"}}, &fresh); err != nil {
		t.Fatal(err)
	}
	if len(fresh.Items) != 1 || fresh.Items[0].Doc.Path != "docs/design.md" || fresh.Items[0].Reason == "" || len(fresh.Unknown) != 1 {
		t.Fatalf("check_freshness = %+v", fresh)
	}

	var create gen.KnowledgeBeforeCreateResult
	if err := h.call(gen.MethodKnowledgeBeforeCreateDoc, map[string]any{"repo_path": dir, "title": "Rate limiting overview", "summary": "How the rate limiting works"}, &create); err != nil {
		t.Fatal(err)
	}
	if create.Verdict != gen.KnowledgeCreateVerdictUpdateExisting || len(create.Existing) == 0 || create.SuggestedPath != "docs/rate-limiting.md" {
		t.Fatalf("before_create_doc duplicate = %+v", create)
	}
	if err := h.call(gen.MethodKnowledgeBeforeCreateDoc, map[string]any{"repo_path": dir, "title": "Purple bikeshed paint", "intended_path": "docs/paint.md"}, &create); err != nil {
		t.Fatal(err)
	}
	if create.Verdict != gen.KnowledgeCreateVerdictOkNew || create.SuggestedPath != "docs/paint.md" {
		t.Fatalf("before_create_doc new = %+v", create)
	}

	var hist gen.KnowledgeHistoryResult
	if err := h.call(gen.MethodKnowledgeGetHistory, map[string]any{"repo_path": dir, "path": "docs/design.md"}, &hist); err != nil {
		t.Fatal(err)
	}
	if hist.Doc.Path != "docs/design.md" || len(hist.Events) != 1 || hist.Events[0].Summary != "read tools" || hist.More {
		t.Fatalf("get_history = %+v", hist)
	}

	var ins gen.KnowledgeAgentInstructionsResult
	if err := h.call(gen.MethodKnowledgeGetAgentInstructions, map[string]any{"repo_path": dir, "path": "src/limiter.go"}, &ins); err != nil {
		t.Fatal(err)
	}
	if ins.Path != "src/limiter.go" || ins.Stacks == nil || ins.Directives == nil {
		t.Fatalf("get_agent_instructions = %+v", ins)
	}
	found := false
	for _, s := range ins.Stacks {
		for _, f := range s.Files {
			found = found || f.Doc.Path == "CLAUDE.md"
		}
	}
	if !found {
		t.Errorf("no stack reads CLAUDE.md: %+v", ins.Stacks)
	}

	var cx gen.KnowledgeContextResult
	err := h.call(gen.MethodKnowledgeGetContext, map[string]any{"repo_path": dir, "paths": []string{"src/limiter.go"}, "budget_tokens": 600}, &cx)
	switch {
	case plumbCode(err) == gen.PlumbCodeNotFound:
		t.Logf("get_context: no subsystem in the small repository (%v)", err)
	case err != nil:
		t.Fatal(err)
	case cx.CapsuleHash == "" || !strings.Contains(cx.CapsuleID, "@") || cx.Content == "" || cx.TokenEstimate > 600:
		t.Fatalf("get_context = %+v", cx)
	}
	if err := h.call(gen.MethodKnowledgeGetContext, map[string]any{"repo_path": dir}, &cx); err == nil {
		t.Error("get_context without subsystem, paths or topic accepted")
	}

	if treeHash(t, dir) != before {
		t.Fatal("the repository changed while the read tools ran")
	}
}
