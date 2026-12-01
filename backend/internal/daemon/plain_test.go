package daemon_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/watch"
)

func docPaths(t *testing.T, rt kit.Repo) []string {
	t.Helper()
	var out []string
	docs := defaultDocuments(t, rt)
	for i := range docs {
		out = append(out, docs[i].Path.String())
	}
	slices.Sort(out)
	return out
}

func wantPaths(t *testing.T, rt kit.Repo, want ...string) {
	t.Helper()
	if got := docPaths(t, rt); !slices.Equal(got, want) {
		t.Fatalf("documents = %v, want %v", got, want)
	}
}

var plainDocs = daemontest.PlainDocs

// waitDocs waits (daemontest.WaitDeadline, returning as soon as the condition holds) for the default snapshot's
// documents to be exactly want; the index feed wakes it.
func waitDocs(t *testing.T, rt kit.Repo, want ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), daemontest.WaitDeadline)
	defer cancel()
	feed := rt.Readers().Feed
	for {
		cur := head(t, rt)
		if slices.Equal(docPaths(t, rt), want) {
			return
		}
		if err := feed.Wait(ctx, cur); err != nil {
			t.Fatalf("documents = %v after %s, want %v: %v", docPaths(t, rt), daemontest.WaitDeadline, want, err)
		}
	}
}

func TestPlainFolderColdIndex(t *testing.T) {
	env := daemontest.OpenPlain(t)
	st := env.Repo.Status()
	if st.State != kit.StateIdle || st.LastError != "" {
		t.Fatalf("status = %+v, want idle", st)
	}
	wantPaths(t, env.Repo, plainDocs...) // scratch/ and *.log are ignored by the folder's .gitignore

	rec, err := env.Repo.Index().Repository(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if rec.Facts.CommonDir != "" || rec.Facts.WorktreeRoot != env.Root {
		t.Fatalf("repository facts = %+v, want a plain folder at %s", rec.Facts, env.Root)
	}
	snaps, _, err := env.Repo.Index().Snapshots(t.Context(), store.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 1 || snaps[0].Key.Kind != store.SnapshotFolder || !snaps[0].Default || snaps[0].Base != nil {
		t.Fatalf("snapshots = %+v, want the one default folder snapshot", snaps)
	}
	for _, d := range defaultDocuments(t, env.Repo) {
		if d.Doc.Kind() != core.DocProvisional {
			t.Errorf("document %s at %s: want a provisional id", d.Doc, d.Path)
		}
	}
}

func TestPlainFolderIsNeverWrittenTo(t *testing.T) {
	root := daemontest.PlainFolder(t)
	before := snapshotTree(t, root)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	if after := snapshotTree(t, root); !slices.Equal(before, after) {
		t.Fatalf("the folder changed:\nbefore %v\nafter  %v", before, after)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		t.Fatal("a .git appeared in the plain folder")
	}
}

func snapshotTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, p+" "+info.Mode().String()+" "+info.ModTime().String())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPlainFolderWarmRestartKeepsIdentity(t *testing.T) {
	env := daemontest.OpenPlain(t)
	ids := map[string]string{}
	for _, d := range defaultDocuments(t, env.Repo) {
		ids[d.Path.String()] = d.Doc.String()
	}
	again := env.Reopen(t)
	wantPaths(t, again.Repo, plainDocs...)
	for _, d := range defaultDocuments(t, again.Repo) {
		if ids[d.Path.String()] != d.Doc.String() {
			t.Errorf("%s: id %s after a restart, was %s", d.Path, d.Doc, ids[d.Path.String()])
		}
	}
	if c := again.Repo.Counters(); c.Runs != 0 {
		t.Errorf("a restart over an unchanged folder ran the pipeline %d times, want 0 (warm)", c.Runs)
	}
}

// plainLive runs a daemon with live updates over a generated plain folder.
func plainLive(t *testing.T) *daemontest.Env {
	t.Helper()
	if err := watch.Default().Available(); err != nil {
		t.Skipf("no watch backend in this build: %v", err)
	}
	root := daemontest.PlainFolder(t)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.Watch = daemon.Live(daemon.LiveOptions{Clock: clock.System{}})
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	daemontest.WaitIdle(t, rt)
	return &daemontest.Env{Daemon: d, Repo: rt, Root: root, Config: cfg}
}

func TestPlainFolderLiveAddEditDelete(t *testing.T) {
	env := plainLive(t)
	wantPaths(t, env.Repo, plainDocs...)

	write(t, env.Root, "notes/new.md", "# New\n\nAdded while watched.\n")
	waitDocs(t, env.Repo, append(slices.Clone(plainDocs), "notes/new.md")...)

	from := head(t, env.Repo)
	write(t, env.Root, "README.md", "# Notes\n\nEdited while watched; see [guide](docs/guide.md).\n")
	waitContent(t, env.Repo, from)

	write(t, env.Root, "scratch/more.md", "# Ignored too\n")
	write(t, env.Root, "notes/ideas.md", "# Ideas\n\nTouched.\n")
	if err := os.Remove(filepath.Join(env.Root, "docs", "plan.md")); err != nil {
		t.Fatal(err)
	}
	waitDocs(t, env.Repo, "README.md", "docs/guide.md", "notes/ideas.md", "notes/new.md")
}
