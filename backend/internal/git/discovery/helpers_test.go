package discovery

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
)

// cmdFunc adapts a function to Commands.
type cmdFunc func(ctx context.Context, name string, args ...string) (Result, error)

func (f cmdFunc) Run(ctx context.Context, name string, args ...string) (Result, error) {
	return f(ctx, name, args...)
}

// fakeInfo is the stat of a virtual regular file.
type fakeInfo struct {
	name string
	mod  time.Time
	size int64
}

func (i fakeInfo) Name() string       { return i.name }
func (i fakeInfo) Size() int64        { return i.size }
func (i fakeInfo) Mode() fs.FileMode  { return 0o755 }
func (i fakeInfo) ModTime() time.Time { return i.mod }
func (i fakeInfo) IsDir() bool        { return false }
func (i fakeInfo) Sys() any           { return nil }

// world is a scripted machine: which paths exist, what `--version` prints for each, what xcode-select answers and
// what the shell prints. Calls are recorded in order.
type world struct {
	mu       sync.Mutex
	files    map[string]string // existing path -> `--version` output ("" for non-git files)
	xcode    int               // exit code of `xcode-select -p`
	shellOut string            // stdout of any `$SHELL -lc ...`
	calls    []string
	lookPath map[string]string
}

func newWorld() *world {
	return &world{files: map[string]string{}, lookPath: map[string]string{}}
}

func (w *world) discoverer() *Discoverer {
	d := New()
	d.Getenv = func(k string) string {
		switch k {
		case "SHELL":
			return "/bin/fakesh"
		case "ProgramFiles":
			return `C:\Program Files`
		}
		return ""
	}
	d.LookPath = func(name string) (string, error) {
		if p, ok := w.lookPath[name]; ok {
			return p, nil
		}
		return "", os.ErrNotExist
	}
	d.Stat = func(p string) (fs.FileInfo, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if _, ok := w.files[p]; ok {
			return fakeInfo{name: filepath.Base(p), mod: time.Unix(1_700_000_000, 0), size: 100}, nil
		}
		return nil, os.ErrNotExist
	}
	d.Clock = clock.Fixed(time.Unix(1_800_000_000, 0).UTC())
	d.Commands = cmdFunc(func(_ context.Context, name string, args ...string) (Result, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.calls = append(w.calls, strings.TrimSpace(name+" "+strings.Join(args, " ")))
		switch {
		case name == "xcode-select":
			return Result{ExitCode: w.xcode}, nil
		case name == "/bin/fakesh":
			return Result{Stdout: w.shellOut}, nil
		case len(args) == 1 && args[0] == "--version":
			out, ok := w.files[name]
			if !ok {
				return Result{}, os.ErrNotExist
			}
			return Result{Stdout: out}, nil
		}
		return Result{ExitCode: 127}, nil
	})
	return d
}

func (w *world) called(prefix string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// script writes an executable shell script and returns its path (tests that use it skip on Windows).
func script(t *testing.T, name, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // G306: a test script must be executable.
		t.Fatal(err)
	}
	return path
}
