package integration

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// tinyGitRepo is a committed repository of a few documents and files: small enough to index in seconds even on a
// loaded machine (three daemons index it in each test).
func tinyGitRepo(t *testing.T) string {
	t.Helper()
	root := realDir(t, t.TempDir())
	files := map[string]string{
		"README.md":      "# Tiny\n\nSee [the design](docs/design.md) and `src/f1.c`.\n",
		"docs/design.md": "# Design\n\nThe sniffer polls the bus. Back to the [readme](../README.md).\n",
		"docs/notes.md":  "# Notes\n\nScratch notes about `src/f2.c`.\n",
		"src/f1.c":       "int f1(void) { return 1; }\n",
		"src/f2.c":       "int f2(void) { return 2; }\n",
	}
	testsupport.ScratchGit(t, root, "init", "-q", "-b", "main")
	for p, body := range files {
		storetest.NoErr(t, os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o750), "mkdir")
		storetest.NoErr(t, os.WriteFile(filepath.Join(root, p), []byte(body), 0o600), "write")
	}
	testsupport.ScratchGit(t, root, "add", "-A")
	testsupport.ScratchGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init")
	return root
}

// annotationsFixture is a daemon on a tiny git repository with one committed document verified by a
// person ("still true"), and the index settled on it.
type annotationsFixture struct {
	env      *daemontest.Env
	doc      store.DocumentRecord
	judg     store.JudgmentStore
	verified store.JudgmentID
}

func openAnnotations(t *testing.T) *annotationsFixture {
	t.Helper()
	root := tinyGitRepo(t)
	d := daemontest.OpenDaemon(t, daemontest.Config(t, testsupport.DataDir(t)))
	rt, err := d.Register(t.Context(), root)
	storetest.NoErr(t, err, "register the repository")
	daemontest.WaitIdle(t, rt)
	env := &daemontest.Env{Daemon: d, Repo: rt, Root: root}
	f := &annotationsFixture{env: env}
	recs, _, err := env.Repo.Readers().Documents.Documents(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "list documents")
	for i := range recs {
		if !recs[i].Origin.IsZero() {
			f.doc = recs[i]
			break
		}
	}
	if f.doc.UID.IsZero() {
		t.Fatalf("no committed document among %d", len(recs))
	}
	j, ok := env.Daemon.Ledger().(store.JudgmentStore)
	if !ok {
		t.Fatal("the daemon's ledger has no judgment store")
	}
	f.judg = j
	storetest.NoErr(t, j.UpdateJudgments(t.Context(), actor.LocalOwner(), func(tx store.JudgmentTx) error {
		var err error
		f.verified, err = tx.RecordVerification(env.Repo.ID(), &store.VerificationWrite{
			Doc: f.doc.UID, CommitOID: f.doc.Origin.String(), DocContentOID: strings.Repeat("a", 40), Note: "still true",
		})
		return err
	}), "record the verification")
	return f
}

// baseline is what the document's age is measured from in rt's default snapshot ("verification" when a person's
// verification counts).
func (f *annotationsFixture) baseline(t *testing.T, rt *daemon.RepoRuntime) store.BaselineKind {
	t.Helper()
	ix := rt.Index()
	snaps, _, err := ix.Snapshots(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "list snapshots")
	sr, err := recindex.NewScores(rt.IndexFile().DB(), rt.ID().String())
	storetest.NoErr(t, err, "score reader")
	for i := range snaps {
		if !snaps[i].Default {
			continue
		}
		rows, _, err := sr.DocScores(t.Context(), snaps[i].Key, store.Page{Limit: store.MaxLimit})
		storetest.NoErr(t, err, "doc scores")
		for _, r := range rows {
			if r.Doc == f.doc.UID {
				return r.BaselineKind
			}
		}
		t.Fatalf("no score row for %s", f.doc.UID)
	}
	t.Fatal("no default snapshot")
	return ""
}

// refresh re-derives the judgments' results and waits until the repository is idle again.
func refresh(t *testing.T, ctx context.Context, rt *daemon.RepoRuntime) {
	t.Helper()
	_, err := rt.RefreshL2(ctx)
	storetest.NoErr(t, err, "RefreshL2")
	daemontest.WaitIdle(t, rt)
}

func (f *annotationsFixture) verifications(t *testing.T, rt *daemon.RepoRuntime) []store.Verification {
	t.Helper()
	vs, _, err := f.judg.Verifications(t.Context(), rt.ID(), f.doc.UID, store.Page{})
	storetest.NoErr(t, err, "Verifications")
	return vs
}

// exportFile writes .plumb/annotations.json the way annotations.export does and returns its bytes.
func (f *annotationsFixture) exportFile(t *testing.T) []byte {
	t.Helper()
	ctx := t.Context()
	sr, ok := kit.As[store.LedgerSnapshotReader](f.env.Daemon.Ledger())
	if !ok {
		t.Fatal("the daemon's ledger has no snapshot reader")
	}
	led, err := sr.Snapshot(ctx, f.env.Repo.ID())
	storetest.NoErr(t, err, "ledger snapshot")
	file := annotations.Build(led, nil, f.env.Daemon.GeneratedBy())
	if len(file.Verifications) != 1 {
		t.Fatalf("the file would carry %d verifications, want 1", len(file.Verifications))
	}
	data, err := annotations.Encode(file)
	storetest.NoErr(t, err, "Encode")
	storetest.NoErr(t, f.env.Daemon.ExportAnnotations(ctx, actor.LocalOwner(), f.env.Repo.ID().String(), data), "ExportAnnotations")
	got, err := os.ReadFile(filepath.Join(f.env.Root, filepath.FromSlash(annotations.Path)))
	storetest.NoErr(t, err, "read the written file")
	if !bytes.Equal(got, data) {
		t.Fatal("the file on disk is not what was exported")
	}
	return got
}

// (1) Verify a document, export the annotations, wipe the ledger's row, re-index: the document is verified from
// the file alone. Take the file away and it is not.
func TestAnnotationsFileRoundTripVerifiesFromTheFile(t *testing.T) {
	f := openAnnotations(t)
	ctx := t.Context()
	rt := f.env.Repo
	refresh(t, ctx, rt)
	if k := f.baseline(t, rt); k != store.BaselineVerification {
		t.Fatalf("after verifying: baseline %s, want verification", k)
	}
	f.exportFile(t)

	storetest.NoErr(t, f.judg.UpdateJudgments(ctx, actor.LocalOwner(), func(tx store.JudgmentTx) error { return tx.Undo(f.verified) }), "wipe the ledger row")
	if n := len(f.verifications(t, rt)); n != 0 {
		t.Fatalf("the ledger still holds %d verifications", n)
	}
	refresh(t, ctx, rt)
	if k := f.baseline(t, rt); k != store.BaselineVerification {
		t.Fatalf("with only the file: baseline %s, want verification", k)
	}

	path := filepath.Join(f.env.Root, filepath.FromSlash(annotations.Path))
	moved := path + ".away"
	storetest.NoErr(t, os.Rename(path, moved), "move the file away")
	refresh(t, ctx, rt)
	if k := f.baseline(t, rt); k == store.BaselineVerification {
		t.Fatal("still verified with neither the ledger row nor the file")
	}
	storetest.NoErr(t, os.Rename(moved, path), "put the file back")
	refresh(t, ctx, rt)
	if k := f.baseline(t, rt); k != store.BaselineVerification {
		t.Fatalf("file put back: baseline %s, want verification", k)
	}
}

// (2) Remove the repository and add the same folder again: the judgment is the same row, the shared file is
// untouched, and the document is verified again.
func TestAnnotationsReAddKeepsJudgments(t *testing.T) {
	f := openAnnotations(t)
	ctx := t.Context()
	id := f.env.Repo.ID()
	before := f.exportFile(t)

	_, err := f.env.Daemon.RemoveRepo(ctx, id.String())
	storetest.NoErr(t, err, "RemoveRepo")
	again, _, already, err := f.env.Daemon.AddRepo(ctx, f.env.Root)
	storetest.NoErr(t, err, "AddRepo")
	if again != id.String() || already {
		t.Fatalf("re-added as %s (already added %v), want the removed id %s", again, already, id)
	}
	rt, err := f.env.Daemon.Register(ctx, f.env.Root)
	storetest.NoErr(t, err, "Register")
	daemontest.WaitIdle(t, rt)
	refresh(t, ctx, rt)

	vs := f.verifications(t, rt)
	if len(vs) != 1 || vs[0].ID != f.verified || vs[0].Note != "still true" {
		t.Fatalf("verifications after the re-add = %+v, want the one recorded before (%s)", vs, f.verified)
	}
	if k := f.baseline(t, rt); k != store.BaselineVerification {
		t.Fatalf("after the re-add: baseline %s, want verification", k)
	}
	after, err := os.ReadFile(filepath.Join(f.env.Root, filepath.FromSlash(annotations.Path)))
	storetest.NoErr(t, err, "read the shared file")
	if !bytes.Equal(before, after) {
		t.Fatal("removing and re-adding the repository changed the shared file")
	}
}

// (3) ledger.export, a fresh data directory, the same folder registered there, ledger.import: the judgment is
// back, the document is verified, and importing again changes nothing.
func TestAnnotationsLedgerMovesToAFreshDataDir(t *testing.T) {
	f := openAnnotations(t)
	ctx := t.Context()
	out := filepath.Join(t.TempDir(), "judgments.jsonl")
	st, err := f.env.Daemon.ExportLedger(ctx, out, false)
	storetest.NoErr(t, err, "ExportLedger")
	if st.Rows == 0 || st.Repos != 1 {
		t.Fatalf("export stats %+v: want rows from one repository", st)
	}

	cfg := daemontest.Config(t, t.TempDir())
	fresh := daemontest.OpenDaemon(t, cfg)
	rt, err := fresh.Register(ctx, f.env.Root)
	storetest.NoErr(t, err, "register the same folder in the fresh data dir")
	daemontest.WaitIdle(t, rt)
	if n := len(f.verifications(t, rt)); n != 0 {
		t.Fatalf("the fresh ledger already holds %d verifications", n)
	}
	if k := f.baseline(t, rt); k == store.BaselineVerification {
		t.Fatal("verified in a fresh data dir before the import")
	}

	res, err := fresh.ImportLedger(ctx, actor.LocalOwner(), out, false)
	storetest.NoErr(t, err, "ImportLedger")
	if res.Imported == 0 || len(res.Conflicts) != 0 || len(res.UnmatchedRepos) != 0 {
		t.Fatalf("import result %+v: want rows imported, no conflicts, no unmatched repositories", res)
	}
	daemontest.WaitIdle(t, rt)
	refresh(t, ctx, rt)

	fj, ok := fresh.Ledger().(store.JudgmentStore)
	if !ok {
		t.Fatal("the fresh daemon's ledger has no judgment store")
	}
	vs, _, err := fj.Verifications(ctx, rt.ID(), f.doc.UID, store.Page{})
	storetest.NoErr(t, err, "Verifications")
	if len(vs) != 1 || vs[0].Note != "still true" {
		t.Fatalf("verifications after the import = %+v, want the one from the other Mac", vs)
	}
	if k := f.baseline(t, rt); k != store.BaselineVerification {
		t.Fatalf("after the import: baseline %s, want verification", k)
	}

	again, err := fresh.ImportLedger(ctx, actor.LocalOwner(), out, false)
	storetest.NoErr(t, err, "second ImportLedger")
	if again.Imported != 0 || again.Unchanged == 0 {
		t.Fatalf("second import %+v: want nothing imported, rows unchanged", again)
	}
}
