package integration

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// plainView is what an index of a plain folder says, without ids (an id carries the repository's own).
type plainView struct {
	docs     []string // path + content oid, sorted
	findings []string // rule + subject path, sorted
}

func viewOf(t *testing.T, env *daemontest.Env) plainView {
	t.Helper()
	rd := env.Repo.Readers()
	snaps := pageAll(t, "snapshots", func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return rd.Index.Snapshots(t.Context(), p) })
	if len(snaps) != 1 || snaps[0].Key.Kind != store.SnapshotFolder {
		t.Fatalf("snapshots = %+v, want the one folder snapshot", snaps)
	}
	key := snaps[0].Key
	var v plainView
	docs := pageAll(t, "documents", func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return rd.Documents.SnapshotDocuments(t.Context(), key, p)
	})
	for i := range docs {
		v.docs = append(v.docs, docs[i].Path.String()+" "+docs[i].Content.String())
	}
	fr, ok := kit.As[store.FindingReader](env.Repo.Index())
	if !ok {
		t.Fatal("the index has no findings reader")
	}
	findings := pageAll(t, "findings", func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return fr.Findings(t.Context(), key, store.FindingFilter{}, p)
	})
	for i := range findings {
		v.findings = append(v.findings, findings[i].Rule.String()+" "+findings[i].Title)
	}
	slices.Sort(v.docs)
	slices.Sort(v.findings)
	return v
}

func editPlain(t *testing.T, root string) {
	t.Helper()
	//plumblint:ignore repowrite the test edits its own generated folder, as a user would
	if err := os.WriteFile(filepath.Join(root, "docs", "plan.md"), []byte("# Plan\n\nNow it links to [nowhere](missing.md) and the [guide](guide.md).\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "notes", "ideas.md")); err != nil {
		t.Fatal(err)
	}
	//plumblint:ignore repowrite the test edits its own generated folder, as a user would
	if err := os.WriteFile(filepath.Join(root, "notes", "more.md"), []byte("# More\n\nSee [the README](../README.md).\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestPlainFolderIncrementalEqualsCold is the §10.0 invariant on a plain folder: an index that was edited and
// reconciled holds what a cold index of the edited folder holds (documents, contents, findings), with the snapshot's
// rows being the working tree, with no commit anywhere.
func TestPlainFolderIncrementalEqualsCold(t *testing.T) {
	edited := daemontest.OpenPlain(t)
	first := viewOf(t, edited)
	if len(first.docs) != 4 || len(first.findings) == 0 {
		t.Fatalf("cold index of the plain folder: %d documents, %d findings; want 4 documents and some findings", len(first.docs), len(first.findings))
	}
	editPlain(t, edited.Root)
	if _, err := edited.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, edited.Repo)
	got := viewOf(t, edited)

	cold := daemontest.OpenPlainAt(t, func(root string) { editPlain(t, root) })
	want := viewOf(t, cold)
	if !slices.Equal(got.docs, want.docs) {
		t.Errorf("documents after edit+reconcile:\n%v\ncold index of the edited folder:\n%v", got.docs, want.docs)
	}
	if !slices.Equal(got.findings, want.findings) {
		t.Errorf("findings after edit+reconcile:\n%v\ncold index of the edited folder:\n%v", got.findings, want.findings)
	}
	if slices.Equal(first.findings, got.findings) {
		t.Errorf("the edit changed no finding: the test does not exercise the incremental path (%v)", got.findings)
	}
	commits, _, err := edited.Repo.Readers().Index.Commits(t.Context(), store.Page{Limit: 1})
	if err != nil || len(commits) != 0 {
		t.Errorf("a plain folder has %d commits (err %v), want none", len(commits), err)
	}
}
