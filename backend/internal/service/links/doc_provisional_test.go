package links_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/links"
)

// TestProvisionalDocumentsAreFound runs the document ops over a plain folder, whose documents are all provisional (p_)
// and so have no path row: documents.connections, documents.history and documents.sectionDiff find them anyway, and
// with no history behind them answer an empty result, not an error.
func TestProvisionalDocumentsAreFound(t *testing.T) {
	env := daemontest.OpenPlain(t)
	var contribs []kit.Contribution
	for _, f := range links.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, env: env, cat: cat}
	var guide string
	for _, d := range h.docs() {
		if d.Doc.Kind() != core.DocProvisional {
			t.Fatalf("%s: %s is not provisional", d.Path, d.Doc)
		}
		if d.Path.String() == "docs/guide.md" {
			guide = d.Doc.String()
		}
	}
	if guide == "" {
		t.Fatal("docs/guide.md is not indexed")
	}
	if edges := h.connections(guide, "both"); len(edges) == 0 {
		t.Error("docs/guide.md links to plan.md and is linked from README.md, but has no connections")
	}
	var hist gen.HistoryResult
	if err := h.call(gen.MethodDocumentsHistory, map[string]any{"doc_uid": guide}, &hist); err != nil {
		t.Fatalf("documents.history: %v", err)
	}
	if len(hist.Commits) != 0 {
		t.Errorf("history = %d commits, want none (no git)", len(hist.Commits))
	}
	var diff gen.SectionDiff
	if err := h.call(gen.MethodDocumentsSectionDiff, map[string]any{"doc_uid": guide, "base": "previous_commit"}, &diff); err != nil {
		t.Fatalf("documents.sectionDiff against a commit: %v", err)
	}
	if len(diff.Sections) != 0 {
		t.Errorf("sectionDiff = %d sections, want none (no commit to compare with)", len(diff.Sections))
	}
}

// TestUntrackedDocumentOfAWorktreeScopeIsFound is the same for a git repository: a new, uncommitted markdown file is
// a provisional document of the worktree scope and has no path row either.
func TestUntrackedDocumentOfAWorktreeScopeIsFound(t *testing.T) {
	h := newHarness(t)
	if err := os.WriteFile(filepath.Join(h.env.Root, "untracked-note.md"), []byte("# Untracked\n\nSee the README.\n"), 0o600); err != nil { //plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
		t.Fatal(err)
	}
	h.reindex()
	scope := map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "working_tree"}
	snap, err := kit.ResolveScope(t.Context(), h.env.Repo, gen.Scope{RepoID: h.env.Repo.ID().String(), Kind: gen.ScopeKindWorkingTree})
	if err != nil {
		t.Fatal(err)
	}
	rec, err := h.env.Repo.Readers().Documents.DocumentAt(t.Context(), snap.Key, mustPath(t, "untracked-note.md"))
	if err != nil {
		t.Fatalf("the untracked file is not a document of the working tree: %v", err)
	}
	if rec.Doc.Kind() != core.DocProvisional {
		t.Fatalf("%s is not provisional", rec.Doc)
	}
	raw, err := json.Marshal(map[string]any{"scope": scope, "doc_uid": rec.Doc.String(), "direction": "both"})
	if err != nil {
		t.Fatal(err)
	}
	op := h.cat.Ops()[gen.MethodDocumentsConnections]
	if _, err := op(t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) }); err != nil {
		t.Fatalf("documents.connections of an untracked document: %v", err)
	}
}

func mustPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
