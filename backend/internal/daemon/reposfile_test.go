package daemon_test

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/testsupport"
)

// readRepos returns the list in <data>/run/repos.json and checks the file is private and no temporary file is left.
func readRepos(t *testing.T, dataDir string) []string {
	t.Helper()
	p := filepath.Join(dataDir, datadir.ReposName)
	b, err := os.ReadFile(p) //nolint:gosec // G304: under the test's data directory
	if err != nil {
		t.Fatalf("repos.json: %v", err)
	}
	if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("repos.json mode: %v %v", st, err)
	}
	ents, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left in run/: %s", e.Name())
		}
	}
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatalf("repos.json %q: %v", b, err)
	}
	return list
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // G204: git with the test's own arguments
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestReposFileFollowsTheRepositoriesAndWorktrees: the daemon writes run/repos.json when it opens and rewrites it
// when a repository is added or removed or gains a worktree; an unchanged list is not rewritten. The spool loop may
// already have written a change (it runs every few seconds), so a pass is checked by the file's content.
func TestReposFileFollowsTheRepositoriesAndWorktrees(t *testing.T) {
	repo := policyRepo(t) // the main checkout plus worktrees wt-one and wt-two beside it
	base := filepath.Dir(repo)
	cfg := daemontest.Config(t, testsupport.DataDir(t))
	d := daemontest.OpenDaemon(t, cfg)

	// At start, with nothing registered: an empty list (the hook records nothing).
	if got := readRepos(t, cfg.DataDir); len(got) != 0 {
		t.Fatalf("at start = %v, want []", got)
	}

	rt, err := d.Register(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	if _, err := d.WriteReposFile(t.Context()); err != nil {
		t.Fatalf("after register: %v", err)
	}
	want := []string{repo, filepath.Join(base, "wt-one"), filepath.Join(base, "wt-two")}
	slices.Sort(want)
	if got := readRepos(t, cfg.DataDir); !slices.Equal(got, want) {
		t.Fatalf("after register = %v, want %v", got, want)
	}
	if changed, err := d.WriteReposFile(t.Context()); err != nil || changed {
		t.Fatalf("same list rewritten: changed %v, %v", changed, err)
	}

	// A new worktree: listed once the index has seen it.
	gitIn(t, repo, "worktree", "add", "-q", filepath.Join(base, "wt-three"), "three")
	if _, err := rt.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	if _, err := d.WriteReposFile(t.Context()); err != nil {
		t.Fatalf("after worktree add: %v", err)
	}
	want = append(want, filepath.Join(base, "wt-three"))
	slices.Sort(want)
	if got := readRepos(t, cfg.DataDir); !slices.Equal(got, want) {
		t.Fatalf("after worktree add = %v, want %v", got, want)
	}

	// A daemon that opens with the repository registered writes the list before Open returns.
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cfg.DataDir, datadir.ReposName)); err != nil {
		t.Fatal(err)
	}
	d = daemontest.OpenDaemon(t, cfg)
	if got := readRepos(t, cfg.DataDir); !slices.Equal(got, want) {
		t.Fatalf("after reopen = %v, want %v", got, want)
	}

	// Removing the repository takes it and its worktrees off the list.
	if _, err := d.RemoveRepo(t.Context(), rt.ID().String()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.WriteReposFile(t.Context()); err != nil {
		t.Fatalf("after remove: %v", err)
	}
	if got := readRepos(t, cfg.DataDir); len(got) != 0 {
		t.Fatalf("after remove = %v, want []", got)
	}
}
