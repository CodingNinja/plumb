package daemon_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
)

// spoolLines is one session: start, a read of a document, an edit of a source file, a new document, and the end.
func spoolLines(root, session string, base int64) string {
	ev := func(t int64, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":%q,"cwd":%q,%s}}`+"\n", base+t, session, root, body)
	}
	return ev(0, `"hook_event_name":"SessionStart","head":"`+strings.Repeat("a", 40)+`"`) +
		ev(1000, `"hook_event_name":"PostToolUse","tool_name":"Read","path":`+q(filepath.Join(root, "README.md"))+`,"change":"read","oid":"`+strings.Repeat("b", 40)+`"`) +
		ev(2000, `"hook_event_name":"PostToolUse","tool_name":"Edit","path":`+q(filepath.Join(root, "src", "main.go"))+`,"change":"modified"`) +
		ev(3000, `"hook_event_name":"PostToolUse","tool_name":"Write","path":`+q(filepath.Join(root, "notes.md"))+`,"change":"created"`) +
		ev(3500, `"hook_event_name":"PostToolUse","tool_name":"Edit","path":`+q(filepath.Join(root, "notes.md"))+`,"change":"modified"`) +
		ev(3600, `"hook_event_name":"PostToolUse","tool_name":"Edit","path":"/somewhere/else.go","change":"modified"`) +
		ev(4000, `"hook_event_name":"SessionEnd","reason":"clear","head":"`+strings.Repeat("c", 40)+`"`)
}

func q(s string) string { return `"` + s + `"` }

func TestSpoolIngestRecordsASessionAndIsIdempotent(t *testing.T) {
	env := daemontest.OpenPlain(t)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	lines := spoolLines(env.Root, "sess-1", 1_700_000_000_000)
	// The last line is still being written: no newline yet.
	partial := `{"v":1,"t":1700000009000,"event":{"session_id":"sess-1","cwd":"` + env.Root + `","hook_event_name":"PostToolUse"`
	file := filepath.Join(spool, "2026-11-25.jsonl")
	if err := os.WriteFile(file, []byte(lines+partial), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := env.Daemon.IngestSpool(t.Context())
	if err != nil || n != 6 { // the line outside every repository and the partial line do not count
		t.Fatalf("IngestSpool = %d, %v", n, err)
	}
	if n, err := env.Daemon.IngestSpool(t.Context()); err != nil || n != 0 {
		t.Fatalf("second pass = %d, %v; want nothing new", n, err)
	}
	res, err := env.Daemon.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root})
	if err != nil || len(res.Sessions) != 1 {
		t.Fatalf("sessions = %v, %v", res, err)
	}
	s := res.Sessions[0]
	if s.SessionID != "sess-1" || s.Live || s.Agent != "claude-code" || s.EndedAt.IsZero() ||
		s.HeadBefore != strings.Repeat("a", 40) || s.HeadAfter != strings.Repeat("c", 40) {
		t.Fatalf("session = %+v", s)
	}
	if s.FilesReadCount != 1 || !slices.Equal(s.FilesRead, []string{"README.md"}) || !slices.Equal(s.DocsRead, []string{"README.md"}) {
		t.Fatalf("reads = %+v", s)
	}
	if s.FilesWrittenCount != 2 || !slices.Equal(s.FilesWritten, []string{"src/main.go", "notes.md"}) || !slices.Equal(s.DocsWritten, []string{"notes.md"}) {
		t.Fatalf("writes = %+v", s)
	}
	if !s.ImpactChecked && len(s.DocsToUpdate) != 0 {
		t.Fatalf("impact not checked but docs listed: %+v", s)
	}
	// The partial line completes; the same session gets one more read.
	more := `,"tool_name":"Read","path":` + q(filepath.Join(env.Root, "CHANGELOG.md")) + `,"change":"read"}}` + "\n"
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(more); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if n, err := env.Daemon.IngestSpool(t.Context()); err != nil || n != 1 {
		t.Fatalf("after completing the line = %d, %v", n, err)
	}
	// Replaying the same lines from another file (offset 0) changes nothing: the rows are upserts.
	if err := os.WriteFile(filepath.Join(spool, "2026-11-26.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := env.Daemon.IngestSpool(t.Context()); err != nil || n != 6 {
		t.Fatalf("replay = %d, %v", n, err)
	}
	res2, err := env.Daemon.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root, SessionID: "sess-1"})
	if err != nil || len(res2.Sessions) != 1 {
		t.Fatalf("sessions = %v, %v", res2, err)
	}
	s2 := res2.Sessions[0]
	if s2.FilesReadCount != 2 || s2.FilesWrittenCount != 2 || s2.Live {
		t.Fatalf("after the replay: %+v", s2)
	}
	// Another repository path or session id finds nothing.
	for _, p := range []*gen.AgentsSessionsParams{{RepoPath: t.TempDir()}, {SessionID: "nope"}} {
		if r, err := env.Daemon.AgentSessions(t.Context(), p); err != nil || len(r.Sessions) != 0 {
			t.Fatalf("%+v = %v, %v", p, r, err)
		}
	}
}

func TestASessionWithNoEndStaysLiveAndAnEventReopensAnEndedOne(t *testing.T) {
	env := daemontest.OpenPlain(t)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	now := env.Daemon.Clock().Now().UnixMilli()
	ev := func(t int64, session, body string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":%q,"cwd":%q,%s}}`+"\n", t, session, env.Root, body)
	}
	body := ev(now-1000, "live", `"hook_event_name":"SessionStart"`) +
		ev(now-5000, "again", `"hook_event_name":"SessionStart"`) + ev(now-4000, "again", `"hook_event_name":"SessionEnd"`) +
		ev(now-100, "again", `"hook_event_name":"SessionStart","source":"resume"`)
	if err := os.WriteFile(filepath.Join(spool, "2026-11-25.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := env.Daemon.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root})
	if err != nil || len(res.Sessions) != 2 {
		t.Fatalf("sessions = %v, %v", res, err)
	}
	for _, s := range res.Sessions {
		if !s.Live || !s.EndedAt.IsZero() {
			t.Errorf("%s should be live: %+v", s.SessionID, s)
		}
	}
}

// The agents.sessions op (service/agents) finds the daemon's method through this interface.
var _ interface {
	AgentSessions(context.Context, *gen.AgentsSessionsParams) (*gen.AgentsSessionsResult, error)
} = (*daemon.Daemon)(nil)

func TestReceiptListsMCPToolsAndSaysWhenGitCannotBeChecked(t *testing.T) {
	env := daemontest.OpenPlain(t)
	spool := filepath.Join(env.Config.DataDir, "spool")
	if err := os.MkdirAll(spool, 0o700); err != nil {
		t.Fatal(err)
	}
	base := int64(1_700_100_000_000)
	mcp := func(t int64, tool string) string {
		return fmt.Sprintf(`{"v":1,"t":%d,"event":{"session_id":"sess-m","cwd":%q,"hook_event_name":"PostToolUse","tool_name":%q,"change":"mcp"}}`+"\n", base+t, env.Root, tool)
	}
	lines := spoolLines(env.Root, "sess-m", base) + mcp(500, "mcp__plumb__search") + mcp(600, "mcp__plumb__search") + mcp(700, "mcp__other__x")
	if err := os.WriteFile(filepath.Join(spool, "2026-11-27.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Daemon.IngestSpool(t.Context()); err != nil {
		t.Fatal(err)
	}
	res, err := env.Daemon.AgentSessions(t.Context(), &gen.AgentsSessionsParams{RepoPath: env.Root, SessionID: "sess-m"})
	if err != nil || len(res.Sessions) != 1 {
		t.Fatalf("sessions = %v, %v", res, err)
	}
	s := res.Sessions[0]
	if len(s.MCPTools) != 2 || s.MCPTools[0].Tool != "mcp__plumb__search" || s.MCPTools[0].Calls != 2 || s.MCPTools[1].Calls != 1 {
		t.Fatalf("mcp tools = %+v", s.MCPTools)
	}
	if s.GitCheck == nil || s.GitCheck.Checked {
		t.Fatalf("git check = %+v; want present and not checked (the heads are not real commits)", s.GitCheck)
	}
}
