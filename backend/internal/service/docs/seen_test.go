package docs_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

func person() *gen.Principal {
	return &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser, OrgID: "local", Scopes: []string{}}
}

func agent() *gen.Principal {
	return &gen.Principal{SubjectID: "agent:claude", Kind: gen.PrincipalKindAgent, OrgID: "local", ActingFor: "user:local", Scopes: []string{}}
}

// getAs is documents.get for README.md called by who.
func (h *harness) getAs(who *gen.Principal, scope map[string]any) *gen.DocumentDetail {
	h.t.Helper()
	raw, err := json.Marshal(map[string]any{"scope": scope, "path": "README.md"})
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[gen.MethodDocumentsGet](h.t.Context(), who, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		h.t.Fatalf("documents.get: %v", err)
	}
	d, ok := res.(*gen.DocumentDetail)
	if !ok {
		h.t.Fatalf("documents.get returned %T", res)
	}
	return d
}

// seenMarks is the inbox_marks rows of the repository's ledger.
func (h *harness) seenMarks() map[string]string {
	h.t.Helper()
	rd, ok := h.env.Daemon.Ledger().(store.LedgerSnapshotReader)
	if !ok {
		h.t.Fatal("the ledger does not read snapshots")
	}
	snap, err := rd.Snapshot(h.t.Context(), h.env.Repo.ID())
	if err != nil {
		h.t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range snap.Rows().InboxMarks {
		out[m.ActorID+"|"+m.DocID] = m.SeenContentOID
	}
	return out
}

// TestSeenMarkIsAPersonsReadOnlyAndFollowsChanges uses one indexed repository for all its steps: opening one costs
// most of the time.
func TestSeenMarkIsAPersonsReadOnlyAndFollowsChanges(t *testing.T) {
	h := newHarness(t)
	scope := h.scope("default")
	// An agent's read (MCP, a script) writes nothing.
	d := h.getAs(agent(), scope)
	if got := h.seenMarks(); len(got) != 0 {
		t.Fatalf("an agent's read wrote %v", got)
	}
	// A person's read writes one row: their subject, the document, the content they saw.
	h.getAs(person(), scope)
	want := map[string]string{"user:local|" + d.DocUID: d.ContentOid}
	got := h.seenMarks()
	if len(got) != 1 || got["user:local|"+d.DocUID] != d.ContentOid {
		t.Fatalf("inbox marks = %v, want %v", got, want)
	}
	// Opening the same content again leaves the mark alone.
	h.getAs(person(), scope)
	if got := h.seenMarks(); len(got) != 1 {
		t.Fatalf("a second read left %v", got)
	}

	// An edit makes the content differ: until the person reads it again the mark names the old content (so it is
	// new to them again), and reading it moves the mark.
	wt := h.scope("working_tree")
	first := h.getAs(person(), wt)

	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(h.env.Root, "README.md"), []byte("# Changed\n\nSomething new to read.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)

	if got := h.seenMarks()["user:local|"+first.DocUID]; got != first.ContentOid {
		t.Fatalf("mark before the second read = %q, want the first content %q", got, first.ContentOid)
	}
	second := h.getAs(person(), wt)
	if second.ContentOid == first.ContentOid {
		t.Fatalf("the edit did not change the content (%s)", second.ContentOid)
	}
	if got := h.seenMarks()["user:local|"+first.DocUID]; got != second.ContentOid {
		t.Fatalf("mark after the second read = %q, want %q", got, second.ContentOid)
	}
}
