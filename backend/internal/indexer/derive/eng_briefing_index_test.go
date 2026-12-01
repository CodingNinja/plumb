package derive

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
)

type fakeIndex struct {
	store.IndexReader
	root string
	wts  []repo.Worktree
}

func (f fakeIndex) Repository(context.Context) (store.RepositoryRecord, error) {
	return store.RepositoryRecord{Facts: repo.Facts{WorktreeRoot: f.root}}, nil
}

func (f fakeIndex) Worktrees(context.Context, store.Page) ([]repo.Worktree, store.Cursor, error) {
	return f.wts, "", nil
}

// TestPublishIndexMapsEveryWorktreeToABriefing: a worktree with its own briefing file gets it, the others (merged and
// clean worktrees have no snapshot) get the default snapshot's, and a root with no briefing at all is left out.
func TestPublishIndexMapsEveryWorktreeToABriefing(t *testing.T) {
	base := t.TempDir()
	dir := t.TempDir()
	main, own, plain := filepath.Join(dir, "main"), filepath.Join(dir, "own"), filepath.Join(dir, "plain")
	for _, d := range []string{main, own, plain} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	id := "01900000-0000-7000-8000-000000000001"
	def := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "main"}
	ownKey := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: own}
	for _, k := range []store.SnapshotKey{def, ownKey} {
		if _, err := datadir.WriteBriefing(base, id, snapshotToken(k), "x\n"); err != nil {
			t.Fatal(err)
		}
	}
	rid, err := parseRepoID(id)
	if err != nil {
		t.Fatal(err)
	}
	env := &Env{
		RepoID: rid, Default: def, Files: &files.Files{},
		Index: fakeIndex{root: main, wts: []repo.Worktree{{Path: main, Main: true}, {Path: own}, {Path: plain}, {Path: filepath.Join(dir, "gone"), Prunable: true}}},
	}
	if err := publishIndex(t.Context(), env, base); err != nil {
		t.Fatal(err)
	}
	got := readIndex(t, base)
	realOf := func(p string) string { r, _ := filepath.EvalSymlinks(p); return r }
	defName, _ := datadir.BriefingFileName(id, snapshotToken(def))
	ownName, _ := datadir.BriefingFileName(id, snapshotToken(ownKey))
	want := map[string]string{realOf(main): defName, realOf(own): ownName, realOf(plain): defName}
	if len(got) != len(want) {
		t.Fatalf("index %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("index %v, want %v", got, want)
		}
	}
}

func TestNewestDecisionsFirstAndHint(t *testing.T) {
	b := briefing.Briefing{Decisions: []string{"decisions/a.md"}}
	newestDecisionsFirst(&b, []decisionDoc{{"decisions/a.md", 1}, {"decisions/c.md", 3}, {"decisions/b.md", 3}, {"decisions/d e.md", 9}})
	if got := strings.Join(b.Decisions, ","); got != "decisions/c.md,decisions/b.md,decisions/a.md" {
		t.Fatalf("decisions %s", got)
	}
	if !briefingExcluded("backend/x/testdata/adr.md") || !briefingExcluded("fixtures-demo/world/a.md") || briefingExcluded("decisions/a.md") {
		t.Fatal("exclusion wrong")
	}
	out := withToolsHint("header\nDecisions: x\n")
	if !strings.HasPrefix(out, "header\nPlumb tools") || !strings.HasSuffix(out, "Decisions: x\n") || len(out) > 1500 {
		t.Fatalf("hint placement: %q", out)
	}
}
