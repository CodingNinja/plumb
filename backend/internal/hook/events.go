package hook

import (
	"context"
	"crypto/sha1" //nolint:gosec // G505: a git blob id is a SHA-1; this is not a security use
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Events the hook records or answers (ag-03). PostToolUse is matched in settings to the file tools; the hook checks
// the tool name again, so a wider matcher costs one process and no spool line.
const (
	EventPostToolUse = "PostToolUse"
	EventSessionEnd  = "SessionEnd"
	EventStop        = "Stop"
)

const (
	// StopTimeout bounds the one daemon call of the Stop hook; settings give the whole hook 2 s.
	StopTimeout = 1500 * time.Millisecond
	// maxBlobSize is the largest file the hook hashes (APP_DESIGN 12.7: 256 KB); a bigger one is spooled without an id.
	maxBlobSize = 256 << 10
	// maxListed is how many documents the Stop line names.
	maxListed = 3
)

// input is the part of a Claude Code hook event the hook reads. Tool fields are read leniently: their shape differs
// between tools and Claude Code versions, and a field of an unexpected type must not lose the event.
type input struct {
	SessionID string         `json:"session_id"`
	Name      string         `json:"hook_event_name"`
	Cwd       string         `json:"cwd"`
	ToolName  string         `json:"tool_name"`
	ToolInput jsontext.Value `json:"tool_input"`
	Response  jsontext.Value `json:"tool_response"`
	Reason    string         `json:"reason"`
	Source    string         `json:"source"`
}

// spoolEvent is what the hook appends: a small, flat event the daemon reads without knowing Claude Code's shapes.
type spoolEvent struct {
	Session string `json:"session_id"`
	Name    string `json:"hook_event_name"`
	Cwd     string `json:"cwd,omitzero"`
	Tool    string `json:"tool_name,omitzero"`
	Path    string `json:"path,omitzero"`
	Change  string `json:"change,omitzero"` // read | created | modified
	OID     string `json:"oid,omitzero"`    // git blob id of the file after the call (before it, for a read)
	Offset  int64  `json:"offset,omitzero"`
	Limit   int64  `json:"limit,omitzero"`
	Head    string `json:"head,omitzero"`
	Reason  string `json:"reason,omitzero"`
	Source  string `json:"source,omitzero"`
}

// spool appends one event; an error is dropped (the hook never fails the agent).
func spool(env *Env, ev *spoolEvent) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_ = AppendSpool(filepath.Join(env.DataDir, "spool"), env.Now(), b)
}

// sessionStart prints the briefing, then records the start with HEAD when the folder is registered.
func sessionStart(env *Env, in *input, record bool) {
	writeBriefing(env, in.Cwd)
	if !record {
		return
	}
	spool(env, &spoolEvent{Session: in.SessionID, Name: EventSessionStart, Cwd: in.Cwd, Head: GitHead(in.Cwd), Source: in.Source})
}

// postToolUse spools a Read, Write, Edit, MultiEdit or NotebookEdit with the file's path and blob id.
func postToolUse(env *Env, in *input) {
	change := ""
	switch in.ToolName {
	case "Read":
		change = "read"
	case "Write":
		change = "modified"
		var r struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(in.Response, &r) == nil && r.Type == "create" {
			change = "created"
		}
	case "Edit", "MultiEdit", "NotebookEdit":
		change = "modified"
	default:
		if strings.HasPrefix(in.ToolName, "mcp__") { // an MCP tool call: only its name is kept, never its input
			spool(env, &spoolEvent{Session: in.SessionID, Name: EventPostToolUse, Cwd: in.Cwd, Tool: in.ToolName, Change: "mcp"})
		}
		return
	}
	var ti map[string]jsontext.Value
	if json.Unmarshal(in.ToolInput, &ti) != nil {
		return
	}
	path := stringOf(ti["file_path"])
	if path == "" {
		path = stringOf(ti["notebook_path"])
	}
	if path == "" {
		return
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(in.Cwd, path)
	}
	ev := &spoolEvent{Session: in.SessionID, Name: EventPostToolUse, Cwd: in.Cwd, Tool: in.ToolName, Path: filepath.Clean(path), Change: change, OID: BlobOID(path)}
	if change == "read" {
		ev.Offset, ev.Limit = intOf(ti["offset"]), intOf(ti["limit"])
	}
	spool(env, ev)
}

// sessionEnd records the end with HEAD (when the folder is registered) and forgets the Stop line shown for the session.
func sessionEnd(env *Env, in *input, record bool) {
	if record {
		spool(env, &spoolEvent{Session: in.SessionID, Name: EventSessionEnd, Cwd: in.Cwd, Head: GitHead(in.Cwd), Reason: in.Reason})
	}
	//plumblint:ignore repowrite the hook keeps its own marker under the data directory (decisions/ag-03-hooks.md)
	_ = os.Remove(stopMarker(env.DataDir, in.SessionID))
}

// stop makes the one daemon call and, when written source files affect documents the session has not updated, prints
// one non-blocking line (systemMessage). It prints the same line only once per session. Any failure prints nothing.
func stop(ctx context.Context, env *Env, in *input) {
	check := env.Check
	if check == nil {
		check = CheckOverSocket
	}
	ctx, cancel := context.WithTimeout(ctx, StopTimeout)
	defer cancel()
	docs, err := check(ctx, SocketPath(env.DataDir), in.SessionID, in.Cwd)
	if err != nil {
		return
	}
	msg := StopMessage(docs)
	marker := stopMarker(env.DataDir, in.SessionID)
	if msg == "" {
		//plumblint:ignore repowrite the hook keeps its own marker under the data directory (decisions/ag-03-hooks.md)
		_ = os.Remove(marker)
		return
	}
	if old, err := os.ReadFile(marker); err == nil && string(old) == msg { //nolint:gosec // G304: a name under the data directory built from a sanitised id
		return
	}
	_ = writeMarker(marker, msg)
	if b, err := json.Marshal(struct {
		Message string `json:"systemMessage"`
	}{msg}); err == nil {
		_, _ = env.Stdout.Write(append(b, '\n'))
	}
}

// writeMarker stores the line shown, under the data directory; false when it could not.
func writeMarker(marker, msg string) bool {
	//plumblint:ignore repowrite the hook keeps its own marker under the data directory (decisions/ag-03-hooks.md)
	if os.MkdirAll(filepath.Dir(marker), 0o700) != nil {
		return false
	}
	//plumblint:ignore repowrite the hook keeps its own marker under the data directory (decisions/ag-03-hooks.md)
	return os.WriteFile(marker, []byte(msg), 0o600) == nil
}

// StopMessage is the one line: "Plumb: 2 docs may need updating: X, Y". Paths with characters outside the sanitiser's
// set are left out (they could carry terminal control codes); "" when there is nothing to say.
func StopMessage(docs []string) string {
	var ok []string
	for _, d := range docs {
		if safePath(d) {
			ok = append(ok, d)
		}
	}
	if len(ok) == 0 {
		return ""
	}
	noun := "docs may"
	if len(ok) == 1 {
		noun = "doc may"
	}
	shown := ok[:min(len(ok), maxListed)]
	msg := fmt.Sprintf("Plumb: %d %s need updating: %s", len(ok), noun, strings.Join(shown, ", "))
	if len(ok) > len(shown) {
		msg += fmt.Sprintf(", and %d more", len(ok)-len(shown))
	}
	return msg
}

// safePath is the agent-text sanitiser's rule: ^[A-Za-z0-9._/-]{1,120}$.
func safePath(s string) bool {
	if s == "" || len(s) > 120 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '/' || c == '-') {
			return false
		}
	}
	return true
}

// stopMarker is the file that remembers the line the Stop hook showed for a session.
func stopMarker(dataDir, session string) string {
	var b strings.Builder
	for _, r := range session {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
		if b.Len() >= 100 {
			break
		}
	}
	return filepath.Join(dataDir, "run", "hook-stop", b.String()+".txt")
}

// BlobOID is the git blob id of the file's current content, or "" when the file is missing, not regular or over 256 KB.
func BlobOID(path string) string {
	f, err := os.Open(path) //nolint:gosec // G304: the path of a file the agent just used
	if err != nil {
		return ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxBlobSize {
		return ""
	}
	h := sha1.New() //nolint:gosec // G401: a git object id
	fmt.Fprintf(h, "blob %d\x00", fi.Size())
	if n, err := io.Copy(h, io.LimitReader(f, fi.Size())); err != nil || n != fi.Size() {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func stringOf(v jsontext.Value) string {
	var s string
	if json.Unmarshal(v, &s) != nil {
		return ""
	}
	return s
}

func intOf(v jsontext.Value) int64 {
	var n int64
	if json.Unmarshal(v, &n) != nil {
		return 0
	}
	return max(n, 0)
}
