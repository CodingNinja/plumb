package daemon_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport"
)

// TestTripwiresJudgeWired (fq-12 a1): the running daemon hands the AI router to the tripwires engine, so a keyword
// decision-watch hit is no longer dropped. No model is connected here, so the hit shows as one plain finding that it
// waits to be checked (never as a conflict); a connected on-device model answers it (TestJudgeModelWired).
func TestTripwiresJudgeWired(t *testing.T) {
	root := filepath.Join(t.TempDir(), "tides")
	write := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(date string, args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=Tide Writer", "-c", "user.email=writer@tides.example", //nolint:gosec // test helper on a temp dir.
			"-c", "core.fsmonitor=false"}, args...)...)
		cmd.Dir, cmd.Env = root, testsupport.ScratchEnv(t)
		if date != "" {
			cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	write("README.md", "# Tides\n\nTide tables for the harbour. See docs/decisions.\n")
	write("docs/decisions/0001-store-readings-in-sqlite.md", `---
type: decision
status: accepted
---

# 1. Store readings in SQLite

## Context and Problem Statement

The app keeps a year of tide readings on one small server.

## Considered Options

- SQLite. Chosen: one file, nothing to run.
- Tidebase. Rejected: one more server to run and back up.

## Decision Outcome

Chosen option: SQLite, because one file on the server is all the readings need.
`)
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	git("", "init", "-q", "-b", "master")
	git("", "add", "-A")
	git("2026-10-01T09:00:00Z", "commit", "-q", "-m", "Decide where readings live")
	write("docs/specs/sync.md", "# Sync\n\nNext month we move the readings to Tidebase so the phone app can sync them.\n")
	git("", "add", "-A")
	git("2026-10-05T09:00:00Z", "commit", "-q", "-m", "Write the specs")

	d := daemontest.OpenDaemon(t, daemontest.Config(t, testsupport.DataDir(t)))
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)

	snap, err := kit.ResolveScope(t.Context(), rt, gen.Scope{RepoID: rt.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	fr, _ := kit.As[store.FindingReader](rt.Index())
	fs, _, err := fr.Findings(t.Context(), snap.Key, store.FindingFilter{Rules: []string{"decision.tripwire_hit@1"}}, store.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 || !strings.Contains(fs[0].Title, "waiting to be checked") {
		t.Fatalf("want one finding saying the keyword hit waits to be checked, got %+v", fs)
	}
}
