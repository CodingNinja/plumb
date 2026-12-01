package integration

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/git/discovery"
	"plumb.app/backend/internal/indexer/locator"
	"plumb.app/backend/internal/indexer/registry"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// TestM2RelocateWithoutReindex: a repository whose folder is renamed is found again under the same id, and the
// index follows with a root path update only: no commit is walked or written again.
func TestM2RelocateWithoutReindex(t *testing.T) {
	root := realDir(t, testsupport.Sandbox(t, "small", "telltale"))
	old := filepath.Join(root, "telltale")
	g := m2env.NewGit(t)
	f := openFiles(t, newLayout(t))
	clk := storetest.NewClock(storetest.Epoch)
	led, err := recledger.New(f.Ledger())
	storetest.NoErr(t, err, "ledger store")
	feed, err := infra.NewChangeFeed(t.Context(), f.Ledger(), ids.NewV7(clk, rand.Reader))
	storetest.NoErr(t, err, "NewChangeFeed")
	reg, err := registry.New(registry.Deps{Store: led, Facts: discovery.NewFactsReader(g.Pool.ForRepo()), IDs: ids.NewV7(clk, rand.Reader), Clock: clk})
	storetest.NoErr(t, err, "registry.New")
	who := actor.Actor{Org: "org-1", Subject: "user:ada", Kind: actor.Human}

	added, err := reg.Add(t.Context(), who, old)
	storetest.NoErr(t, err, "Add")
	idx, err := f.Index(t.Context(), added.ID)
	storetest.NoErr(t, err, "Index")
	r := g.Open(t, old, idx.DB(), added.ID)
	storetest.NoErr(t, r.Ingester.Ingest(t.Context()), "cold ingest")
	cursor, err := feed.Head(t.Context()) // the add is already indexed; only later feed rows matter
	storetest.NoErr(t, err, "Head")
	countsBefore, err := r.Reader.Counts(t.Context())
	storetest.NoErr(t, err, "Counts")
	walksBefore := r.Ingester.Counters()
	commitsBefore := pages(t, 100, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return r.Reader.Commits(t.Context(), p)
	})

	sub := watchAndArm(t, &change.Target{Repo: added.ID, Roots: []string{old}, CommonDir: filepath.Join(old, ".git")})
	renamed := filepath.Join(root, "telltale-renamed")
	storetest.NoErr(t, os.Rename(old, renamed), "rename the folder")
	jobs := collect(t, sub, jobDeadline, "RootChanged", func(js []change.Job) bool { return countKind(js, change.Relocate) > 0 })
	t.Logf("the change source reported the move with %d jobs", len(jobs))

	res, err := reg.Resolve(t.Context(), who, added.ID)
	storetest.NoErr(t, err, "Resolve")
	if res.Status == locator.StatusMissing {
		t.Skipf("no bookmark on this platform (locator %s): the folder is reported missing and the row kept; the move half needs a bookmark", added.Locator.Kind)
	}
	if res.Status != locator.StatusMoved || res.PreviousPath != old || res.Repository.ID != added.ID {
		t.Fatalf("Resolve = %+v, want moved from %s with id %s", res, old, added.ID)
	}

	var updated []string
	_, handed, err := applyRelocations(t.Context(), feed, led, cursor, func(_ ids.ID, newRoot string) error {
		updated = append(updated, newRoot)
		return r.Ingester.UpdateRootPath(t.Context(), newRoot)
	})
	storetest.NoErr(t, err, "applyRelocations")
	if handed != 1 || len(updated) != 1 || realDir(t, updated[0]) != renamed {
		t.Fatalf("relocations handed over %d, paths %v, want one for %s", handed, updated, renamed)
	}

	rec, err := r.Reader.Repository(t.Context())
	storetest.NoErr(t, err, "Repository")
	if realDir(t, rec.Facts.WorktreeRoot) != renamed {
		t.Fatalf("index root_path %s, want %s", rec.Facts.WorktreeRoot, renamed)
	}
	countsAfter, err := r.Reader.Counts(t.Context())
	storetest.NoErr(t, err, "Counts")
	if countsAfter != countsBefore {
		t.Fatalf("counts changed: %+v then %+v", countsBefore, countsAfter)
	}
	commitsAfter := pages(t, 100, func(p store.Page) ([]store.StoredCommit, store.Cursor, error) {
		return r.Reader.Commits(t.Context(), p)
	})
	if len(commitsAfter) != len(commitsBefore) {
		t.Fatalf("commit rows %d then %d", len(commitsBefore), len(commitsAfter))
	}
	for i := range commitsBefore {
		if commitsBefore[i].Commit.OID != commitsAfter[i].Commit.OID {
			t.Fatalf("commit %d changed: %s then %s", i, commitsBefore[i].Commit.OID, commitsAfter[i].Commit.OID)
		}
	}
	if got := r.Ingester.Counters(); got != walksBefore {
		t.Fatalf("the walk counter moved: %+v then %+v", walksBefore, got)
	}
}
