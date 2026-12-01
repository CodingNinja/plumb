// Package m2env assembles the M2 pieces (a real git Source, an index store and the git ingester) over a sandbox
// copy of a fixture, for the M2 acceptance tests. It is test support: every function takes the *testing.T and
// fails or skips it, and nothing here is used by production code.
package m2env

import (
	"crypto/rand"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/git/runner"
	"plumb.app/backend/internal/indexer/gitingest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	schema "plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// Git is a pool of real git processes with the scratch environment (no user config, no system config).
type Git struct {
	Exe  contract.Executable
	Pool *runner.Pool
}

// NewGit finds git on PATH, checks its version and builds a runner pool. The test is skipped when git is missing,
// too old, or the platform has no unix shell.
func NewGit(t *testing.T) *Git {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("real git tests need a unix shell")
	}
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git on PATH")
	}
	out, err := exec.CommandContext(t.Context(), path, "--version").Output() //nolint:gosec // G204: the git on PATH, fixed arguments.
	storetest.NoErr(t, err, "git --version")
	version, err := contract.ParseVersion(string(out))
	storetest.NoErr(t, err, "ParseVersion")
	if version.Compare(contract.MinimumSupported) < 0 {
		t.Skipf("git %s is too old", version)
	}
	scratch := testsupport.ScratchEnv(t)
	exe := contract.Executable{Path: path, Version: version}
	pool, err := runner.NewPool(runner.Config{Git: exe, Environ: func() []string { return scratch }})
	storetest.NoErr(t, err, "NewPool")
	return &Git{Exe: exe, Pool: pool}
}

// Repo is one sandboxed repository with its Source, index and ingester.
type Repo struct {
	Root     string // the real (symlink-resolved) path of the repository
	Source   repo.Source
	Ingester *gitingest.Ingester
	Reader   store.IndexReader
	Writer   store.IndexWriter
	ID       repo.RepoID
}

// NewIndexDB opens a fresh index database in a temp dir.
func NewIndexDB(t *testing.T) *infra.DB {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex,
		infra.OpenOptions{Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	return db
}

// NewID makes a fresh repository id.
func NewID() repo.RepoID {
	return ids.NewV7(storetest.NewClock(storetest.Epoch), rand.Reader).New()
}

// Open opens the Source over dir and an ingester writing to db under id. The source is closed with the test.
func (g *Git) Open(t *testing.T, dir string, db *infra.DB, id repo.RepoID) *Repo {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	storetest.NoErr(t, err, "EvalSymlinks")
	src, err := reposource.Open(t.Context(), reposource.Deps{Runner: g.Pool.ForRepo(), Executable: g.Exe, Root: real})
	storetest.NoErr(t, err, "reposource.Open")
	t.Cleanup(func() { _ = src.(io.Closer).Close() })
	x, err := recindex.New(db, id)
	storetest.NoErr(t, err, "recindex.New")
	clk := storetest.NewClock(storetest.Epoch)
	ing := gitingest.New(id, src, x, gitingest.Deps{VolumeKind: repo.VolumeLocal, WatchMode: repo.WatchFSEvents, Clock: clk, Reader: x})
	return &Repo{Root: real, Source: src, Ingester: ing, Reader: x, Writer: x, ID: id}
}

// OpenFresh is Open over a new index database and a new id.
func (g *Git) OpenFresh(t *testing.T, dir string) *Repo {
	t.Helper()
	return g.Open(t, dir, NewIndexDB(t), NewID())
}
