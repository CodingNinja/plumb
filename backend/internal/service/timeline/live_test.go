package timeline_test

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/watch"
)

// liveHarness runs a daemon with live updates over a sandbox copy of the fixture.
func liveHarness(t *testing.T) *harness {
	t.Helper()
	if err := watch.Default().Available(); err != nil {
		t.Skipf("no watch backend in this build: %v", err)
	}
	root := daemontest.SandboxCopy(t, fixture)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	// The stores keep the fixed test clock; the planner's debounce needs time that moves.
	cfg.Watch = daemon.Live(daemon.LiveOptions{Clock: clock.System{}})
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	daemontest.WaitIdle(t, rt)
	return harnessOn(t, &daemontest.Env{Daemon: d, Repo: rt, Root: root, Config: cfg})
}

func TestEditAndCommitEmitTimelineEntries(t *testing.T) {
	h := liveHarness(t)
	scope := `{"repo_id":"` + h.env.Repo.ID().String() + `","kind":"working_tree"}`
	cl := h.serve()
	sub := cl.subscribe("c", "repo.changes", `{"scope":`+scope+`}`)
	snap, _ := sub.Result["snapshot"].(map[string]any)
	entries, _ := snap["entries"].([]any)
	if len(entries) == 0 {
		t.Fatalf("repo.changes snapshot has no entries: %v", snap)
	}
	if first, _ := entries[0].(map[string]any); first["kind"] != "commit" {
		t.Fatalf("a clean sandbox starts with a commit entry, got %v", first)
	}
	subID, _ := sub.Result["sub"].(string)

	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(h.env.Root, "README.md"), []byte("# Edited while watched\n\nA new paragraph.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The working tree's entry arrives as soon as the index has the edit (30 s at most).
	ev := cl.waitEvent(subID, gen.EventKindTimelineEntryAddedV1)
	if ev.Params.Data["kind"] != "working_tree" || ev.Params.Data["entry_id"] != "working_tree" {
		t.Fatalf("first event %v, want the working tree entry", ev.Params.Data)
	}
	docs, _ := ev.Params.Data["docs"].([]any)
	if len(docs) != 1 || docs[0].(map[string]any)["path"] != "README.md" || docs[0].(map[string]any)["change"] != "modified" {
		t.Fatalf("working tree docs %v, want README.md modified", docs)
	}

	// Committing it makes a commit entry; the working tree is clean again.
	testsupport.ScratchGit(t, h.env.Root, "add", "README.md")
	testsupport.ScratchGit(t, h.env.Root, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-m", "Edit the readme")
	var sawCommit bool
	for range 4 {
		ev = cl.waitEvent(subID, gen.EventKindTimelineEntryAddedV1)
		if ev.Params.Data["kind"] == "commit" {
			c, _ := ev.Params.Data["commit"].(map[string]any)
			if c["subject"] != "Edit the readme" {
				t.Fatalf("commit entry %v", ev.Params.Data)
			}
			sawCommit = true
			break
		}
	}
	if !sawCommit {
		t.Fatal("no commit entry for the new commit")
	}
}
