// Package transcripts reads agent session files for Session review (APP_DESIGN 4.5.22): the Claude Code adapter
// (claude-code@1) turns a session .jsonl into turns and the files the agent read, the secret scanner (13.4) replaces
// secrets before anything is stored, and the git resolver finds the revision of each file at the time it was read.
// Nothing here reads a transcript on its own: a caller passes the file the person chose (sessions.import), and
// Discover only lists files.
package transcripts

import (
	"errors"
	"time"
)

// ErrUnknownFormat means the file is not a session file this adapter understands.
var ErrUnknownFormat = errors.New("transcripts: not a Claude Code session file")

// Event types, as stored in activity.transcript_events.type.
const (
	TypeMessage         = "message"
	TypeToolCall        = "tool_call"
	TypeToolResult      = "tool_result"
	TypeCompaction      = "compaction"
	TypeInstructionLoad = "instruction_load"
	TypeOpaque          = "opaque"
)

// Roles of a turn.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"   // a tool's answer to the assistant
	RoleSystem    = "system" // compaction, instruction loads, events this adapter does not know
)

// Transcript is one parsed session.
type Transcript struct {
	Adapter      string // "claude-code@1"
	Agent        string // "Claude Code"
	AgentVersion string
	SessionID    string // the agent's own session id (Plumb's hooked sessions use the same id)
	CWD          string // the folder the session ran in
	Branch       string // the branch at the start of the session
	// Turns are the session's timeline in file order. Turn n is Turns[n-1]: every kept line is one turn (user
	// prompts, assistant messages and tool calls, tool results, compactions, instruction loads, and lines of a kind
	// this adapter does not know, kept as opaque). Lines the adapter knows carry no conversation (bookkeeping,
	// thinking, sub-agent side chains) are skipped and counted in Skipped.
	Turns   []Turn
	Skipped int
}

// Turn is one timeline row.
type Turn struct {
	N    int       // 1-based position in Turns
	Line int       // 1-based line of the file it came from
	Role string    // RoleUser, RoleAssistant, RoleTool or RoleSystem
	Type string    // TypeMessage, TypeToolCall, ...
	At   time.Time // zero when the line has no timestamp
	// Text is what the turn says: the message, a tool call's command or pattern, or what a tool returned (file
	// reads without their line-number gutter, capped at MaxResultText).
	Text  string
	Tools []ToolCall
	// ToolUseID links a tool result to its call.
	ToolUseID string
}

// ToolCall is one tool use in an assistant turn.
type ToolCall struct {
	ID   string
	Name string
	// Path is the file or folder the tool worked on, as the agent wrote it (usually absolute); empty for tools
	// without one (Bash, WebFetch).
	Path string
	// LineStart and LineEnd are the lines a Read got back (1-based, inclusive); 0 when not known.
	LineStart, LineEnd int
}

// Read is one file the agent read: a row of the context ledger.
type Read struct {
	Turn               int // the turn of the call
	At                 time.Time
	Path               string
	LineStart, LineEnd int
	// TokensEst is an estimate of the tokens the read put in the agent's context (a quarter of the characters it
	// got back); 0 when the result is not in the file.
	TokensEst int
}

// readTools are the tools whose calls are reads of a file.
var readTools = map[string]bool{"Read": true, "NotebookRead": true}

// Reads are the transcript's file reads, in turn order.
func (t *Transcript) Reads() []Read {
	results := map[string]int{} // tool_use_id -> characters returned
	for i := range t.Turns {
		if tu := &t.Turns[i]; tu.Type == TypeToolResult && tu.ToolUseID != "" {
			results[tu.ToolUseID] = len([]rune(tu.Text))
		}
	}
	var out []Read
	for i := range t.Turns {
		tu := &t.Turns[i]
		for _, c := range tu.Tools {
			if !readTools[c.Name] || c.Path == "" {
				continue
			}
			out = append(out, Read{Turn: tu.N, At: tu.At, Path: c.Path, LineStart: c.LineStart, LineEnd: c.LineEnd,
				TokensEst: (results[c.ID] + 3) / 4})
		}
	}
	return out
}

// StartedAt is the first turn's time; zero when no turn has one.
func (t *Transcript) StartedAt() time.Time {
	for i := range t.Turns {
		if !t.Turns[i].At.IsZero() {
			return t.Turns[i].At
		}
	}
	return time.Time{}
}

// EndedAt is the last turn's time; zero when no turn has one.
func (t *Transcript) EndedAt() time.Time {
	for i := len(t.Turns) - 1; i >= 0; i-- {
		if !t.Turns[i].At.IsZero() {
			return t.Turns[i].At
		}
	}
	return time.Time{}
}
