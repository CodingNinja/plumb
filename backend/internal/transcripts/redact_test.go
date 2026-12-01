package transcripts_test

import (
	"encoding/json"
	"strings"
	"testing"

	"plumb.app/backend/internal/transcripts"
)

func TestRedactRules(t *testing.T) {
	t.Parallel()
	cases := []struct{ rule, in, secret string }{
		{"aws", "key AKIAIOSFODNN7EXAMPLE here", "AKIAIOSFODNN7EXAMPLE"},
		{"github", "token ghp_abcdefghijklmnopqrstuvwxyz0123456789", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"},
		{"anthropic", "export ANTHROPIC=sk-ant-api03-AbCdEfGhIjKlMnOpQrStUv", "sk-ant-api03-AbCdEfGhIjKlMnOpQrStUv"},
		{"openai", "use sk-proj-AbCdEfGhIjKlMnOpQrStUvWx now", "sk-proj-AbCdEfGhIjKlMnOpQrStUvWx"},
		{"slack", "xoxb-1234567890-abcdefghij", "xoxb-1234567890-abcdefghij"},
		{"google", "AIzaSyA1234567890abcdefghijklmnopqrstuv", "AIzaSyA1234567890abcdefghijklmnopqrstuv"},
		{"stripe", "sk_live_51HabcdefghijklmnopQR", "sk_live_51HabcdefghijklmnopQR"},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U", "eyJhbGciOiJIUzI1NiJ9"},
		{"bearer", "Authorization: Bearer abcdef0123456789ABCDEF", "abcdef0123456789ABCDEF"},
		{"url_password", "git clone https://dev:hunter2secret@example.com/r.git", "hunter2secret"},
		{"assignment", `db_password = "Zx9!qL2#vB7$mN4@"`, "Zx9!qL2#vB7$mN4@"},
		{"private_key", "-----BEGIN RSA PRIVATE KEY-----\nMIIEow\n-----END RSA PRIVATE KEY-----", "MIIEow"},
	}
	for _, c := range cases {
		r := transcripts.NewRedactor()
		out := r.Text(c.in)
		if strings.Contains(out, c.secret) || !strings.Contains(out, "⟦REDACTED:"+c.rule+"#1⟧") || r.Count() != 1 {
			t.Errorf("%s: %q -> %q (count %d)", c.rule, c.in, out, r.Count())
		}
	}
}

func TestRedactKeepsOrdinaryText(t *testing.T) {
	t.Parallel()
	r := transcripts.NewRedactor()
	for _, s := range []string{
		"The engine is ProjectId 41, proven two ways.",
		"password = aaaaaaaaaaaaaaaaaaaa", // low entropy: a placeholder, not a secret
		"see https://example.com/docs and tokenizer settings",
	} {
		if out := r.Text(s); out != s {
			t.Errorf("%q -> %q", s, out)
		}
	}
	if r.Count() != 0 {
		t.Errorf("count = %d", r.Count())
	}
}

// The same secret is one secret with one number, wherever it appears; a placeholder is never redacted again; a
// redacted JSON line stays valid JSON (kept copies are redacted line by line).
func TestRedactSameSecretAndJSON(t *testing.T) {
	t.Parallel()
	r := transcripts.NewRedactor()
	key := "sk-ant-api03-PLANTEDkey0123456789abcdef"
	a := r.Text("first " + key)
	b := r.Text(`api_key: "` + key + `"`)
	if a != "first ⟦REDACTED:anthropic#1⟧" || !strings.Contains(b, "⟦REDACTED:anthropic#1⟧") || strings.Count(b, "REDACTED") != 1 {
		t.Errorf("a = %q, b = %q", a, b)
	}
	line, _ := json.Marshal(map[string]string{"text": "token=\"Qw8!zR3@pL6#tY1$\" and " + key + " and https://u:pa55w0rdXYZ@h/x"})
	out := r.Text(string(line))
	var back map[string]string
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatalf("redacted line is not JSON: %v: %s", err, out)
	}
	if strings.Contains(out, key) || strings.Contains(out, "Qw8!zR3") || strings.Contains(out, "pa55w0rd") {
		t.Errorf("secret left in %s", out)
	}
	if r.Count() != 3 {
		t.Errorf("count = %d, want 3 different secrets", r.Count())
	}
}

func TestRedactTranscript(t *testing.T) {
	t.Parallel()
	tr := &transcripts.Transcript{Turns: []transcripts.Turn{
		{N: 1, Role: "user", Type: "message", Text: "deploy with AKIAIOSFODNN7EXAMPLE"},
		{N: 2, Role: "assistant", Type: "tool_call", Text: "$ curl -H 'Authorization: Bearer abcdef0123456789ABCDEF' x",
			Tools: []transcripts.ToolCall{{Name: "Bash"}}},
	}}
	if n := transcripts.NewRedactor().Transcript(tr); n != 2 {
		t.Errorf("count = %d, want 2", n)
	}
	if strings.Contains(tr.Turns[0].Text, "AKIA") || strings.Contains(tr.Turns[1].Text, "abcdef0123456789") {
		t.Errorf("turns = %+v", tr.Turns)
	}
}
