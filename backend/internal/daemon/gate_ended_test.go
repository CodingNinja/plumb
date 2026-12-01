package daemon_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/store/infra"
)

// Sessions Plumb cannot judge (their repository is not registered here) must not hide a judgeable session behind
// them: the pass skips them and still writes the verdict of the later one.
func TestGateEndedSessionsSkipsUnjudgeableOnes(t *testing.T) {
	env := daemontest.Open(t, "entropy-small/telltale")
	now := env.Daemon.Clock().Now().UnixMilli()
	const hour = int64(3_600_000)
	if err := env.Daemon.Files().Ledger().Update(t.Context(), func(tx *infra.Tx) error {
		for i := range 8 {
			ended := now - 20*hour + int64(i)*60_000
			if _, err := tx.Exec(`INSERT INTO agent_sessions (id, repo_id, agent, detection, started_at, ended_at)
				VALUES (?, 'repo-not-here', 'claude-code', 'hooked', ?, ?)`, fmt.Sprintf("orphan-%d", i), ended-1000, ended); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ev := func(at int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":"sess-real","cwd":%q,%s}}`+"\n", now-10_000+at, env.Root, body)
	}
	lines := ev(0, `"hook_event_name":"SessionStart"`) + ev(5000, `"hook_event_name":"SessionEnd","reason":"exit"`)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spool, "2026-11-28.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.IngestSpool(t.Context()); err != nil {
		t.Fatal(err)
	}

	n, err := env.Daemon.GateEndedSessions(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("GateEndedSessions = %d, %v; want the one judgeable session judged past 8 unjudgeable ones", n, err)
	}
	var rows int
	if err := env.Daemon.Files().Ledger().Readers().QueryRowContext(t.Context(),
		`SELECT count(*) FROM gate_results WHERE session_id = 'sess-real'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("verdict rows for the judgeable session = %d, %v; want 1", rows, err)
	}
}
