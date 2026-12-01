package agentkind

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want Kind
		ok   bool
	}{
		{"claude-code", ClaudeCode, true},
		{"claude", ClaudeCode, true},
		{"claude_code", ClaudeCode, true},
		{"codex", Codex, true},
		{"cursor", Cursor, true},
		{"copilot", Copilot, true},
		{"gemini", Gemini, true},
		{"unknown", Unknown, true},
		{"", "", false},
		{"Claude", "", false},
		{"CLAUDE-CODE", "", false},
		{"claude code", "", false},
		{"human", "", false},
		{" codex", "", false},
	}
	for _, c := range cases {
		got, ok := Parse(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("Parse(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestValidAndAll(t *testing.T) {
	want := []string{"claude-code", "codex", "cursor", "copilot", "gemini", "unknown"} // ledger.sql agent_sessions.agent
	all := All()
	if len(all) != len(want) {
		t.Fatalf("All has %d kinds, want %d", len(all), len(want))
	}
	for i, k := range all {
		if string(k) != want[i] || !k.Valid() {
			t.Errorf("All[%d] = %q (valid %v), want %q valid", i, k, k.Valid(), want[i])
		}
		if got, ok := Parse(k.String()); !ok || got != k {
			t.Errorf("Parse(%q) = (%q, %v), want round trip", k, got, ok)
		}
	}
	for _, k := range []Kind{"", "claude", "claude_code", "human"} {
		if k.Valid() {
			t.Errorf("Kind(%q).Valid() = true, want false", k)
		}
	}
}
