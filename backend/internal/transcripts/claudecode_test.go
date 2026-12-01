package transcripts_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/transcripts"
)

func fixtureTranscript(t *testing.T) *transcripts.Transcript {
	t.Helper()
	f, err := os.Open(testsupport.Fixture(t, "small", "transcripts/transcriptBeliefTrace.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr, err := transcripts.Parse(f)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return tr
}

// The entropy-small session: 62 lines, every one a turn (n = line), 19 Read calls.
func TestTranscriptParseFixture(t *testing.T) {
	t.Parallel()
	tr := fixtureTranscript(t)
	if len(tr.Turns) != 62 || tr.Skipped != 0 {
		t.Fatalf("turns = %d skipped %d, want 62 and 0", len(tr.Turns), tr.Skipped)
	}
	if tr.SessionID != "58d9743d-05b0-8791-876a-fcbe50605230" || tr.CWD != "/work/telltale" || tr.Branch != "main" ||
		tr.AgentVersion != "2.0.0" || tr.Adapter != "claude-code@1" || tr.Agent != "Claude Code" {
		t.Errorf("header = %q %q %q %q %q %q", tr.SessionID, tr.CWD, tr.Branch, tr.AgentVersion, tr.Adapter, tr.Agent)
	}
	for i, tu := range tr.Turns {
		if tu.N != i+1 || tu.Line != i+1 {
			t.Fatalf("turn %d: n %d line %d", i+1, tu.N, tu.Line)
		}
	}
	if s := tr.StartedAt(); !s.Equal(time.Date(2026, 10, 19, 10, 49, 4, 0, time.UTC)) {
		t.Errorf("started %v", s)
	}
	first, last := tr.Turns[0], tr.Turns[61]
	if first.Role != "user" || first.Type != "message" || !strings.HasPrefix(first.Text, "Where did we get the S12X") {
		t.Errorf("turn 1 = %+v", first)
	}
	if last.Role != "assistant" || last.Type != "message" || !strings.Contains(last.Text, "your binnacle is S12X") {
		t.Errorf("turn 62 = %+v", last)
	}
	// Turn 9 reads FIRMWARE_INVENTORY.md with offset 45, limit 8; turn 10 is what came back, without the gutter.
	t9 := tr.Turns[8]
	if t9.Role != "assistant" || t9.Type != "tool_call" || len(t9.Tools) != 1 {
		t.Fatalf("turn 9 = %+v", t9)
	}
	if c := t9.Tools[0]; c.Name != "Read" || c.Path != "/work/telltale/reports/FIRMWARE_INVENTORY.md" || c.LineStart != 45 || c.LineEnd != 52 {
		t.Errorf("turn 9 call = %+v, want Read FIRMWARE_INVENTORY.md 45-52", c)
	}
	t10 := tr.Turns[9]
	if t10.Role != "tool" || t10.Type != "tool_result" || t10.ToolUseID != t9.Tools[0].ID ||
		!strings.HasPrefix(t10.Text, "## Which image is nearest to our binnacle\n") ||
		!strings.Contains(t10.Text, "\n[INFERRED] The uxdbwabr image is the nearest relative of our binnacle.") {
		t.Errorf("turn 10 = %+v", t10)
	}
	reads := tr.Reads()
	if len(reads) != 19 {
		t.Fatalf("reads = %d, want 19", len(reads))
	}
	// A Read without offset or limit takes its range from what came back (7 lines).
	if r := reads[0]; r.Turn != 3 || r.Path != "/work/telltale/reports/ENGINE_IDENTITY.md" || r.LineStart != 1 || r.LineEnd != 7 || r.TokensEst == 0 {
		t.Errorf("read 1 = %+v", r)
	}
	if r := reads[2]; r.Turn != 9 || r.LineStart != 45 || r.LineEnd != 52 || !r.At.Equal(time.Date(2026, 10, 19, 10, 55, 4, 0, time.UTC)) {
		t.Errorf("read 3 = %+v", r)
	}
}

const tolerantSession = `{"type":"file-history-snapshot","messageId":"x"}
{"type":"user","sessionId":"s1","cwd":"/r","gitBranch":"dev","version":"2.1.0","timestamp":"2026-11-01T09:00:00.000Z","message":{"role":"user","content":"Fix the parser"}}
{"type":"user","sessionId":"s1","isMeta":true,"timestamp":"2026-11-01T09:00:00.500Z","message":{"role":"user","content":"<local-command-caveat>"}}
{"type":"assistant","sessionId":"s1","timestamp":"2026-11-01T09:00:01Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"private"}]}}
this line is not json
{"type":"assistant","sessionId":"s1","timestamp":"2026-11-01T09:00:02Z","message":{"role":"assistant","content":[{"type":"text","text":"Reading it."},{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/r/src/parse.go","offset":10,"limit":5}}]}}
{"type":"assistant","sessionId":"s1","isSidechain":true,"timestamp":"2026-11-01T09:00:03Z","message":{"role":"assistant","content":[{"type":"text","text":"sub-agent"}]}}
{"type":"system","subtype":"compact_boundary","sessionId":"s1","timestamp":"2026-11-01T09:00:04Z","content":"Conversation compacted"}
{"type":"brand-new-kind","sessionId":"s1","timestamp":"2026-11-01T09:00:05Z"}
{"type":"assistant","sessionId":"s1","timestamp":"2026-11-01T09:00:06Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"go test ./..."}},{"type":"tool_use","id":"t3","name":"Grep","input":{"pattern":"TODO","path":"/r/src"}}]}}
{"type":"user","sessionId":"s1","timestamp":"2026-11-01T09:00:07Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":[{"type":"text","text":"ok"}]}]}}
`

func TestTranscriptParseTolerant(t *testing.T) {
	t.Parallel()
	tr, err := transcripts.Parse(strings.NewReader(tolerantSession))
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ role, typ string }
	want := []row{{"user", "message"}, {"assistant", "tool_call"}, {"system", "compaction"}, {"system", "opaque"},
		{"assistant", "tool_call"}, {"tool", "tool_result"}}
	if len(tr.Turns) != len(want) {
		t.Fatalf("turns = %+v", tr.Turns)
	}
	for i, w := range want {
		if tr.Turns[i].Role != w.role || tr.Turns[i].Type != w.typ || tr.Turns[i].N != i+1 {
			t.Errorf("turn %d = %s/%s n%d, want %s/%s", i+1, tr.Turns[i].Role, tr.Turns[i].Type, tr.Turns[i].N, w.role, w.typ)
		}
	}
	// snapshot, meta, thinking-only, the bad line and the side chain are skipped.
	if tr.Skipped != 5 {
		t.Errorf("skipped = %d, want 5", tr.Skipped)
	}
	if tr.Turns[1].Line != 6 || tr.Turns[3].Text != "brand-new-kind" || tr.Branch != "dev" || tr.AgentVersion != "2.1.0" {
		t.Errorf("turn 2 line %d, opaque %q, branch %q", tr.Turns[1].Line, tr.Turns[3].Text, tr.Branch)
	}
	// A read with offset and limit and no result in the file keeps offset..offset+limit-1.
	reads := tr.Reads()
	if len(reads) != 1 || reads[0].Path != "/r/src/parse.go" || reads[0].LineStart != 10 || reads[0].LineEnd != 14 || reads[0].TokensEst != 0 {
		t.Errorf("reads = %+v", reads)
	}
	t5 := tr.Turns[4]
	if len(t5.Tools) != 2 || t5.Tools[1].Path != "/r/src" || t5.Text != "$ go test ./...\n\nGrep TODO" {
		t.Errorf("turn 5 = %+v", t5)
	}
}

func TestTranscriptParseUnknownFormat(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]string{
		"text":        "Just some notes\n{\"type\":\"user\"}\n",
		"no messages": `{"type":"file-history-snapshot"}` + "\n" + `{"type":"summary","summary":"x"}` + "\n",
		"empty":       "",
		"json array":  "[1,2,3]\n",
	} {
		if _, err := transcripts.Parse(strings.NewReader(in)); !errors.Is(err, transcripts.ErrUnknownFormat) {
			t.Errorf("%s: err = %v, want ErrUnknownFormat", name, err)
		}
	}
}
