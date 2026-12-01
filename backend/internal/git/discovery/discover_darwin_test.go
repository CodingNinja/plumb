package discovery

import (
	"errors"
	"testing"

	"plumb.app/backend/internal/git/contract"
)

func TestDarwinOrderAndXcodeSelectGate(t *testing.T) {
	t.Parallel()
	t.Run("shell answer wins over the fixed paths", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		w.shellOut = "noise\n/Users/me/.nix/bin/git\n"
		w.files["/Users/me/.nix/bin/git"] = "git version 2.45.2"
		w.files["/opt/homebrew/bin/git"] = "git version 2.40.1"
		exe, err := w.discoverer().Discover(t.Context(), Settings{})
		if err != nil || exe.Path != "/Users/me/.nix/bin/git" {
			t.Fatalf("Discover = %+v, %v", exe, err)
		}
	})
	t.Run("homebrew arm, then intel", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		w.files["/usr/local/bin/git"] = "git version 2.39.0"
		w.files["/opt/homebrew/bin/git"] = "git version 2.40.1"
		exe, err := w.discoverer().Discover(t.Context(), Settings{})
		if err != nil || exe.Path != "/opt/homebrew/bin/git" {
			t.Fatalf("Discover = %+v, %v", exe, err)
		}
		delete(w.files, "/opt/homebrew/bin/git")
		if exe, err = w.discoverer().Discover(t.Context(), Settings{}); err != nil || exe.Path != "/usr/local/bin/git" {
			t.Fatalf("Discover = %+v, %v", exe, err)
		}
	})
	t.Run("usr/bin/git is never run without command line tools", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		w.files["/usr/bin/git"] = "git version 2.39.5 (Apple Git-154)"
		w.xcode = 2
		_, err := w.discoverer().Discover(t.Context(), Settings{})
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		if !w.called("xcode-select -p") || w.called("/usr/bin/git") {
			t.Errorf("calls = %v: expected xcode-select and no run of /usr/bin/git", w.calls)
		}
	})
	t.Run("usr/bin/git is used when xcode-select succeeds", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		w.files["/usr/bin/git"] = "git version 2.39.5 (Apple Git-154)"
		exe, err := w.discoverer().Discover(t.Context(), Settings{})
		if err != nil || exe.Path != "/usr/bin/git" || exe.Version != (contract.Version{Major: 2, Minor: 39, Patch: 5}) {
			t.Fatalf("Discover = %+v, %v", exe, err)
		}
	})
	t.Run("a shell answer of usr/bin/git is gated too", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		w.shellOut = "/usr/bin/git\n"
		w.files["/usr/bin/git"] = "git version 2.39.5"
		w.xcode = 1
		if _, err := w.discoverer().Discover(t.Context(), Settings{}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
		if w.called("/usr/bin/git") {
			t.Error("ran /usr/bin/git without the command line tools")
		}
	})
	t.Run("xed is gated, other editors are not", func(t *testing.T) {
		t.Parallel()
		w := newWorld()
		w.files["/usr/bin/xed"] = ""
		w.xcode = 2
		if got := w.discoverer().DiscoverEditors(t.Context()); got["xed"] != "" {
			t.Errorf("found xed without command line tools: %v", got)
		}
		w.xcode = 0
		if got := w.discoverer().DiscoverEditors(t.Context()); got["xed"] != "/usr/bin/xed" {
			t.Errorf("editors = %v", got)
		}
	})
}
