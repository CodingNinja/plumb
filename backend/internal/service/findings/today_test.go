package findings_test

import (
	"os/exec"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
)

func (h *harness) todayView() string {
	h.t.Helper()
	var res gen.TodayListResult
	h.must(gen.MethodTodayList, map[string]any{"repo_id": h.env.Repo.ID().String(), "section": "needs_you", "limit": 5}, &res)
	return res.Meta.SnapshotID
}

func (h *harness) git(args ...string) string {
	h.t.Helper()
	full := append([]string{"-c", "user.name=Test Author", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(h.t.Context(), h.env.Config.Git.Path, full...) //nolint:gosec // G204: the test's own git binary and fixed arguments
	cmd.Dir = h.env.Root
	cmd.Env = h.env.Config.GitEnviron()
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// With the main checkout on a feature branch, Today reads the working copy's snapshot; back on the default branch
// it reads the default snapshot again.
func TestTodayReadsTheCheckedOutBranch(t *testing.T) {
	h := newHarness(t)
	if v := h.todayView(); !strings.Contains(v, "/branch:") {
		t.Fatalf("on the default branch Today reads %q, want the default branch snapshot", v)
	}
	def := h.git("rev-parse", "--abbrev-ref", "HEAD")
	h.git("checkout", "-b", "feature/x")
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)
	if v := h.todayView(); !strings.Contains(v, "/worktree:") {
		t.Fatalf("on feature/x Today reads %q, want the working copy snapshot", v)
	}
	h.git("checkout", def)
	if _, err := h.env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, h.env.Repo)
	if v := h.todayView(); !strings.Contains(v, "/branch:") {
		t.Fatalf("back on %s Today reads %q, want the default branch snapshot", def, v)
	}
}
