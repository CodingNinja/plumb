package derive_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/intelligence/judge"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/schema/cache"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestJudgeModelWired (fq-10 a2, a3) runs the pipeline the way the daemon does, with the tripwires engine judged by
// judge.Contradictions over an AI router, and the Replay provider standing in for the Mac's on-device model. A
// decision rejected Tidebase; afterwards one spec plans a move to Tidebase (contradicts) and another only recalls it
// was turned down (does not).
//   - Before any model has answered, the two hits are one finding that says they wait to be checked and what to
//     do: never a silent drop, never a conflict.
//   - Once the model has answered, the next pass makes the contradicting change a finding that quotes the
//     decision's sentence, drops the other, and the waiting finding is gone.
func TestJudgeModelWired(t *testing.T) {
	t.Parallel()
	r := judgeRouter(t)
	cat := derive.CatalogueWith(derive.NewTripwiresEngine(judge.Contradictions{Router: r, RepoID: "fq-10-repo"}))
	env := m4env.OpenDir(t, judgeRepo(t), m4env.Options{Catalogue: cat})
	const rule = "decision.tripwire_hit@1"

	// Pass 1: no model has connected yet, so both hits wait.
	before := env.Findings(t, rule)
	if len(before) != 1 || !strings.Contains(before[0].Title, "waiting to be checked") {
		t.Fatalf("before the model answers: want one waiting finding, got %+v", before)
	}
	if w := before[0]; w.Severity != "info" || !strings.Contains(w.Explanation, "while the Plumb app is open") ||
		strings.Contains(w.Explanation, "goes against decision") {
		t.Errorf("waiting finding must be info, say what to do, and claim no conflict: %+v", w)
	}

	// The replay model answers the queued questions.
	rep := recordingReplay{Replay: intelligence.Replay{Dir: t.TempDir()}, t: t}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { _ = r.RunLocal(ctx, rep); close(done) }()
	deadline := time.Now().Add(60 * time.Second) // catches a hang; not a timing check
	for {
		q, run, err := r.Store().QueueCounts(t.Context(), "")
		storetest.NoErr(t, err, "QueueCounts")
		if q+run == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the replay model did not answer: %d queued, %d running", q, run)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	// Pass 2: the answers are used.
	storetest.NoErr(t, env.Pipeline.Cold(t.Context()), "second pass")
	after := env.Findings(t, rule)
	if len(after) != 1 {
		t.Fatalf("after the model answered: want one finding (the contradicting change), got %+v", after)
	}
	f := after[0]
	if f.Path != "docs/specs/sync.md" || !strings.Contains(f.Explanation, "goes against decision") ||
		!strings.Contains(f.Explanation, "Chosen option: SQLite") || strings.Contains(f.Title, "waiting") {
		t.Errorf("the contradicting change must be a conflict quoting the decision: %+v", f)
	}
}

// recordingReplay is the Replay provider with the recordings a person would make with -update: "contradict" for
// the change that plans the move to Tidebase, "compatible" for any other. Each answer quotes its evidence exactly,
// as contradiction.check's validator requires.
type recordingReplay struct {
	intelligence.Replay
	t *testing.T
}

func (p recordingReplay) Perform(ctx context.Context, o intelligence.Offer) intelligence.Completion {
	in := &o.Input
	side := func(role string) int {
		for i := range in.Evidence {
			if in.Evidence[i].Role == role && (role != "a" || strings.HasPrefix(in.Evidence[i].Text, "Chosen option")) {
				return i
			}
		}
		return -1
	}
	b := side("b")
	out := intelligence.ContradictionCheck{Verdict: intelligence.ContradictionCompatible, CitedEvidence: []int{b},
		DecisiveQuote: in.Evidence[b].Text, Reasoning: "It only recalls that Tidebase was turned down."}
	if strings.Contains(in.Evidence[b].Text, "move the readings to Tidebase") {
		a := side("a")
		out = intelligence.ContradictionCheck{Verdict: intelligence.ContradictionContradict, CitedEvidence: []int{a},
			DecisiveQuote: in.Evidence[a].Text, Reasoning: "The spec plans to store readings in Tidebase, which the decision rejected."}
	}
	raw, err := json.Marshal(out)
	storetest.NoErr(p.t, err, "marshal answer")
	storetest.NoErr(p.t, p.Record(in, raw), "record answer")
	return p.Replay.Perform(ctx, o)
}

// judgeRouter is an AI router over fresh cache and activity databases, with v1's policy (on-device only).
func judgeRouter(t *testing.T) *intelligence.Router {
	t.Helper()
	dir, clk := t.TempDir(), clock.System{}
	c, err := infra.OpenDB(t.Context(), filepath.Join(dir, "cache.sqlite"), infra.KindCache, infra.OpenOptions{Clock: clk, Migrations: cache.Migrations()})
	storetest.NoErr(t, err, "open cache")
	a, err := infra.OpenDB(t.Context(), filepath.Join(dir, "activity.sqlite"), infra.KindActivity, infra.OpenOptions{Clock: clk, Migrations: activity.Migrations()})
	storetest.NoErr(t, err, "open activity")
	t.Cleanup(func() { _ = c.Close(); _ = a.Close() })
	s, err := intelligence.NewStore(c, a)
	storetest.NoErr(t, err, "NewStore")
	return intelligence.NewRouter(s, clk, nil, nil)
}

// judgeRepo is a repository whose decision rejected Tidebase, then two specs added after it name Tidebase.
func judgeRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root := filepath.Join(dir, "tides")
	write := func(files map[string]string) {
		for rel, text := range files {
			p := filepath.Join(root, filepath.FromSlash(rel))
			storetest.NoErr(t, os.MkdirAll(filepath.Dir(p), 0o750), "MkdirAll")
			storetest.NoErr(t, os.WriteFile(p, []byte(text), 0o600), "WriteFile "+rel)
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
	write(map[string]string{
		"README.md": "# Tides\n\nTide tables for the harbour. See docs/decisions.\n",
		"docs/decisions/0001-store-readings-in-sqlite.md": `---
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
`,
	})
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	git("", "init", "-q", "-b", "master")
	git("", "add", "-A")
	git("2026-10-01T09:00:00Z", "commit", "-q", "-m", "Decide where readings live")
	write(map[string]string{
		"docs/specs/sync.md":    "# Sync\n\nNext month we move the readings to Tidebase so the phone app can sync them.\n",
		"docs/specs/storage.md": "# Storage\n\nReadings stay in one file; Tidebase was turned down in decision 1.\n",
	})
	git("", "add", "-A")
	git("2026-10-05T09:00:00Z", "commit", "-q", "-m", "Write the specs")
	return root
}
