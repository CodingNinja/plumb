package transcripts

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// AdapterClaudeCode is the adapter name stored with every transcript it parsed.
const AdapterClaudeCode = "claude-code@1"

// AgentClaudeCode is the agent's display name.
const AgentClaudeCode = "Claude Code"

// MaxResultText caps the text kept of one tool result; MaxLine is the longest line read (longer lines are kept as
// opaque turns without their content).
const (
	MaxResultText = 64 << 10
	MaxLine       = 64 << 20
)

// knownSkipped are Claude Code line types that carry no conversation: bookkeeping the app writes for itself. They
// are skipped, not kept as opaque turns, so a review's timeline is the conversation.
var knownSkipped = map[string]bool{
	"queue-operation": true, "data-flow-records": true, "api-request": true, "api-request-blob": true,
	"api-request-shape": true, "atis-latch": true, "last-prompt": true, "ai-title": true, "session-owner": true,
	"file-history-snapshot": true, "file-history-delta": true, "tools-used": true, "bridge-session": true,
	"cost-state": true, "meta": true, "summary": true, "progress": true, "custom-title": true,
}

type ccLine struct {
	Type             string          `json:"type"`
	Subtype          string          `json:"subtype"`
	SessionID        string          `json:"sessionId"`
	Cwd              string          `json:"cwd"`
	GitBranch        string          `json:"gitBranch"`
	Version          string          `json:"version"`
	Timestamp        string          `json:"timestamp"`
	IsSidechain      bool            `json:"isSidechain"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	Message          *ccMessage      `json:"message"`
	ToolUseResult    json.RawMessage `json:"toolUseResult"`
	Attachment       *struct {
		Type string `json:"type"`
	} `json:"attachment"`
}

type ccMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type ccBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

type ccInput struct {
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Path         string `json:"path"`
	Offset       int    `json:"offset"`
	Limit        int    `json:"limit"`
	Command      string `json:"command"`
	Pattern      string `json:"pattern"`
	URL          string `json:"url"`
	Query        string `json:"query"`
	Description  string `json:"description"`
}

type ccToolResult struct {
	File *struct {
		FilePath  string `json:"filePath"`
		StartLine int    `json:"startLine"`
		NumLines  int    `json:"numLines"`
	} `json:"file"`
}

// Parse reads a Claude Code session file (claude-code@1). It is tolerant: unknown line types become opaque turns
// and unreadable lines are skipped. It fails with ErrUnknownFormat when the first line is not a JSON object or no
// line is a user or assistant message.
func Parse(r io.Reader) (*Transcript, error) {
	br := bufio.NewReaderSize(r, 1<<20)
	t := &Transcript{Adapter: AdapterClaudeCode, Agent: AgentClaudeCode}
	calls := map[string][2]int{} // tool_use id -> (turn index, tool index)
	messages, lineNo, sawJSON := 0, 0, false
	for {
		raw, err := readLine(br)
		if len(raw) > 0 || !errors.Is(err, io.EOF) {
			lineNo++
		}
		raw = bytes.TrimSpace(raw)
		if len(raw) > 0 {
			var l ccLine
			if jerr := json.Unmarshal(raw, &l); jerr != nil || l.Type == "" {
				if !sawJSON {
					return nil, ErrUnknownFormat
				}
				t.Skipped++
			} else {
				sawJSON = true
				if t.addLine(&l, lineNo, calls) {
					messages++
				}
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, errLineTooLong) {
			t.Skipped++
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("transcripts: read: %w", err)
		}
	}
	if messages == 0 {
		return nil, ErrUnknownFormat
	}
	for i := range t.Turns {
		t.Turns[i].N = i + 1
	}
	return t, nil
}

var errLineTooLong = errors.New("transcripts: line too long")

// readLine returns the next line without its newline. A line over MaxLine is consumed and reported as
// errLineTooLong.
func readLine(br *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		if len(buf)+len(chunk) > MaxLine {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = br.ReadSlice('\n')
			}
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			return nil, errLineTooLong
		}
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return bytes.TrimSuffix(buf, []byte("\n")), err
	}
}

// addLine adds the line's turn, if it has one. It reports whether the line was a user or assistant message.
func (t *Transcript) addLine(l *ccLine, line int, calls map[string][2]int) bool {
	if t.SessionID == "" {
		t.SessionID = l.SessionID
	}
	if l.Type == "user" || l.Type == "assistant" {
		if t.CWD == "" {
			t.CWD = l.Cwd
		}
		if t.Branch == "" {
			t.Branch = l.GitBranch
		}
		if t.AgentVersion == "" {
			t.AgentVersion = l.Version
		}
	}
	at, err := time.Parse(time.RFC3339Nano, l.Timestamp)
	if err != nil {
		at = time.Time{}
	}
	at = at.UTC()
	tu := Turn{Line: line, At: at}
	switch {
	case l.IsSidechain:
		t.Skipped++ // a sub-agent's own conversation: not what the main agent saw
		return false
	case l.Type == "user" || l.Type == "assistant":
		if l.Message == nil {
			t.Skipped++
			return false
		}
		if !t.message(l, &tu, calls) {
			t.Skipped++
			return false
		}
		t.Turns = append(t.Turns, tu)
		return true
	case l.Type == "system" && l.Subtype == "compact_boundary":
		tu.Role, tu.Type, tu.Text = RoleSystem, TypeCompaction, "The conversation was compacted: earlier turns were summarised for the agent."
	case l.Type == "attachment" && l.Attachment != nil && l.Attachment.Type == "instructions":
		tu.Role, tu.Type, tu.Text = RoleSystem, TypeInstructionLoad, "Project instructions were loaded."
	case l.Type == "system" || l.Type == "attachment" || knownSkipped[l.Type]:
		t.Skipped++
		return false
	default:
		tu.Role, tu.Type, tu.Text = RoleSystem, TypeOpaque, l.Type
	}
	t.Turns = append(t.Turns, tu)
	return false
}

// message fills tu from a user or assistant line; false when the line has nothing to show (thinking only, a meta
// line Claude Code adds for itself).
func (t *Transcript) message(l *ccLine, tu *Turn, calls map[string][2]int) bool {
	c := bytes.TrimSpace(l.Message.Content)
	if len(c) > 0 && c[0] == '"' {
		var s string
		if json.Unmarshal(c, &s) != nil || l.IsMeta || strings.TrimSpace(s) == "" {
			return false
		}
		tu.Role, tu.Type, tu.Text = RoleUser, TypeMessage, s
		if l.Type == "assistant" {
			tu.Role = RoleAssistant
		}
		if l.IsCompactSummary {
			tu.Role, tu.Type = RoleSystem, TypeCompaction
		}
		return true
	}
	var blocks []ccBlock
	if json.Unmarshal(c, &blocks) != nil {
		return false
	}
	var texts, results []string
	for i := range blocks {
		b := &blocks[i]
		switch b.Type {
		case "text":
			if strings.TrimSpace(b.Text) != "" {
				texts = append(texts, b.Text)
			}
		case "tool_use":
			call, summary := toolCall(b)
			calls[b.ID] = [2]int{len(t.Turns), len(tu.Tools)}
			tu.Tools = append(tu.Tools, call)
			if summary != "" {
				texts = append(texts, summary)
			}
		case "tool_result":
			if tu.ToolUseID == "" {
				tu.ToolUseID = b.ToolUseID
			}
			results = append(results, resultText(b.Content))
		}
	}
	switch {
	case len(results) > 0:
		tu.Role, tu.Type = RoleTool, TypeToolResult
		tu.Text = capText(strings.Join(results, "\n"), MaxResultText)
		t.fillRange(tu.ToolUseID, l.ToolUseResult, calls)
		return true
	case l.IsMeta:
		return false
	case len(tu.Tools) > 0:
		tu.Role, tu.Type = RoleAssistant, TypeToolCall
	case len(texts) > 0:
		tu.Role, tu.Type = RoleAssistant, TypeMessage
		if l.Type == "user" {
			tu.Role = RoleUser
		}
	default:
		return false
	}
	if l.IsCompactSummary {
		tu.Role, tu.Type = RoleSystem, TypeCompaction
	}
	tu.Text = strings.Join(texts, "\n\n")
	return true
}

// toolCall is the call and a one-line summary of what it asked for (a command, a pattern, an address).
func toolCall(b *ccBlock) (ToolCall, string) {
	call := ToolCall{ID: b.ID, Name: b.Name}
	var in ccInput
	_ = json.Unmarshal(b.Input, &in) // tolerant: an input of another shape has no path
	call.Path = firstNonEmpty(in.FilePath, in.NotebookPath, in.Path)
	if readTools[b.Name] {
		call.LineStart = max(in.Offset, 1)
		if in.Limit > 0 {
			call.LineEnd = call.LineStart + in.Limit - 1
		}
	}
	switch {
	case in.Command != "":
		return call, "$ " + capText(in.Command, 2<<10)
	case in.Pattern != "":
		return call, b.Name + " " + in.Pattern
	case in.URL != "":
		return call, b.Name + " " + in.URL
	case in.Query != "":
		return call, b.Name + " " + in.Query
	case in.Description != "" && call.Path == "":
		return call, b.Name + ": " + in.Description
	}
	return call, ""
}

// fillRange sets a Read call's line range from what its result says it returned (Claude Code records the start
// line and the number of lines), which is exact even when the limit ran past the end of the file.
func (t *Transcript) fillRange(id string, raw json.RawMessage, calls map[string][2]int) {
	at, ok := calls[id]
	if !ok || len(raw) == 0 || raw[0] != '{' {
		return
	}
	var res ccToolResult
	if json.Unmarshal(raw, &res) != nil || res.File == nil || res.File.NumLines <= 0 {
		return
	}
	c := &t.Turns[at[0]].Tools[at[1]]
	if !readTools[c.Name] {
		return
	}
	c.LineStart = max(res.File.StartLine, 1)
	c.LineEnd = c.LineStart + res.File.NumLines - 1
}

// gutter is the line-number prefix Claude Code's Read puts on every line ("    45→" or "    45\t").
var gutter = regexp.MustCompile(`(?m)^ *\d+(→|\t)`)

// resultText is a tool result's text: a string, or the text blocks of a list, without the line-number gutter.
func resultText(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	var s string
	if len(raw) > 0 && raw[0] == '"' {
		_ = json.Unmarshal(raw, &s)
	} else {
		var blocks []ccBlock
		_ = json.Unmarshal(raw, &blocks)
		parts := make([]string, 0, len(blocks))
		for i := range blocks {
			if blocks[i].Type == "text" {
				parts = append(parts, blocks[i].Text)
			}
		}
		s = strings.Join(parts, "\n")
	}
	return gutter.ReplaceAllString(s, "")
}

// capText cuts s to at most n bytes without splitting a UTF-8 sequence.
func capText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut]
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
