package topology

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/testsupport"
)

// oneShot is `git check-ignore -q`: exit 0 means ignored.
func oneShot(t *testing.T, dir, p string) bool {
	t.Helper()
	r := testsupport.ScratchGitRun(t, dir, "check-ignore", "-q", "--", p)
	if r.ExitCode > 1 {
		t.Fatalf("check-ignore %s: %s", p, r.Stderr)
	}
	return r.ExitCode == 0
}

func TestIgnoreOracleMatchesOneShot(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	if err := os.MkdirAll(filepath.Join(dir, "node_modules", "pkg"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "pkg", "x.js"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked-note.md"), []byte("# n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := NewIgnoreOracle(newRunner(t), dir)
	t.Cleanup(func() { _ = o.Close() })

	paths := []string{"node_modules/pkg/x.js", "README.md", "untracked-note.md", "node_modules", "src/missing.md", ".DS_Store"}
	var rps []core.RepoPath
	for _, p := range paths {
		rps = append(rps, rp(t, p))
	}
	got, err := o.Ignored(t.Context(), rps)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range paths {
		if want := oneShot(t, dir, p); got[i] != want {
			t.Errorf("%s: got %v, one-shot says %v", p, got[i], want)
		}
	}
	if !got[0] || got[1] || got[2] {
		t.Errorf("ignored, tracked, untracked = %v %v %v, want true false false", got[0], got[1], got[2])
	}
	// A second query is served from the per-directory cache and a fresh batch reuses the session.
	again, err := o.Ignored(t.Context(), rps[:3])
	if err != nil || again[0] != got[0] || again[1] != got[1] || again[2] != got[2] {
		t.Errorf("repeat: %v %v", again, err)
	}
}

func TestIgnoreOracleInvalidateSeesGitignoreEdit(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	o := NewIgnoreOracle(newRunner(t), dir)
	t.Cleanup(func() { _ = o.Close() })
	p := []core.RepoPath{rp(t, "docs/scratch.md")}
	if err := os.WriteFile(filepath.Join(dir, "docs", "scratch.md"), []byte("# s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ask := func() bool {
		t.Helper()
		got, err := o.Ignored(t.Context(), p)
		if err != nil {
			t.Fatal(err)
		}
		return got[0]
	}
	if ask() {
		t.Fatal("not ignored before the edit")
	}
	f, err := os.OpenFile(filepath.Join(dir, ".gitignore"), os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // G304: a path inside this test's sandbox copy.
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("docs/scratch.md\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if ask() {
		t.Fatal("cached answer stays until Invalidate")
	}
	o.Invalidate("")
	if !oneShot(t, dir, "docs/scratch.md") {
		t.Fatal("one-shot git sees the edit")
	}
	if !ask() {
		t.Fatal("ignored after the edit and Invalidate")
	}
}

func TestIgnoreOracleNegatedAndNested(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	if err := os.WriteFile(filepath.Join(dir, "docs", ".gitignore"), []byte("*.tmp\n!keep.tmp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := NewIgnoreOracle(newRunner(t), dir)
	t.Cleanup(func() { _ = o.Close() })
	got, err := o.Ignored(t.Context(), []core.RepoPath{rp(t, "docs/a.tmp"), rp(t, "docs/keep.tmp"), rp(t, "a.tmp")})
	if err != nil {
		t.Fatal(err)
	}
	if !got[0] || got[1] || got[2] {
		t.Errorf("got %v, want [true false false]", got)
	}
	o.Invalidate("docs")
	if again, err := o.Ignored(t.Context(), []core.RepoPath{rp(t, "docs/a.tmp")}); err != nil || !again[0] {
		t.Errorf("after Invalidate(docs): %v %v", again, err)
	}
}

func TestIgnoreOracleClosedAndCancelled(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	o := NewIgnoreOracle(newRunner(t), dir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := o.Ignored(ctx, []core.RepoPath{rp(t, "a.md")}); err == nil {
		t.Error("cancelled context should fail")
	}
	if got, err := o.Ignored(t.Context(), []core.RepoPath{rp(t, "README.md")}); err != nil || got[0] {
		t.Errorf("oracle usable after a cancelled query: %v %v", got, err)
	}
	_ = o.Close()
	if _, err := o.Ignored(t.Context(), []core.RepoPath{rp(t, "a.md")}); err == nil {
		t.Error("closed oracle should fail")
	}
}
