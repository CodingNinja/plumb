package daemon_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport"
)

// policyRepo is a git repository with a default branch, three other branches with documents of their own, and two
// linked worktrees on two of them.
func policyRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "repo")
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	git(repo, "init", "-q", "-b", "main")
	write(filepath.Join(repo, "README.md"), "# Main\n\nThe default branch.\n")
	git(repo, "add", ".")
	git(repo, "commit", "-q", "-m", "main")
	for _, b := range []string{"one", "two", "three"} {
		git(repo, "checkout", "-q", "-b", b, "main")
		write(filepath.Join(repo, b+".md"), "# "+b+"\n\nOnly on "+b+".\n")
		git(repo, "add", ".")
		git(repo, "commit", "-q", "-m", b)
	}
	git(repo, "checkout", "-q", "main")
	git(repo, "worktree", "add", "-q", filepath.Join(root, "wt-one"), "one")
	git(repo, "worktree", "add", "-q", filepath.Join(root, "wt-two"), "two")
	return repo
}

func coldSnapshots(t *testing.T, flags []string) []store.Snapshot {
	t.Helper()
	repo := policyRepo(t)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	cfg.SettingFlags = flags
	d := daemontest.OpenDaemon(t, cfg)
	rt, err := d.Register(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	return liveSnapshots(t, rt)
}

func liveSnapshots(t *testing.T, rt *daemon.RepoRuntime) []store.Snapshot {
	t.Helper()
	snaps, _, err := rt.Index().Snapshots(t.Context(), store.Page{Limit: store.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Snapshot
	for _, s := range snaps {
		if s.State != store.SnapshotEvicted {
			out = append(out, s)
		}
	}
	return out
}

// TestColdIndexDefaultBranchOnly is try-real's policy (Makefile TRY_REAL_POLICY): with worktrees none and branches
// default only, set as -setting flags, the first (cold) index has the default branch's snapshot and nothing else.
func TestColdIndexDefaultBranchOnly(t *testing.T) {
	all := coldSnapshots(t, []string{"index.worktrees=all", "index.branches=all"})
	if len(all) < 4 {
		t.Fatalf("control: everything indexed gave %d snapshots %v, want the default, 3 branches and the worktrees", len(all), all)
	}
	only := coldSnapshots(t, []string{"index.worktrees=none", "index.branches=default", "index.pinned="})
	if len(only) != 1 || !only[0].Default || only[0].Key.Name != "refs/heads/main" {
		t.Fatalf("default branch only: got %v", only)
	}
}
