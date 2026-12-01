package docs_test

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

func TestEditingADocumentEmitsContentChanged(t *testing.T) {
	h := liveHarness(t)
	wt := h.scope("working_tree")
	d := h.get(map[string]any{"scope": wt, "path": "README.md"})
	scope := `{"repo_id":"` + h.env.Repo.ID().String() + `","kind":"working_tree"}`
	cl := h.serve()

	det := cl.subscribe("d", "documents.detail", `{"scope":`+scope+`,"doc_uid":"`+d.DocUID+`"}`)
	lst := cl.subscribe("l", "documents.list", `{"scope":`+scope+`}`)
	snap, _ := det.Result["snapshot"].(map[string]any)
	if snap["doc_uid"] != d.DocUID || snap["content_oid"] != d.ContentOid {
		t.Fatalf("documents.detail snapshot %v is not documents.get's result", snap)
	}
	if items, _ := lst.Result["snapshot"].(map[string]any)["items"].([]any); len(items) == 0 {
		t.Fatalf("documents.list snapshot has no rows: %v", lst.Result["snapshot"])
	}
	detSub, _ := det.Result["sub"].(string)
	lstSub, _ := lst.Result["sub"].(string)

	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(h.env.Root, "README.md"), []byte("# Edited while watched\n\nA new paragraph, so the content differs.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The detail topic and the list topic each report the edit (returns as soon as it arrives, 30 s at most).
	ev := cl.waitEvent(detSub, gen.EventKindDocumentContentChangedV1)
	if ev.Params.Data["doc_uid"] != d.DocUID || ev.Params.Data["content_oid"] == d.ContentOid {
		t.Fatalf("document.content_changed %v, want a new content oid of %s", ev.Params.Data, d.DocUID)
	}
	ev = cl.waitEvent(lstSub, gen.EventKindDocumentListedV1)
	for ev.Params.Data["doc_uid"] != d.DocUID {
		ev = cl.waitEvent(lstSub, gen.EventKindDocumentListedV1)
	}
	if ev.Params.Data["title"] != "Edited while watched" {
		t.Fatalf("document.listed %v, want the new title", ev.Params.Data)
	}
}
