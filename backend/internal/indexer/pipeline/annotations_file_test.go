package pipeline_test

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/annotations"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
)

// §9.5 end to end through the indexer: verify one document, write the shared file from the ledger, delete the
// ledger's verification, re-derive: the document is still verified, now from the file. Then the ledger wins: a
// newer verification in the ledger is the one the checks use, not the file's.
func TestAnnotationFileIsAnInputAndTheLedgerWins(t *testing.T) {
	t.Parallel()
	clk := clock.Fixed(storetest.Epoch)
	root := tinyRepo(t)
	e := m3env.Open(t, root, m3env.Options{Clock: clk, WithLedger: true})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Clock: clk, FailFast: true,
		// as_of after the judgments, so the day boundary filters none of them out
		AsOf: func() int64 { return storetest.Epoch.Add(24 * time.Hour).UnixMilli() },
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")

	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	db := x.DB().Readers()
	var docID string
	storetest.NoErr(t, db.QueryRowContext(t.Context(),
		`SELECT doc_id FROM snapshot_documents WHERE path = 'docs/design.md' LIMIT 1`).Scan(&docID), "doc id of docs/design.md")
	uid, err := core.ParseDocUID(docID)
	storetest.NoErr(t, err, "ParseDocUID")
	baseline := func() (kind, commit string) {
		t.Helper()
		var c *string
		storetest.NoErr(t, db.QueryRowContext(t.Context(), `SELECT s.baseline_kind, s.baseline_commit_oid FROM doc_scores s
			JOIN snapshots n ON n.id = s.snapshot_id WHERE s.doc_id = ? AND n.is_default = 1`, docID).Scan(&kind, &c), "doc score")
		if c != nil {
			commit = *c
		}
		return kind, commit
	}
	if k, _ := baseline(); k == "verification" {
		t.Fatal("docs/design.md is verified before anyone verified it")
	}

	git := func(args ...string) string {
		return strings.TrimSpace(testsupport.ScratchGit(t, root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...))
	}
	first := git("rev-parse", "HEAD")
	js, err := recledger.NewJudgments(e.Ledger, clk, ids.NewV7(clk, rand.Reader))
	storetest.NoErr(t, err, "NewJudgments")
	verify := func(commit string) store.JudgmentID {
		t.Helper()
		var id store.JudgmentID
		storetest.NoErr(t, js.UpdateJudgments(t.Context(), actor.LocalOwner(), func(tx store.JudgmentTx) error {
			id, err = tx.RecordVerification(e.ID, &store.VerificationWrite{Doc: uid, CommitOID: commit, DocContentOID: strings.Repeat("a", 40)})
			return err
		}), "RecordVerification")
		return id
	}
	judged := verify(first)
	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 after the verification")
	if k, c := baseline(); k != "verification" || c != first {
		t.Fatalf("after verifying: baseline %s %s, want verification %s", k, c, first)
	}

	// Export: the file the ledger gives, written as annotations.export writes it.
	snaps, err := recledger.NewSnapshots(e.Files.Ledger())
	storetest.NoErr(t, err, "NewSnapshots")
	led, err := snaps.Snapshot(t.Context(), e.ID)
	storetest.NoErr(t, err, "ledger snapshot")
	f := annotations.Build(led, nil, "Plumb test")
	if len(f.Verifications) != 1 || f.Verifications[0].DocUID != docID {
		t.Fatalf("file verifications %+v, want the one of %s", f.Verifications, docID)
	}
	data, err := annotations.Encode(f)
	storetest.NoErr(t, err, "Encode")
	storetest.NoErr(t, annotations.WriteFile(root, data), "WriteFile")

	// Delete the ledger row (Undo removes it): the file still says verified.
	storetest.NoErr(t, js.UpdateJudgments(t.Context(), actor.LocalOwner(), func(tx store.JudgmentTx) error {
		return tx.Undo(judged)
	}), "Undo")
	led, err = snaps.Snapshot(t.Context(), e.ID)
	storetest.NoErr(t, err, "ledger snapshot after undo")
	if n := len(led.Rows().Verifications); n != 0 {
		t.Fatalf("the ledger still holds %d verifications", n)
	}
	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 with the file only")
	if k, c := baseline(); k != "verification" || c != first {
		t.Fatalf("from the file: baseline %s %s, want verification %s", k, c, first)
	}

	// Without the file the verification is gone: the file was what carried it.
	storetest.NoErr(t, os.Rename(filepath.Join(root, annotations.Path), filepath.Join(root, ".plumb", "moved.json")), "move the file away")
	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 without the file")
	if k, _ := baseline(); k == "verification" {
		t.Fatal("still verified with neither the ledger row nor the file")
	}
	storetest.NoErr(t, os.Rename(filepath.Join(root, ".plumb", "moved.json"), filepath.Join(root, annotations.Path)), "put the file back")

	// The ledger wins: a verification against a later commit in the ledger is the one used, the file's is not.
	storetest.NoErr(t, os.WriteFile(filepath.Join(root, "src/f1.c"), []byte("int f1(void) { return 11; }\n"), 0o600), "change code")
	git("commit", "-q", "-am", "later")
	second := git("rev-parse", "HEAD")
	storetest.NoErr(t, p.Cold(t.Context()), "index the new commit")
	verify(second)
	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 with ledger and file")
	if k, c := baseline(); k != "verification" || c != second {
		t.Fatalf("ledger and file: baseline %s %s, want the ledger's verification %s", k, c, second)
	}
}
