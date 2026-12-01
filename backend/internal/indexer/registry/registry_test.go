package registry_test

import (
	"bytes"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/discovery"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/indexer/locator"
	"plumb.app/backend/internal/indexer/registry"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// recordingSource is an ids.Source that remembers what it issued.
type recordingSource struct {
	mu     sync.Mutex
	inner  ids.Source
	issued []ids.ID
}

func (s *recordingSource) New() ids.ID {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.inner.New()
	s.issued = append(s.issued, id)
	return id
}

type fixture struct {
	reg  *registry.Registry
	feed store.ChangeFeed
	ids  *recordingSource
	clk  *storetest.Clock
	who  actor.Actor
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	out, err := filepath.EvalSymlinks(p)
	storetest.NoErr(t, err, "EvalSymlinks")
	return out
}

func gitExe(t *testing.T) contract.Executable {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real-git tests run on unix")
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	out, err := exec.CommandContext(t.Context(), path, "--version").Output() //nolint:gosec // G204: the git on PATH, fixed arguments.
	storetest.NoErr(t, err, "git --version")
	v, err := contract.ParseVersion(string(out))
	storetest.NoErr(t, err, "ParseVersion")
	if v.Compare(contract.MinimumSupported) < 0 {
		t.Skipf("git %s is older than %s", v, contract.MinimumSupported)
	}
	return contract.Executable{Path: path, Version: v}
}

func open(t *testing.T) *fixture {
	t.Helper()
	return openWith(t, nil)
}

// openWith is open with the ledger store passed through wrap (when not nil) before the registry gets it.
func openWith(t *testing.T, wrap func(store.LedgerStore) store.LedgerStore) *fixture {
	t.Helper()
	exe := gitExe(t)
	env := testsupport.ScratchEnv(t)
	pool, err := runner.NewPool(runner.Config{Git: exe, Environ: func() []string { return env }})
	storetest.NoErr(t, err, "NewPool")

	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	st, err := recledger.New(db)
	storetest.NoErr(t, err, "New ledger")
	src := &recordingSource{inner: ids.NewV7(clk, rand.Reader)}
	feed, err := infra.NewChangeFeed(t.Context(), db, ids.NewV7(clk, rand.Reader))
	storetest.NoErr(t, err, "NewChangeFeed")
	var ls store.LedgerStore = st
	if wrap != nil {
		ls = wrap(st)
	}
	reg, err := registry.New(registry.Deps{Store: ls, Facts: discovery.NewFactsReader(pool.ForRepo()), IDs: src, Clock: clk})
	storetest.NoErr(t, err, "registry.New")
	who := actor.Actor{Org: "org-1", Subject: "user:ada", Kind: actor.Human}
	return &fixture{reg: reg, feed: feed, ids: src, clk: clk, who: who}
}

func (f *fixture) feedRows(t *testing.T) []store.Change {
	t.Helper()
	rows, _, err := f.feed.Since(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Since")
	return rows
}

func (f *fixture) wantRows(t *testing.T, id repo.RepoID, ops ...store.ChangeOp) {
	t.Helper()
	var have []store.ChangeOp
	rows := f.feedRows(t)
	for i := range rows {
		c := &rows[i]
		if c.EntityKind != "repository" || c.EntityID != id.String() || c.RepoID != id.String() {
			continue
		}
		if c.OrgID != string(f.who.Org) || c.ActorID != string(f.who.Subject) {
			t.Errorf("feed row %+v: org and actor do not match %+v", *c, f.who)
		}
		have = append(have, c.Op)
	}
	if !slices.Equal(have, ops) {
		t.Fatalf("feed ops for %s = %v, want %v", id, have, ops)
	}
}

func TestAddGitRepository(t *testing.T) {
	t.Parallel()
	f := open(t)
	root := realPath(t, testsupport.Sandbox(t, "small", "telltale")) + "/telltale"
	// Adding from a subfolder registers the repository root.
	sub := filepath.Join(root, ".git")
	got, err := f.reg.Add(t.Context(), f.who, sub)
	storetest.NoErr(t, err, "Add")
	if len(f.ids.issued) != 1 || got.ID != f.ids.issued[0] {
		t.Fatalf("id %s was not issued by the injected source (issued %v)", got.ID, f.ids.issued)
	}
	if got.RootPath != root || got.DisplayName != "telltale" || got.OrgID != f.who.Org {
		t.Fatalf("added %+v, want root %s, name telltale, org %s", got, root, f.who.Org)
	}
	if !got.AddedAt.Equal(storetest.Epoch) || !got.QuietStartUntil.Equal(storetest.Epoch.Add(7*24*time.Hour)) {
		t.Fatalf("added_at %v quiet_start_until %v", got.AddedAt, got.QuietStartUntil)
	}
	if !got.Locator.Kind.Valid() || got.Locator.Kind == repo.LocatorPathOnly {
		t.Fatalf("locator %q", got.Locator.Kind)
	}
	stored, err := f.reg.Get(t.Context(), got.ID)
	storetest.NoErr(t, err, "Get")
	if stored.RootPath != root || stored.Locator.Kind != got.Locator.Kind || !bytes.Equal(stored.Locator.Data, got.Locator.Data) {
		t.Fatalf("stored %+v differs from the returned %+v", stored, got)
	}
	f.wantRows(t, got.ID, store.OpUpsert)
}

func TestAddPlainFolder(t *testing.T) {
	t.Parallel()
	f := open(t)
	dir := realPath(t, t.TempDir())
	got, err := f.reg.Add(t.Context(), f.who, dir)
	storetest.NoErr(t, err, "Add")
	if got.RootPath != dir || got.DisplayName != filepath.Base(dir) {
		t.Fatalf("added %+v, want root %s", got, dir)
	}
}

func TestAddRejects(t *testing.T) {
	t.Parallel()
	f := open(t)
	file := filepath.Join(t.TempDir(), "file.txt")
	storetest.NoErr(t, os.WriteFile(file, []byte("x"), 0o600), "write")
	for name, path := range map[string]string{"missing": filepath.Join(t.TempDir(), "nope"), "file": file} {
		if _, err := f.reg.Add(t.Context(), f.who, path); err == nil {
			t.Errorf("Add accepted a %s path", name)
		}
	}
	if len(f.feedRows(t)) != 0 {
		t.Fatal("a refused add wrote a feed row")
	}
}

func TestRemoveAndList(t *testing.T) {
	t.Parallel()
	f := open(t)
	var added []store.Repository
	for range 3 {
		r, err := f.reg.Add(t.Context(), f.who, t.TempDir())
		storetest.NoErr(t, err, "Add")
		added = append(added, r)
		f.clk.Advance(time.Second)
	}
	storetest.NoErr(t, f.reg.Remove(t.Context(), f.who, added[1].ID), "Remove")
	storetest.IsErr(t, f.reg.Remove(t.Context(), f.who, added[1].ID), store.ErrNotFound, "Remove twice")
	got, next, err := f.reg.List(t.Context(), store.Page{})
	storetest.NoErr(t, err, "List")
	if next != "" || len(got) != 2 || got[0].ID != added[0].ID || got[1].ID != added[2].ID {
		t.Fatalf("list = %v (cursor %q), want repositories 0 and 2", got, next)
	}
	// Remove touches only the ledger row: the folder stays.
	if _, err := os.Stat(added[1].RootPath); err != nil {
		t.Fatalf("Remove touched the folder: %v", err)
	}
	f.wantRows(t, added[1].ID, store.OpUpsert, store.OpDelete)
}

func TestResolveUnchanged(t *testing.T) {
	t.Parallel()
	f := open(t)
	r, err := f.reg.Add(t.Context(), f.who, t.TempDir())
	storetest.NoErr(t, err, "Add")
	res, err := f.reg.Resolve(t.Context(), f.who, r.ID)
	storetest.NoErr(t, err, "Resolve")
	if res.Status != locator.StatusOK || res.Repository.RootPath != r.RootPath {
		t.Fatalf("resolve = %+v, want ok at %s", res, r.RootPath)
	}
	f.wantRows(t, r.ID, store.OpUpsert) // the add only
}

func TestResolveMovedRepo(t *testing.T) {
	t.Parallel()
	f := open(t)
	parent := realPath(t, testsupport.Sandbox(t, "edge", "movedRepo"))
	old := filepath.Join(parent, "movedRepo")
	r, err := f.reg.Add(t.Context(), f.who, old)
	storetest.NoErr(t, err, "Add")
	renamed := filepath.Join(parent, "movedRepo-renamed")
	storetest.NoErr(t, os.Rename(old, renamed), "rename")

	res, err := f.reg.Resolve(t.Context(), f.who, r.ID)
	storetest.NoErr(t, err, "Resolve")
	t.Logf("locator kind: %s", r.Locator.Kind)
	if r.Locator.Kind == repo.LocatorFileID {
		// A file id cannot follow a folder to a new name: the repository is missing, and the row is kept.
		if res.Status != locator.StatusMissing || res.Repository.RootPath != old {
			t.Fatalf("file_id resolve = %+v, want missing at the old path", res)
		}
		f.wantRows(t, r.ID, store.OpUpsert)
		return
	}
	if res.Status != locator.StatusMoved || res.PreviousPath != old {
		t.Fatalf("resolve = %+v, want moved from %s", res, old)
	}
	stored, err := f.reg.Get(t.Context(), r.ID)
	storetest.NoErr(t, err, "Get")
	if stored.ID != r.ID || realPath(t, stored.RootPath) != renamed || stored.RootPath != res.Repository.RootPath {
		t.Fatalf("ledger root_path = %s, want %s with id %s", stored.RootPath, renamed, r.ID)
	}
	f.wantRows(t, r.ID, store.OpUpsert, store.OpUpsert) // the add, then the relocation

	// Resolving again finds it in place and writes nothing.
	again, err := f.reg.Resolve(t.Context(), f.who, r.ID)
	storetest.NoErr(t, err, "Resolve again")
	if again.Status != locator.StatusOK {
		t.Fatalf("second resolve = %+v, want ok", again)
	}
	f.wantRows(t, r.ID, store.OpUpsert, store.OpUpsert)
}

func TestResolveDeletedFolder(t *testing.T) {
	t.Parallel()
	f := open(t)
	parent := realPath(t, testsupport.Sandbox(t, "small", "telltale"))
	r, err := f.reg.Add(t.Context(), f.who, filepath.Join(parent, "telltale"))
	storetest.NoErr(t, err, "Add")
	storetest.NoErr(t, os.RemoveAll(r.RootPath), "delete folder")
	res, err := f.reg.Resolve(t.Context(), f.who, r.ID)
	storetest.NoErr(t, err, "Resolve")
	if res.Status != locator.StatusMissing {
		t.Fatalf("status = %q, want missing", res.Status)
	}
	stored, err := f.reg.Get(t.Context(), r.ID)
	storetest.NoErr(t, err, "the row of a missing repository")
	if stored.RootPath != r.RootPath {
		t.Fatalf("root path changed to %s", stored.RootPath)
	}
	f.wantRows(t, r.ID, store.OpUpsert)
}

func TestRelocateExplicit(t *testing.T) {
	t.Parallel()
	f := open(t)
	r, err := f.reg.Add(t.Context(), f.who, t.TempDir())
	storetest.NoErr(t, err, "Add")
	dest := realPath(t, t.TempDir())
	got, err := f.reg.Relocate(t.Context(), f.who, r.ID, dest)
	storetest.NoErr(t, err, "Relocate")
	if got.RootPath != dest || got.ID != r.ID {
		t.Fatalf("relocated to %+v, want %s", got, dest)
	}
	f.wantRows(t, r.ID, store.OpUpsert, store.OpUpsert)
	_, err = f.reg.Relocate(t.Context(), f.who, r.ID, filepath.Join(dest, "absent"))
	if err == nil {
		t.Fatal("relocating to a folder that does not exist succeeded")
	}
	_, err = f.reg.Relocate(t.Context(), f.who, f.ids.inner.New(), dest)
	storetest.IsErr(t, err, store.ErrNotFound, "Relocate unknown id")
}

func TestResolveUnknown(t *testing.T) {
	t.Parallel()
	f := open(t)
	_, err := f.reg.Resolve(t.Context(), f.who, f.ids.inner.New())
	storetest.IsErr(t, err, store.ErrNotFound, "Resolve")
}

func TestConcurrentAdds(t *testing.T) {
	t.Parallel()
	f := open(t)
	const n = 16
	dirs := make([]string, n)
	for i := range dirs {
		dirs[i] = t.TempDir()
	}
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for _, d := range dirs {
		wg.Go(func() {
			_, err := f.reg.Add(t.Context(), f.who, d)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		storetest.NoErr(t, err, "concurrent Add")
	}
	got, _, err := f.reg.List(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "List")
	if len(got) != n {
		t.Fatalf("%d repositories listed, want %d", len(got), n)
	}
}

func TestNewRequiresDeps(t *testing.T) {
	t.Parallel()
	if _, err := registry.New(registry.Deps{}); err == nil {
		t.Fatal("New accepted empty dependencies")
	}
}

// Removing a repository and adding the same folder again gives back its id (an-05): the judgments the ledger keeps
// under that id re-attach. No new id is minted, the tombstone is used up, and another folder still gets a new id.
func TestReAddSameFolderKeepsID(t *testing.T) {
	t.Parallel()
	f := open(t)
	root := realPath(t, testsupport.Sandbox(t, "small", "telltale")) + "/telltale"
	first, err := f.reg.Add(t.Context(), f.who, root)
	storetest.NoErr(t, err, "Add")
	other, err := f.reg.Add(t.Context(), f.who, realPath(t, t.TempDir()))
	storetest.NoErr(t, err, "Add other")
	storetest.NoErr(t, f.reg.Remove(t.Context(), f.who, first.ID), "Remove")
	storetest.NoErr(t, f.reg.Remove(t.Context(), f.who, other.ID), "Remove other")
	f.clk.Advance(time.Hour)
	issued := len(f.ids.issued)

	// From a subfolder, as a user might pick it: the same repository root, so the same repository.
	again, err := f.reg.Add(t.Context(), f.who, filepath.Join(root, ".git"))
	storetest.NoErr(t, err, "re-Add")
	if again.ID != first.ID {
		t.Fatalf("re-added id %s, want the removed repository's %s", again.ID, first.ID)
	}
	if len(f.ids.issued) != issued {
		t.Fatalf("a re-add minted a new id: %v", f.ids.issued[issued:])
	}
	if again.RootPath != root || !again.AddedAt.Equal(storetest.Epoch.Add(time.Hour)) {
		t.Fatalf("re-added %+v: want root %s and a fresh added_at", again, root)
	}
	if _, err := f.reg.Get(t.Context(), first.ID); err != nil {
		t.Fatalf("re-added repository is not registered: %v", err)
	}
	f.wantRows(t, first.ID, store.OpUpsert, store.OpDelete, store.OpUpsert)

	// Removed and added once more: still the same id.
	storetest.NoErr(t, f.reg.Remove(t.Context(), f.who, first.ID), "Remove again")
	third, err := f.reg.Add(t.Context(), f.who, root)
	storetest.NoErr(t, err, "third Add")
	if third.ID != first.ID {
		t.Fatalf("second re-add id %s, want %s", third.ID, first.ID)
	}

	// A folder that was never registered gets a new id, even with tombstones around.
	fresh, err := f.reg.Add(t.Context(), f.who, realPath(t, t.TempDir()))
	storetest.NoErr(t, err, "Add fresh")
	if fresh.ID == first.ID || fresh.ID == other.ID || len(f.ids.issued) != issued+1 {
		t.Fatalf("a new folder got id %s (issued %v)", fresh.ID, f.ids.issued[issued:])
	}

	// Another organisation never gets this org's ids back.
	f.who = actor.Actor{Org: "org-2", Subject: "user:bo", Kind: actor.Human}
	storetest.NoErr(t, f.reg.Remove(t.Context(), actor.Actor{Org: "org-1", Subject: "user:ada", Kind: actor.Human}, first.ID), "Remove for org-1")
	theirs, err := f.reg.Add(t.Context(), f.who, root)
	storetest.NoErr(t, err, "Add for org-2")
	if theirs.ID == first.ID {
		t.Fatal("another organisation got the removed repository's id")
	}
}

// A folder moved while it was removed is still recognised by its locator (a bookmark follows a rename; a file id
// follows a folder that keeps its inode), so it comes back with its id.
func TestReAddMovedFolderKeepsID(t *testing.T) {
	t.Parallel()
	f := open(t)
	parent := realPath(t, testsupport.Sandbox(t, "edge", "movedRepo"))
	old := filepath.Join(parent, "movedRepo")
	r, err := f.reg.Add(t.Context(), f.who, old)
	storetest.NoErr(t, err, "Add")
	storetest.NoErr(t, f.reg.Remove(t.Context(), f.who, r.ID), "Remove")
	renamed := filepath.Join(parent, "movedRepo-renamed")
	storetest.NoErr(t, os.Rename(old, renamed), "rename")
	again, err := f.reg.Add(t.Context(), f.who, renamed)
	storetest.NoErr(t, err, "re-Add")
	t.Logf("locator kind: %s", r.Locator.Kind)
	if r.Locator.Kind == repo.LocatorFileID {
		// A file id cannot follow a folder to a new name (see TestResolveMovedRepo): it is a new repository.
		if again.ID == r.ID {
			t.Fatal("file_id locator: a renamed folder was matched")
		}
		return
	}
	if again.ID != r.ID || again.RootPath != renamed {
		t.Fatalf("re-added %+v, want id %s at %s", again, r.ID, renamed)
	}
}

// hideRemoved hides the store's RemovedRepositories, as a store without tombstones would.
type hideRemoved struct{ store.LedgerStore }

// A store without tombstones (no RemovedLister) keeps the old behaviour: every Add mints a new id.
func TestReAddWithoutTombstonesMintsNewID(t *testing.T) {
	t.Parallel()
	f := openWith(t, func(s store.LedgerStore) store.LedgerStore { return hideRemoved{s} })
	dir := realPath(t, t.TempDir())
	first, err := f.reg.Add(t.Context(), f.who, dir)
	storetest.NoErr(t, err, "Add")
	storetest.NoErr(t, f.reg.Remove(t.Context(), f.who, first.ID), "Remove")
	again, err := f.reg.Add(t.Context(), f.who, dir)
	storetest.NoErr(t, err, "re-Add")
	if again.ID == first.ID {
		t.Fatal("a store without RemovedRepositories gave the id back")
	}
}
