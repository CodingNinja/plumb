package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

// The log moves to <name>.1 when plumbd starts with it past logRotateBytes, and only that one old file is kept: an
// older .1 is replaced and no .2 appears. A small log is appended to, not rotated.
func TestLogRotatesAtItsSizeLimitAndKeepsOneOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "plumbd.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })

	open := func() {
		t.Helper()
		var stderr bytes.Buffer // not the real stderr, so the process's own fds are left alone
		w, closeLog, err := openLog(path, &stderr)
		if err != nil {
			t.Fatalf("openLog: %v", err)
		}
		defer closeLog()
		if _, err := w.Write([]byte("hello\n")); err != nil {
			t.Fatal(err)
		}
	}

	// At the limit exactly: not past it, so not rotated.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, logRotateBytes); err != nil {
		t.Fatal(err)
	}
	open()
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("a log of exactly %d bytes was rotated (stat .1: %v)", logRotateBytes, err)
	}

	// Past the limit: rotated to .1, replacing the older .1, and a fresh log is started.
	if err := os.WriteFile(path+".1", []byte("older run"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, logRotateBytes+1); err != nil {
		t.Fatal(err)
	}
	open()
	old, err := os.Stat(path + ".1")
	if err != nil {
		t.Fatalf("the big log was not kept as .1: %v", err)
	}
	if old.Size() != logRotateBytes+1 {
		t.Fatalf(".1 is %d bytes, want the rotated log (%d); the older .1 should be gone", old.Size(), logRotateBytes+1)
	}
	fresh, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(fresh, []byte("hello")) || len(fresh) > 64 {
		t.Fatalf("the new log is %d bytes %q, want a fresh file holding only this run", len(fresh), fresh)
	}
	for _, extra := range []string{".2", ".0", ".old"} {
		if _, err := os.Stat(path + extra); !os.IsNotExist(err) {
			t.Fatalf("unexpected extra old log %s%s", path, extra)
		}
	}

	// A small log is appended to.
	open()
	again, _ := os.ReadFile(path)
	if bytes.Count(again, []byte("hello")) != 2 {
		t.Fatalf("a small log was not appended to: %q", again)
	}
}
