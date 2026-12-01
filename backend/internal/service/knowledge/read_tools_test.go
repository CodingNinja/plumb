package knowledge_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
)

// readToolFiles is a small repository with a rejected ADR, an accepted one, a design doc that links to a source
// file, and that file.
var readToolFiles = map[string]string{
	"docs/adr/0001-redis-rate-limiting.md": "# 1. Use Redis for rate limiting\n\nStatus: Rejected\n\n## Context\n\nWe need rate limiting.\n\n" +
		"## Decision\n\nWe will not use Redis for rate limiting: single-box deploy, no ops budget.\n",
	"docs/adr/0002-use-go.md": "# 2. Use Go for the core\n\nStatus: Accepted\n\n## Context\n\nWe need a core language.\n\n## Decision\n\nWe use Go.\n",
	"docs/design.md":          "# Design\n\nThe limiter lives in [limiter](../src/limiter.go).\n",
	"src/limiter.go":          "package src\n\nfunc Limit() {}\n",
	"src/orphan.go":           "package src\n",
}

func (h *harness) readToolsRepo() string {
	h.t.Helper()
	return h.readToolsRepoWith(readToolFiles)
}

func (h *harness) readToolsRepoWith(files map[string]string) string {
	h.t.Helper()
	dir, err := filepath.EvalSymlinks(h.t.TempDir())
	if err != nil {
		h.t.Fatal(err)
	}
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			h.t.Fatal(err)
		}
	}
	h.git(dir, "init", "-q", "-b", "main")
	h.git(dir, "add", ".")
	h.git(dir, "commit", "-q", "-m", "read tools")
	rt, err := h.env.Daemon.Register(h.t.Context(), dir)
	if err != nil {
		h.t.Fatal(err)
	}
	daemontest.WaitIdle(h.t, rt)
	return dir
}

func TestReadToolsFindDecisionsAndPrior(t *testing.T) {
	h := newHarness(t)
	dir := h.readToolsRepo()
	before := treeHash(t, dir)

	var found gen.KnowledgeFindDecisionsResult
	if err := h.call(gen.MethodKnowledgeFindDecisions, map[string]any{"repo_path": dir, "query": "redis"}, &found); err != nil {
		t.Fatal(err)
	}
	if found.Trust != gen.TrustNotice || len(found.Decisions) == 0 || !strings.Contains(found.Decisions[0].Title, "Redis") {
		t.Fatalf("find_decisions redis = %+v", found)
	}
	if d := found.Decisions[0]; d.Status != "rejected" || len(d.Sources) != 1 || d.Sources[0].Path != "docs/adr/0001-redis-rate-limiting.md" {
		t.Errorf("redis decision = %+v", d)
	}
	var accepted gen.KnowledgeFindDecisionsResult
	if err := h.call(gen.MethodKnowledgeFindDecisions, map[string]any{"repo_path": dir, "status": []string{"accepted"}, "omit_options": true}, &accepted); err != nil {
		t.Fatal(err)
	}
	for _, d := range accepted.Decisions {
		if d.Status != "accepted" || d.Options != nil {
			t.Errorf("status filter or omit_options ignored: %+v", d)
		}
	}
	if err := h.call(gen.MethodKnowledgeFindDecisions, map[string]any{"repo_path": dir, "status": []string{"maybe"}}, &found); plumbCode(err) != "" && err == nil {
		t.Error("unknown status accepted")
	}

	var prior gen.KnowledgeCheckPriorResult
	if err := h.call(gen.MethodKnowledgeCheckPriorDecisions, map[string]any{"repo_path": dir, "proposal": "use Redis for rate limiting"}, &prior); err != nil {
		t.Fatal(err)
	}
	if prior.NoneFound || len(prior.PriorMatches) == 0 || prior.PriorMatches[0].Kind != "decision" ||
		prior.PriorMatches[0].Guidance == "" || !strings.Contains(prior.PriorMatches[0].MatchBasis, "not an AI verdict") {
		t.Fatalf("check_prior_decisions = %+v", prior)
	}
	var none gen.KnowledgeCheckPriorResult
	if err := h.call(gen.MethodKnowledgeCheckPriorDecisions, map[string]any{"repo_path": dir, "proposal": "paint the bikeshed purple"}, &none); err != nil {
		t.Fatal(err)
	}
	if !none.NoneFound || len(none.PriorMatches) != 0 {
		t.Errorf("unrelated proposal matched: %+v", none)
	}
	if treeHash(t, dir) != before {
		t.Fatal("the repository changed while the read tools ran")
	}
}

func TestReadToolsDocsAndImpact(t *testing.T) {
	h := newHarness(t)
	dir := h.readToolsRepo()

	var docs gen.KnowledgeDocsForPathsResult
	if err := h.call(gen.MethodKnowledgeDocsForPaths, map[string]any{"repo_path": dir, "paths": []string{"src/limiter.go", filepath.Join(dir, "src/orphan.go")}}, &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs.Items) != 1 || docs.Items[0].Target != "src/limiter.go" || len(docs.Items[0].Docs) == 0 ||
		docs.Items[0].Docs[0].Doc.Path != "docs/design.md" || docs.Items[0].Docs[0].Doc.Title != "Design" {
		t.Fatalf("docs_for_paths = %+v", docs)
	}
	if !slices.Equal(docs.Undocumented, []string{"src/orphan.go"}) {
		t.Errorf("undocumented = %v", docs.Undocumented)
	}
	if err := h.call(gen.MethodKnowledgeDocsForPaths, map[string]any{"repo_path": dir}, &docs); err == nil {
		t.Error("docs_for_paths without targets accepted")
	}

	var imp gen.KnowledgeImpactResult
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "paths": []string{"src/limiter.go"}}, &imp); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(imp.Changed.Source, []string{"src/limiter.go"}) || len(imp.Impacted) == 0 || imp.Impacted[0].Doc.Path != "docs/design.md" ||
		!strings.Contains(imp.Impacted[0].Via, "src/limiter.go") {
		t.Fatalf("impact paths = %+v", imp)
	}

	// The working tree is the default: an uncommitted edit seeds it.
	if err := os.WriteFile(filepath.Join(dir, "src/limiter.go"), []byte("package src\n\nfunc Limit() { _ = 1 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir}, &imp); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(imp.Changed.Source, "src/limiter.go") || len(imp.Impacted) == 0 {
		t.Fatalf("impact working tree = %+v", imp)
	}
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "range": "HEAD"}, &imp); err == nil {
		t.Error("range without .. accepted")
	}
	if err := h.call(gen.MethodKnowledgeImpactOfChanges, map[string]any{"repo_path": dir, "range": "main..HEAD"}, &imp); err != nil {
		t.Errorf("range main..HEAD: %v", err)
	}
}
