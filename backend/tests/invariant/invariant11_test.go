package invariant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// TestM2Invariant11NoLazyFetch is APP_DESIGN §15.3 #11: in a partial clone Plumb never fetches a missing object.
// The promisor remote is a script that logs every contact and fails; the origin's objects folder is also made
// unreadable. A cold ingest, the full history walk and the snapshot of the oldest commit must leave the log empty
// and mark missing blobs blob_unavailable. A positive control (a lazy fetch made by scratch git) must write to the
// log, or an empty log would prove nothing.
func TestM2Invariant11NoLazyFetch(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	origin := filepath.Join(root, "partialClone-origin")
	accessLog := testsupport.InstallLoggingPromisor(t, clone, origin)

	objects := filepath.Join(origin, ".git", "objects")
	if _, err := os.Stat(objects); err != nil {
		objects = filepath.Join(origin, "objects") // a bare origin
	}
	storetest.NoErr(t, os.Chmod(objects, 0), "chmod origin objects")
	t.Cleanup(func() { _ = os.Chmod(objects, 0o700) }) //nolint:gosec // G302: restoring a folder the test made unreadable.

	g := m2env.NewGit(t)
	r := g.OpenFresh(t, clone)
	ctx := t.Context()
	storetest.NoErr(t, r.Ingester.Ingest(ctx), "cold ingest")
	if r.Ingester.Counters().HistoryWalks == 0 {
		t.Fatal("the cold ingest did not walk history")
	}

	oldest := oldestCommit(t, r)
	storetest.NoErr(t, r.Ingester.SnapshotAtCommit(ctx, oldest), "SnapshotAtCommit")

	unavailable := 0
	var cur store.Cursor
	for {
		page, next, err := r.Reader.SnapshotFiles(ctx, store.SnapshotKey{Kind: store.SnapshotCommit, Name: oldest.String()}, store.Page{Cursor: cur, Limit: 500})
		storetest.NoErr(t, err, "SnapshotFiles")
		for i := range page {
			if page[i].Availability == repo.BlobUnavailable {
				unavailable++
			}
		}
		if next == "" {
			break
		}
		cur = next
	}
	if unavailable == 0 {
		t.Fatal("no blob_unavailable row in the oldest commit's snapshot")
	}
	requireEmptyLog(t, accessLog, "after the ingest, the history walk and the commit snapshot")

	// Positive control: make the OS and git allow a lazy fetch attempt and see the log grow.
	missing := missingObject(t, clone)
	res := testsupport.ScratchGitRun(t, clone, "cat-file", "-p", missing)
	data, err := os.ReadFile(accessLog) //nolint:gosec // G304: the sandbox log.
	if err != nil || len(data) == 0 {
		t.Fatalf("positive control: a lazy fetch of %s (exit %d: %s) wrote nothing to %s (%v); the audit cannot be trusted",
			missing, res.ExitCode, strings.TrimSpace(res.Stderr), accessLog, err)
	}
}

func requireEmptyLog(t *testing.T, path, when string) {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: the sandbox log.
	if err == nil && len(data) != 0 {
		t.Fatalf("the promisor was contacted %s:\n%s", when, data)
	}
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read %s: %v", path, err)
	}
}

// oldestCommit is the last commit the index lists (newest first).
func oldestCommit(t *testing.T, r *m2env.Repo) core.ObjectID {
	t.Helper()
	var last core.ObjectID
	var cur store.Cursor
	for {
		page, next, err := r.Reader.Commits(t.Context(), store.Page{Cursor: cur, Limit: 500})
		storetest.NoErr(t, err, "Commits")
		for i := range page {
			last = page[i].Commit.OID
		}
		if next == "" {
			return last
		}
		cur = next
	}
}

// missingObject is a blob the partial clone does not have, found by scratch git.
func missingObject(t *testing.T, clone string) string {
	t.Helper()
	res := testsupport.ScratchGitRun(t, clone, "rev-list", "--objects", "--all", "--missing=print")
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		if oid, ok := strings.CutPrefix(line, "?"); ok {
			return oid
		}
	}
	t.Fatalf("no missing object in %s (exit %d: %s)", clone, res.ExitCode, res.Stderr)
	return ""
}
