package daemontest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/testsupport"
)

// PlainFiles is the generated plain-folder fixture: a small knowledge folder that is not a git repository (no .git
// anywhere above it either, since it lives under t.TempDir()). Path to content.
var PlainFiles = map[string]string{
	"README.md": "# Notes\n\nStart with the [guide](docs/guide.md) and the [plan](docs/plan.md).\n",
	"docs/guide.md": "---\ntitle: Guide\nstatus: draft\n---\n\n# Guide\n\nHow to use the notes. See the [plan](plan.md) and the" +
		" [missing page](docs/nowhere.md).\n\n## Steps\n\n1. Read.\n2. Write.\n",
	"docs/plan.md":     "# Plan\n\nThe plan links back to the [README](../README.md).\n",
	"notes/ideas.md":   "# Ideas\n\nA loose note with no links.\n",
	"src/main.go":      "package main\n\nfunc main() {}\n",
	".gitignore":       "scratch/\n*.log\n",
	"scratch/draft.md": "# Ignored draft\n",
	"run.log":          "ignored log\n",
}

// PlainDocs are the documents the generated folder indexes (the rest is ignored or not knowledge), by path.
var PlainDocs = []string{"README.md", "docs/guide.md", "docs/plan.md", "notes/ideas.md"}

// PlainFolder writes PlainFiles under a fresh t.TempDir() (symlink-resolved) and returns its path.
func PlainFolder(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("daemontest: %v", err)
	}
	root := filepath.Join(dir, "plainfolder")
	for rel, content := range PlainFiles {
		p := filepath.Join(root, filepath.FromSlash(rel))
		//plumblint:ignore repowrite a test helper writing a fresh t.TempDir(), never a user repository
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatalf("daemontest: %v", err)
		}
		//plumblint:ignore repowrite a test helper writing a fresh t.TempDir(), never a user repository
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("daemontest: %v", err)
		}
	}
	return root
}

// OpenPlain runs the daemon on a generated plain folder and waits until it is idle.
func OpenPlain(t *testing.T) *Env { return OpenPlainAt(t, nil) }

// OpenPlainAt is OpenPlain with prepare called on the generated folder before the daemon sees it.
func OpenPlainAt(t *testing.T, prepare func(root string)) *Env {
	t.Helper()
	root := PlainFolder(t)
	if prepare != nil {
		prepare(root)
	}
	cfg := Config(t, testsupport.DataDir(t))
	d := OpenDaemon(t, cfg)
	start := time.Now()
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatalf("daemontest: register %s: %v", root, err)
	}
	WaitIdle(t, rt)
	return &Env{Daemon: d, Repo: rt, Root: root, Config: cfg, Elapsed: time.Since(start)}
}
