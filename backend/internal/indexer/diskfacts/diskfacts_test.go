package diskfacts

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLookup(t *testing.T) {
	root := t.TempDir()
	if err := exec.Command("git", "-C", root, "init", "-q").Run(); err != nil {
		t.Fatal("git unavailable")
	}
	_ = os.WriteFile(filepath.Join(root, ".gitignore"), []byte("hidden.md\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "hidden.md"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(root, "new.md"), nil, 0o644)
	c := New(root)
	for p, want := range map[string]State{"hidden.md": Ignored, "new.md": Untracked, "gone.md": Absent, "../x": Absent} {
		if got := c.Lookup(p); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", p, got, want)
		}
	}
}
