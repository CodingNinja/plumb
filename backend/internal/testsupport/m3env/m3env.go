// Package m3env assembles the M3 indexer over a sandbox copy of a fixture: a real repo.Full source (OpenFull),
// the stores of a fresh data directory (files.Open) and a pipeline.Pipeline, optionally with the repository
// registered in the ledger. It builds on m2env and is test support: every function takes the *testing.T and fails
// or skips it, and nothing here is used by production code.
package m3env

import (
	"crypto/rand"
	"io"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/discovery"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/indexer/registry"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m2env"
)

// Options configure Open.
type Options struct {
	// Selector chooses the adapters; nil means pipeline.DefaultSelector (the built-in registry). FakeSelector is the test double.
	Selector content.Selector
	// Clock is the pipeline's and the stores' clock; nil means a storetest clock at storetest.Epoch.
	Clock clock.Clock
	// WithLedger registers the repository in the ledger through the registry (a fresh UUIDv7, the local owner's
	// org), so the pipeline's reattach step runs once the ledger holds anchors. Without it the repository exists
	// only in its index and reattach is skipped.
	WithLedger bool
	// RepoID is the repository id to use without WithLedger; zero means a fresh one. Two environments over the
	// same folder with the same id dump identically when their indexes agree.
	RepoID repo.RepoID
	// ActiveWorktree is passed to pipeline.Deps; "" means the main worktree.
	ActiveWorktree string
	// ParseTimeout is passed to pipeline.Deps; 0 means the content pass's default.
	ParseTimeout time.Duration
}

// Env is one repository with its pipeline and stores.
type Env struct {
	Pipeline *pipeline.Pipeline
	// Root is the real (symlink-resolved) path of the repository.
	Root   string
	ID     repo.RepoID
	Source repo.Full
	Files  *files.Files
	// Ledger is the data directory's ledger store (also without WithLedger, for tests that seed it themselves).
	Ledger *recledger.Ledger
	// Registered is the ledger row of the repository; zero without WithLedger.
	Registered store.Repository
	Git        *m2env.Git
}

// Open builds the environment over the repository at sandboxRoot (a Sandbox copy, never a fixture). The source and
// the stores are closed with the test.
func Open(t *testing.T, sandboxRoot string, o Options) *Env { //nolint:gocritic // hugeParam: callers pass Options as a literal; a copy keeps their value untouched.
	t.Helper()
	if o.Selector == nil {
		sel, err := pipeline.DefaultSelector()
		if err != nil {
			t.Fatalf("m3env: default selector: %v", err)
		}
		o.Selector = sel
	}
	if o.WithLedger && !o.RepoID.IsZero() {
		t.Fatal("m3env: WithLedger registers a fresh repository id; leave Options.RepoID zero")
	}
	clk := o.Clock
	if clk == nil {
		clk = storetest.NewClock(storetest.Epoch)
	}
	g := m2env.NewGit(t)
	root, err := filepath.EvalSymlinks(sandboxRoot)
	storetest.NoErr(t, err, "EvalSymlinks")
	src, err := reposource.OpenFull(t.Context(), reposource.Deps{Runner: g.Pool.ForRepo(), Executable: g.Exe, Root: root})
	storetest.NoErr(t, err, "reposource.OpenFull")
	t.Cleanup(func() { _ = src.Close() })
	fs, err := files.Open(t.Context(), files.Layout{Base: t.TempDir()}, files.Deps{Clock: clk})
	storetest.NoErr(t, err, "files.Open")
	t.Cleanup(func() { storetest.NoErr(t, fs.Close(), "files.Close") })
	led, err := recledger.New(fs.Ledger())
	storetest.NoErr(t, err, "recledger.New")
	e := &Env{Root: root, Source: src, Files: fs, Ledger: led, Git: g, ID: o.RepoID}
	switch {
	case o.WithLedger:
		reg, err := registry.New(registry.Deps{
			Store: led, Facts: discovery.NewFactsReader(g.Pool.ForRepo()), IDs: ids.NewV7(clk, rand.Reader), Clock: clk,
		})
		storetest.NoErr(t, err, "registry.New")
		e.Registered, err = reg.Add(t.Context(), actor.LocalOwner(), root)
		storetest.NoErr(t, err, "registry.Add")
		e.ID = e.Registered.ID
	case e.ID.IsZero():
		e.ID = m2env.NewID()
	}
	e.Pipeline, err = pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: src, Files: fs, Selector: o.Selector, Clock: clk, ActiveWorktree: o.ActiveWorktree,
		ParseTimeout: o.ParseTimeout, AsOf: pipeline.DayBoundaryAsOf(clk, time.UTC),
	})
	storetest.NoErr(t, err, "pipeline.New")
	return e
}

// Index returns the repository's index store over its current database, for assertions.
func (e *Env) Index(t *testing.T) *recindex.Index {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	ix, err := recindex.New(x.DB(), e.ID)
	storetest.NoErr(t, err, "recindex.New")
	return ix
}

// Dump returns the SHA-256 of the index's L1 derived dump (store.IndexDumper).
func (e *Env) Dump(t *testing.T) string {
	t.Helper()
	return e.DumpTo(t, io.Discard)
}

// DumpTo writes the L1 dump to w and returns its SHA-256.
func (e *Env) DumpTo(t *testing.T, w io.Writer) string {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	d, err := recindex.NewDumper(x.DB())
	storetest.NoErr(t, err, "NewDumper")
	sum, err := d.DumpDerived(t.Context(), w, store.DumpOptions{Layers: []store.DumpLayer{store.DumpL1}})
	storetest.NoErr(t, err, "DumpDerived")
	return sum
}
