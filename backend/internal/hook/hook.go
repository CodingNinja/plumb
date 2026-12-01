// Package hook is the whole of plumb-hook (AM1 §3, APP_DESIGN §8.3): read one Claude Code hook event from stdin and
// either append one spool line, make one request to plumbd, or print the pre-rendered SessionStart briefing.
// It fails open: every error ends in exit code 0 with no output, so a broken Plumb never blocks an agent.
//
// The package is deliberately small. It must not import internal/store, internal/protocol/dispatch or any SQLite
// driver (a test checks the import graph), because a process spawned on every tool call pays for every package it
// links.
package hook

import (
	"context"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"time"
)

// RequestTimeout bounds the one request to plumbd (APP_DESIGN §8.3: 250 ms, fails open).
const RequestTimeout = 250 * time.Millisecond

// maxStdin caps what the hook reads; a hook event larger than a spool line (64 KiB) is dropped anyway.
const maxStdin = 1 << 20

// Event names the hook acts on. Any other name is accepted and spooled.
const (
	EventSessionStart = "SessionStart"
	EventPreToolUse   = "PreToolUse"
)

// Env is everything the hook reads from its surroundings, so tests need no globals.
type Env struct {
	DataDir string
	Now     func() time.Time
	Stdin   io.Reader
	Stdout  io.Writer
	// Ask performs the one request to the daemon for events that need an answer. Nil means RequestOverSocket.
	Ask func(ctx context.Context, socket, session string) error
	// Check asks the daemon which documents a session's written code affects and the session has not updated (the
	// Stop hook). Nil means CheckOverSocket.
	Check func(ctx context.Context, socket, session, cwd string) ([]string, error)
}

// DataDir resolves the data directory the way plumbd does: $PLUMB_DATA_DIR, else <user config dir>/Plumb.
func DataDir() string {
	if d := os.Getenv("PLUMB_DATA_DIR"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "Plumb")
}

// Run handles one event and returns the process exit code, which is always 0.
func Run(ctx context.Context, env *Env) int {
	raw, err := io.ReadAll(io.LimitReader(env.Stdin, maxStdin))
	if err != nil || env.DataDir == "" {
		return 0
	}
	var ev input
	if json.Unmarshal(raw, &ev) != nil || ev.SessionID == "" || ev.Name == "" {
		return 0
	}
	now := env.Now()
	// Only a folder the person added to Plumb (or one of its worktrees) is ever recorded (fp-01): a session in any
	// other project leaves no spool line. The briefing, the Stop check and the PreToolUse request still run.
	record := Registered(env.DataDir, ev.Cwd)
	switch ev.Name {
	case EventSessionStart:
		sessionStart(env, &ev, record)
	case EventPostToolUse:
		if record {
			postToolUse(env, &ev)
		}
	case EventSessionEnd:
		sessionEnd(env, &ev, record)
	case EventStop:
		stop(ctx, env, &ev)
	case EventPreToolUse:
		ask := env.Ask
		if ask == nil {
			ask = RequestOverSocket
		}
		ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
		defer cancel()
		// Fail open: an unreachable or slow daemon means "no objection". Spool the event so it is not lost.
		if ask(ctx, SocketPath(env.DataDir), ev.SessionID) != nil && record {
			_ = AppendSpool(filepath.Join(env.DataDir, "spool"), now, raw)
		}
	default:
		if record {
			_ = AppendSpool(filepath.Join(env.DataDir, "spool"), now, raw)
		}
	}
	return 0
}

// SocketPath is the local door: <data>/run/plumb.sock (the same layout as internal/server, which the hook must not import).
func SocketPath(dataDir string) string { return filepath.Join(dataDir, "run", "plumb.sock") }
