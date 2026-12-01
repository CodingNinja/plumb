package daemon_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
)

// inferGit runs git in dir with the commit dated at.
func inferGit(t *testing.T, dir string, at time.Time, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // G204: test setup in a temp dir
	cmd.Dir = dir
	date := at.UTC().Format(time.RFC3339)
	cmd.Env = append(testsupport.ScratchEnv(t), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date,
		"GIT_AUTHOR_NAME=Dana", "GIT_AUTHOR_EMAIL=dana@example.com", "GIT_COMMITTER_NAME=Dana", "GIT_COMMITTER_EMAIL=dana@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// saveAt writes a file and sets its save time.
func saveAt(t *testing.T, root, rel string, at time.Time) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	//plumblint:ignore repowrite a test writing its own t.TempDir() repository
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	//plumblint:ignore repowrite a test writing its own t.TempDir() repository
	if err := os.WriteFile(p, []byte("# "+rel+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

type inferredSession struct {
	id, agent, branch, rule, headAfter string
	conf                               float64
	started, ended                     int64
}

func inferredRows(t *testing.T, env *daemontest.Env) []inferredSession {
	t.Helper()
	rs, err := env.Daemon.Files().Ledger().Readers().QueryContext(t.Context(), `SELECT id, agent, COALESCE(branch,''), COALESCE(detection_rule,''), COALESCE(head_after_oid,''),
 confidence, started_at, COALESCE(ended_at,0) FROM agent_sessions WHERE detection = 'inferred' ORDER BY started_at`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rs.Close() }()
	var out []inferredSession
	for rs.Next() {
		var s inferredSession
		if err := rs.Scan(&s.id, &s.agent, &s.branch, &s.rule, &s.headAfter, &s.conf, &s.started, &s.ended); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// TestInferSessionsFromARepository: a trailer commit on claude/fix-trim and, later, a burst of new files with
// agent-style notes in the working copy become two inferred sessions; a trailer commit inside a hooked session's
// window does not; a second pass changes nothing; a hooked session reported later takes the inferred one's place.
func TestInferSessionsFromARepository(t *testing.T) {
	now := storetest.Epoch // the daemon's fixed clock
	var agentCommit, absorbedCommit string
	env := daemontest.OpenPlainAt(t, func(root string) {
		inferGit(t, root, now.Add(-5*time.Hour), "init", "-q", "-b", "main")
		inferGit(t, root, now.Add(-5*time.Hour), "add", "-A")
		inferGit(t, root, now.Add(-5*time.Hour), "commit", "-q", "-m", "Start")
		inferGit(t, root, now.Add(-5*time.Hour), "checkout", "-q", "-b", "claude/fix-trim")
		saveAt(t, root, "src/trim.go", now.Add(-3*time.Hour-time.Minute))
		saveAt(t, root, "docs/TRIM_SUMMARY.md", now.Add(-3*time.Hour-time.Minute))
		inferGit(t, root, now.Add(-3*time.Hour), "add", "-A")
		inferGit(t, root, now.Add(-3*time.Hour), "commit", "-q", "-m", "Fix trim\n\nCo-Authored-By: Claude <noreply@anthropic.com>")
		agentCommit = inferGit(t, root, now, "rev-parse", "HEAD")
		saveAt(t, root, "src/hooked.go", now.Add(-2*time.Hour-time.Minute))
		inferGit(t, root, now.Add(-2*time.Hour), "add", "-A")
		inferGit(t, root, now.Add(-2*time.Hour), "commit", "-q", "-m", "Hooked work\n\nCo-Authored-By: Claude <noreply@anthropic.com>")
		absorbedCommit = inferGit(t, root, now, "rev-parse", "HEAD")
		burstAt := now.Add(-30 * time.Minute)
		for i := range 8 {
			saveAt(t, root, fmt.Sprintf("gen/part%d.go", i), burstAt.Add(time.Duration(i)*5*time.Second))
		}
		saveAt(t, root, "IMPLEMENTATION_PLAN.md", burstAt.Add(45*time.Second))
		saveAt(t, root, "API_ANALYSIS.md", burstAt.Add(50*time.Second))
	})
	ctx := t.Context()
	repoID := env.Repo.ID().String()
	led := env.Daemon.Files().Ledger()
	hookedStart, hookedEnd := now.Add(-2*time.Hour-5*time.Minute).UnixMilli(), now.Add(-2*time.Hour+5*time.Minute).UnixMilli()
	if err := led.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO agent_sessions(id, repo_id, agent, detection, confidence, started_at, ended_at) VALUES ('hook-1', ?, 'claude-code', 'hooked', 1.0, ?, ?)`,
			repoID, hookedStart, hookedEnd)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	n, err := env.Daemon.InferSessions(ctx)
	if err != nil {
		t.Fatalf("InferSessions: %v", err)
	}
	got := inferredRows(t, env)
	if n != 2 || len(got) != 2 {
		t.Fatalf("InferSessions = %d, rows %+v; want 2 inferred sessions", n, got)
	}
	a, b := got[0], got[1]
	if !strings.HasPrefix(a.id, "inf_") || a.agent != "claude-code" || a.branch != "claude/fix-trim" || a.conf != 0.94 ||
		a.headAfter != agentCommit || a.ended == 0 {
		t.Fatalf("commit session = %+v", a)
	}
	for _, want := range []string{"Plumb thinks Claude Code did this work", "a commit says it was made with Claude Code", "the branch claude/fix-trim", "best guess"} {
		if !strings.Contains(a.rule, want) {
			t.Errorf("reason %q lacks %q", a.rule, want)
		}
	}
	if a.headAfter == absorbedCommit {
		t.Fatal("the commit inside the hooked session's window fed an inferred session")
	}
	// Burst (0.5) + branch (0.4) + agent-style notes (0.3) = 1 - 0.5*0.6*0.7 = 0.79; nothing was committed.
	if !strings.HasPrefix(b.id, "inf_") || b.conf != 0.79 || b.agent != "claude-code" || b.headAfter != "" ||
		!strings.Contains(b.rule, "10 files were saved within one minute") || !strings.Contains(b.rule, "IMPLEMENTATION_PLAN.md") {
		t.Fatalf("burst session = %+v", b)
	}
	for _, s := range got {
		if s.started >= hookedStart && s.started <= hookedEnd {
			t.Fatalf("an inferred session starts inside the hooked one: %+v", s)
		}
	}
	// The files each session changed are its touches, for the receipt.
	touches := func(id string) []string {
		rs, err := env.Daemon.Files().Activity().Readers().QueryContext(ctx, `SELECT path || ':' || change FROM session_file_touches WHERE session_id = ? ORDER BY path`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rs.Close() }()
		var out []string
		for rs.Next() {
			var s string
			_ = rs.Scan(&s)
			out = append(out, s)
		}
		return out
	}
	if tc := touches(a.id); !slices.Equal(tc, []string{"docs/TRIM_SUMMARY.md:created", "src/trim.go:created"}) {
		t.Fatalf("commit session touches = %v", tc)
	}
	if tc := touches(b.id); len(tc) != 10 || !slices.Contains(tc, "IMPLEMENTATION_PLAN.md:created") {
		t.Fatalf("burst session touches = %v", tc)
	}

	// Agents lists them with how they were seen and why Plumb thinks an agent did the work.
	res, err := env.Daemon.AgentSessions(ctx, &gen.AgentsSessionsParams{RepoPath: env.Root})
	if err != nil {
		t.Fatal(err)
	}
	var rc *gen.AgentSessionReceipt
	for i := range res.Sessions {
		if res.Sessions[i].SessionID == a.id {
			rc = &res.Sessions[i]
		}
	}
	if rc == nil || rc.Detection != gen.AgentDetectionInferred || rc.Confidence != 0.94 || rc.DetectionReason != a.rule ||
		rc.Live || !slices.Contains(rc.FilesWritten, "src/trim.go") || !slices.Contains(rc.DocsWritten, "docs/TRIM_SUMMARY.md") ||
		!slices.ContainsFunc(rc.CouldNotVerify, func(s string) bool { return strings.Contains(s, "can't tell what the agent read") }) {
		t.Fatalf("inferred receipt = %+v", rc)
	}

	// A second pass finds the same sessions and changes nothing.
	if n, err := env.Daemon.InferSessions(ctx); err != nil || n != 0 {
		t.Fatalf("second pass = %d, %v; want no change", n, err)
	}
	if again := inferredRows(t, env); !slices.Equal(again, got) {
		t.Fatalf("second pass changed the rows: %+v", again)
	}

	// The hooks report the burst's session after all: the hooked session wins and the inferred one goes.
	if err := led.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO agent_sessions(id, repo_id, agent, detection, confidence, started_at, ended_at) VALUES ('hook-2', ?, 'claude-code', 'hooked', 1.0, ?, ?)`,
			repoID, now.Add(-40*time.Minute).UnixMilli(), now.Add(-20*time.Minute).UnixMilli())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.InferSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if left := inferredRows(t, env); len(left) != 1 || left[0].id != a.id {
		t.Fatalf("after the hooked session = %+v; want only %s", left, a.id)
	}
	if tc := touches(b.id); len(tc) != 0 {
		t.Fatalf("the removed session's touches remain: %v", tc)
	}
}

// TestInferSessionsEndsALiveRowNoPassFinds: a stored live inferred row that a later pass no longer finds (branch
// deleted, history rewritten) is ended as quiet at its last event, not left running forever or deleted.
func TestInferSessionsEndsALiveRowNoPassFinds(t *testing.T) {
	now := storetest.Epoch
	env := daemontest.OpenPlainAt(t, func(root string) {
		inferGit(t, root, now.Add(-5*time.Hour), "init", "-q", "-b", "main")
		inferGit(t, root, now.Add(-5*time.Hour), "add", "-A")
		inferGit(t, root, now.Add(-5*time.Hour), "commit", "-q", "-m", "Start")
	})
	ctx := t.Context()
	started := now.Add(-2 * time.Hour).UnixMilli()
	if err := env.Daemon.Files().Ledger().Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO agent_sessions(id, repo_id, agent, detection, confidence, started_at) VALUES ('inf_gone', ?, 'claude-code', 'inferred', 0.5, ?)`,
			env.Repo.ID().String(), started)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.InferSessions(ctx); err != nil {
		t.Fatal(err)
	}
	rows := inferredRows(t, env)
	if len(rows) != 1 || rows[0].id != "inf_gone" || rows[0].ended != started {
		t.Fatalf("rows = %+v; want inf_gone ended at %d", rows, started)
	}
	var reason string
	if err := env.Daemon.Files().Ledger().Readers().QueryRowContext(ctx, `SELECT end_reason FROM agent_sessions WHERE id = 'inf_gone'`).Scan(&reason); err != nil || reason != "quiet" {
		t.Fatalf("end_reason = %q, %v", reason, err)
	}
}
