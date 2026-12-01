package mcp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/testsupport/perfwarn"
)

// liveWait is the correctness deadline for the cold index of a whole clone of this repository (lessons rule 9).
const liveWait = 5 * time.Minute

// catchingUp is the log line of a search answered while the search projection was not yet complete.
const catchingUp = "knowledge.search: projection still catching up"

// gitOut runs git in dir and returns trimmed stdout. GIT_OPTIONAL_LOCKS=0 keeps `git status` from refreshing the
// index, so the check itself writes nothing.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // G204: fixed git subcommands.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// timed runs fn and reports its duration against budget as a PERF-WARN (timing only warns, PO rule 2026-11-25).
func timed(t *testing.T, metric string, budget time.Duration, fn func()) {
	t.Helper()
	start := time.Now()
	fn()
	perfwarn.Check(t, metric, time.Since(start), budget)
}

// TestLiveDogfood is the M8a live check (skipped unless PLUMB_LIVE_CLONE=1): a fresh clone of this repository's
// main checkout, plumbd standalone on it with a data directory outside it, and `plumb mcp` over stdio answer the
// three questions an agent asks, without changing the clone.
func TestLiveDogfood(t *testing.T) {
	if os.Getenv("PLUMB_LIVE_CLONE") != "1" {
		t.Skip("set PLUMB_LIVE_CLONE=1 (make accept-m8a) to run the live check on a fresh clone")
	}
	common := gitOut(t, ".", "rev-parse", "--path-format=absolute", "--git-common-dir")
	main := filepath.Dir(common)
	root := t.TempDir()
	clone := filepath.Join(root, "clone")
	gitOut(t, root, "clone", "--quiet", "--no-local", main, clone)

	hashBefore, statusBefore := treeHash(t, filepath.Join(clone, ".git")), gitOut(t, clone, "status", "--porcelain")
	wantDecisions := 0
	for f := range strings.SplitSeq(gitOut(t, clone, "ls-files", "decisions"), "\n") {
		if strings.HasSuffix(f, ".md") {
			wantDecisions++
		}
	}

	d := startDaemon(t, clone)
	timed(t, "live cold index of a fresh clone", 60*time.Second, func() { d.waitIndexed(liveWait) })
	s := startMCP(t, d.sock, clone, "core", normaliser(root))

	// The search projection catches up a bounded batch per search and answers with what it has so far (the result
	// carries no flag; plumbd logs it). Search until a call needs no further catching up, returning early.
	timed(t, "live search projection catch-up", 60*time.Second, func() {
		deadline := time.Now().Add(liveWait)
		for time.Now().Before(deadline) {
			before := strings.Count(d.stderr.String(), catchingUp)
			s.tool("search", map[string]any{"query": "storage boundary"})
			if strings.Count(d.stderr.String(), catchingUp) == before {
				return
			}
		}
		t.Fatalf("the search projection was still catching up after %s\n%s", liveWait, d.stderr.String())
	})

	// 1. search 'storage boundary': AM1's 4.5 is in the top 5.
	var hits []any
	timed(t, "live first search", time.Second, func() {
		hits, _ = structured(s.tool("search", map[string]any{"query": "storage boundary"}))["results"].([]any)
	})
	timed(t, "live search", 300*time.Millisecond, func() { s.tool("search", map[string]any{"query": "storage boundary"}) })
	const am1, heading = "design/amendments/AM1-go-core.md", "4.5 Storage boundary (SQLite now, swappable later)"
	found := -1
	for i, h := range hits {
		if i >= 5 {
			break
		}
		hit, _ := h.(map[string]any)
		doc, _ := hit["doc"].(map[string]any)
		if doc["path"] == am1 && hit["heading"] == heading {
			found = i + 1
			break
		}
	}
	if found < 0 {
		t.Errorf("search 'storage boundary': %s with heading %q is not in the top 5 of %d hits", am1, heading, len(hits))
	}
	t.Logf("LIVE search 'storage boundary': %s heading %q at rank %d", am1, heading, found)

	// 2. get_document outline lists '10.0 Layers, inputs and the clock'; its section starts with that heading.
	const spec, title = "design/APP_DESIGN.md", "10.0 Layers, inputs and the clock"
	var outline []any
	timed(t, "live get_document outline", 300*time.Millisecond, func() {
		outline, _ = structured(s.tool("get_document", map[string]any{"path": spec, "max_tokens": 8000}))["outline"].([]any)
	})
	anchor := ""
	for _, e := range outline {
		entry, _ := e.(map[string]any)
		if entry["title"] == title {
			anchor, _ = entry["anchor"].(string)
		}
	}
	if anchor == "" {
		t.Fatalf("get_document outline of %s (%d entries) has no entry titled %q", spec, len(outline), title)
	}
	var content string
	timed(t, "live get_document section", 300*time.Millisecond, func() {
		content, _ = structured(s.tool("get_document", map[string]any{"path": spec, "part": "section", "section": anchor}))["content"].(string)
	})
	first := ""
	if lines := strings.Split(content, "\n"); len(lines) > 1 && strings.HasPrefix(lines[0], "<untrusted-repo-content") {
		first = lines[1] // line 0 is the wrapper's opening tag
	}
	if first != "## "+title {
		t.Errorf("section %q first line = %q, want %q", anchor, first, "## "+title)
	}
	t.Logf("LIVE get_document %s: outline entry %q anchor %q, section first line %q", spec, title, anchor, first)

	// 3. list_decision_docs total equals the clone's decisions/*.md count, and a row has date and status.
	res := structured(s.tool("list_decision_docs", map[string]any{"path_prefix": "decisions/", "limit": 200}))
	total, _ := res["total"].(float64)
	if int(total) != wantDecisions {
		t.Errorf("list_decision_docs total = %v, git ls-files decisions has %d .md files", res["total"], wantDecisions)
	}
	dated := 0
	rows, _ := res["decisions"].([]any)
	for _, r := range rows {
		row, _ := r.(map[string]any)
		if row["date"] != nil && row["date"] != "" && row["status"] != nil && row["status"] != "" {
			dated++
		}
	}
	if dated == 0 {
		t.Errorf("no decisions row has both date and status (%d rows)", len(rows))
	}
	t.Logf("LIVE list_decision_docs decisions/: total %d (git ls-files: %d), %d rows with date and status", int(total), wantDecisions, dated)

	// 4. nothing changed in the clone.
	_ = s.in.Close()
	d.stop()
	if hashAfter := treeHash(t, filepath.Join(clone, ".git")); hashAfter != hashBefore {
		t.Errorf(".git changed across the run: %s -> %s", hashBefore, hashAfter)
	}
	if statusAfter := gitOut(t, clone, "status", "--porcelain"); statusAfter != statusBefore {
		t.Errorf("git status --porcelain changed:\nbefore: %q\nafter:  %q", statusBefore, statusAfter)
	}
	t.Logf("LIVE clone unchanged: .git hash %.12s, git status --porcelain %q", hashBefore, statusBefore)
}
