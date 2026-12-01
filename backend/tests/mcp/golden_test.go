package mcp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/testsupport"
)

// world is plumbd standalone on a sandbox copy of entropy-small/telltale, indexed, and a plumb mcp session started
// in that repository with the core profile.
type world struct {
	root, repo string
	d          *daemon
	s          *session
}

func newWorld(t *testing.T, prepare func(repo string)) *world {
	t.Helper()
	root := testsupport.Sandbox(t, "small", "telltale")
	repo := filepath.Join(root, "telltale")
	if prepare != nil {
		prepare(repo)
	}
	d := startDaemon(t, repo)
	d.waitIndexed(wait)
	return &world{root: root, repo: repo, d: d, s: startMCP(t, d.sock, repo, "core", normaliser(root))}
}

const (
	adr4 = "docs/decisions/0004-store-trip-logs-in-sqlite.md"
	// trustNotice is the notice every knowledge result starts with (APP_DESIGN 11.13, 12.2).
	trustNotice = gen.TrustNotice
)

// requireEnvelope checks the common envelope of a successful result: the trust notice (first line of the text and
// the trust member) and the index part.
func requireEnvelope(t *testing.T, tool string, res map[string]any) map[string]any {
	t.Helper()
	if res["isError"] == true {
		t.Fatalf("%s: unexpected tool error: %v", tool, res["content"])
	}
	if text := textOf(t, res); !strings.HasPrefix(text, trustNotice+"\n") {
		t.Fatalf("%s: text does not start with the trust notice:\n%.300s", tool, text)
	}
	sc := structured(res)
	if sc["trust"] != trustNotice {
		t.Fatalf("%s: structuredContent.trust = %v", tool, sc["trust"])
	}
	idx, _ := sc["index"].(map[string]any)
	for _, k := range []string{"repo", "worktree", "resolution", "indexed_at", "head"} {
		if idx[k] == nil || idx[k] == "" {
			t.Fatalf("%s: index.%s missing: %v", tool, k, idx)
		}
	}
	meta, _ := res["_meta"].(map[string]any)
	if meta["snapshot_id"] == nil {
		t.Fatalf("%s: _meta.snapshot_id missing: %v", tool, meta)
	}
	// The golden comparison ignores the publish counter's value, so check here that an index run published.
	if gen, _ := meta["generation"].(float64); gen <= 0 {
		t.Fatalf("%s: _meta.generation = %v, want > 0 after a publish", tool, meta["generation"])
	}
	return sc
}

// requireWrapped checks that repository content sits inside the untrusted wrapper, in the text and in the member.
func requireWrapped(t *testing.T, tool, text, content string) {
	t.Helper()
	if !strings.Contains(text, "<untrusted-repo-content") || !strings.HasSuffix(strings.TrimSpace(text), "</untrusted-repo-content>") {
		t.Fatalf("%s: text is not wrapped:\n%.400s", tool, text)
	}
	if !strings.HasPrefix(content, "<untrusted-repo-content") || !strings.HasSuffix(strings.TrimSpace(content), "</untrusted-repo-content>") {
		t.Fatalf("%s: content member is not wrapped:\n%.400s", tool, content)
	}
}

// coreToolNames is the core profile's tool list, sorted; writeTools are the four of them that queue a write.
var (
	coreToolNames = []string{"before_create_doc", "check_prior_decisions", "docs_for_paths", "find_decisions", "get_authoritative",
		"get_context", "get_document", "impact_of_changes", "list_decision_docs", "propose_change", "register_decision",
		"report_session", "search", "supersede"}
	writeTools = []string{"propose_change", "register_decision", "report_session", "supersede"}
)

// TestMCPGoldenCore is initialize and tools/list through `plumb mcp --tools core`: the 14 core tools, each with an
// output schema; the ten read tools say readOnlyHint true and the four that queue a write say false.
func TestMCPGoldenCore(t *testing.T) {
	w := newWorld(t, nil)
	resp := w.s.request("tools/list", map[string]any{})
	result, _ := resp["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	var names []string
	for _, v := range tools {
		tool, _ := v.(map[string]any)
		names = append(names, tool["name"].(string))
		ann, _ := tool["annotations"].(map[string]any)
		wantRO := !slices.Contains(writeTools, tool["name"].(string))
		if ann["readOnlyHint"] != wantRO {
			t.Errorf("%v: readOnlyHint = %v, want %v", tool["name"], ann["readOnlyHint"], wantRO)
		}
		if tool["outputSchema"] == nil {
			t.Errorf("%v: no outputSchema", tool["name"])
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, coreToolNames) {
		t.Fatalf("tools = %v, want %v", names, coreToolNames)
	}
	w.s.golden("core")
}

// TestMCPGoldenKnowledge is the happy paths: search, get_document outline, section and full, list_decision_docs.
func TestMCPGoldenKnowledge(t *testing.T) {
	w := newWorld(t, nil)
	s := w.s

	res := s.tool("search", map[string]any{"query": "storage"})
	sc := requireEnvelope(t, "search", res)
	hits, _ := sc["results"].([]any)
	if len(hits) == 0 {
		t.Fatal("search: no hits for 'storage'")
	}
	if mode := sc["mode_used"]; mode != "exact" {
		t.Errorf("search: mode_used = %v", mode)
	}

	res = s.tool("get_document", map[string]any{"path": adr4})
	sc = requireEnvelope(t, "get_document outline", res)
	outline, _ := sc["outline"].([]any)
	if len(outline) != 4 {
		t.Fatalf("outline has %d entries, want 4: %v", len(outline), outline)
	}

	res = s.tool("get_document", map[string]any{"path": adr4, "part": "section", "section": "decision"})
	sc = requireEnvelope(t, "get_document section", res)
	content, _ := sc["content"].(string)
	requireWrapped(t, "get_document section", textOf(t, res), content)
	if !strings.Contains(content, "\n## Decision\n") {
		t.Errorf("section content does not start at the heading:\n%s", content)
	}

	res = s.tool("get_document", map[string]any{"path": adr4, "part": "full"})
	sc = requireEnvelope(t, "get_document full", res)
	content, _ = sc["content"].(string)
	requireWrapped(t, "get_document full", textOf(t, res), content)
	if !strings.Contains(content, "# ADR-0004: Store trip logs in SQLite") {
		t.Errorf("full content lacks the title:\n%s", content)
	}

	res = s.tool("list_decision_docs", map[string]any{})
	sc = requireEnvelope(t, "list_decision_docs", res)
	if total, _ := sc["total"].(float64); total != 4 {
		t.Errorf("list_decision_docs total = %v, want 4", sc["total"])
	}
	res = s.tool("list_decision_docs", map[string]any{"path_prefix": "docs/decisions/", "status": []string{"accepted"}})
	sc = requireEnvelope(t, "list_decision_docs filtered", res)
	if rows, _ := sc["decisions"].([]any); len(rows) != 2 {
		t.Errorf("accepted decisions = %d, want 2: %v", len(rows), rows)
	}
	s.golden("knowledge")
}

// TestMCPGoldenErrors is the errors an agent can cause: an unknown document, an unknown anchor and a repository
// plumbd does not know. Each is a tool result with isError, never a protocol error.
func TestMCPGoldenErrors(t *testing.T) {
	w := newWorld(t, nil)
	s := w.s
	unknownRepo := filepath.Join(w.root, "elsewhere")
	if err := os.Mkdir(unknownRepo, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		tool string
		args map[string]any
		code string
	}{
		{"unknown_doc", "get_document", map[string]any{"doc": "d_aaaaaaaaaaaaaaaaaaaa"}, "not_found"},
		{"unknown_path", "get_document", map[string]any{"path": "docs/nope.md"}, "not_found"},
		{"unknown_anchor", "get_document", map[string]any{"path": adr4, "part": "section", "section": "nope"}, "anchor_not_found"},
		{"unregistered_repo", "search", map[string]any{"query": "storage", "repo_path": unknownRepo}, "repo_not_registered"},
	} {
		res := s.tool(tc.tool, tc.args)
		if res["isError"] != true {
			t.Errorf("%s: not an error: %v", tc.name, res)
			continue
		}
		if text := textOf(t, res); !strings.HasPrefix(text, tc.code+":") {
			t.Errorf("%s: text %q does not start with %q", tc.name, text, tc.code)
		}
	}
	s.golden("errors")
}
