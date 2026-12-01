package daemon_test

import (
	"fmt"
	"os"
	"path/filepath"
	"plumb.app/backend/internal/daemon/daemontest"
	"testing"
)

// TestActivityFollowsHookEvents: a SessionStart makes a live session, a document write updates its count, and a
// SessionEnd moves it to the ended list a subscriber asked about.
func TestActivityFollowsHookEvents(t *testing.T) {
	env := daemontest.Open(t, fixture)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(spool, "2026-11-28.jsonl")
	now := env.Daemon.Clock().Now().UnixMilli()
	line := func(t int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":"act-1","cwd":%q,%s}}`+"\n", t, env.Root, body)
	}
	write := func(s string) {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()

	live, ended, err := env.Daemon.AgentActivity(ctx, "", nil)
	if err != nil || len(live) != 0 || len(ended) != 0 {
		t.Fatalf("before any hook: %v %v %v", live, ended, err)
	}
	write(line(now-3000, `"hook_event_name":"SessionStart"`))
	live, _, err = env.Daemon.AgentActivity(ctx, "", nil)
	if err != nil || len(live) != 1 || live[0].SessionID != "act-1" || !live[0].Live || live[0].Agent != "claude-code" || live[0].DocsTouched != 0 {
		t.Fatalf("after start: %+v %v", live, err)
	}
	if err := live[0].Validate(); err != nil {
		t.Error(err)
	}
	write(line(now-2000, `"hook_event_name":"PostToolUse","tool_name":"Write","path":`+q(filepath.Join(env.Root, "notes.md"))+`,"change":"created"`))
	live, _, _ = env.Daemon.AgentActivity(ctx, "", []string{"act-1"})
	if len(live) != 1 || live[0].DocsTouched != 1 {
		t.Fatalf("after a document write: %+v", live)
	}
	if other, _, _ := env.Daemon.AgentActivity(ctx, "no-such-repo", nil); len(other) != 0 {
		t.Errorf("another repository sees %+v", other)
	}
	write(line(now-1000, `"hook_event_name":"SessionEnd","reason":"clear"`))
	live, ended, err = env.Daemon.AgentActivity(ctx, "", []string{"act-1"})
	if err != nil || len(live) != 0 || len(ended) != 1 || ended[0].Live || ended[0].EndedAt.IsZero() || ended[0].DocsTouched != 1 {
		t.Fatalf("after end: live=%+v ended=%+v %v", live, ended, err)
	}
}
