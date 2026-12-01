package attribution

import (
	"testing"

	"plumb.app/backend/internal/core/agentkind"
)

func co(values ...string) map[string][]string { return map[string][]string{"Co-Authored-By": values} }

func TestAttribute(t *testing.T) {
	tests := []struct {
		name string
		meta Meta
		kind agentkind.Kind
		rule string
	}{
		// Rule 2 parity with the M2 history tests.
		{"claude name", Meta{Trailers: co("Claude Opus <noreply@anthropic.com>")}, agentkind.ClaudeCode, RuleTrailers},
		{"noreply only", Meta{Trailers: co("Bot <noreply@anthropic.com>")}, agentkind.ClaudeCode, RuleTrailers},
		{"marker", Meta{Body: "Made it\n\nGenerated with [Claude Code]"}, agentkind.ClaudeCode, RuleTrailers},
		{"claudette is not claude", Meta{Trailers: co("Claudette <c@example.com>")}, "", ""},
		{"human trailer", Meta{Trailers: co("Jane <jane@example.com>")}, "", ""},
		{"human default", Meta{AuthorName: "Jane", AuthorEmail: "jane@example.com", Body: "fix"}, "", ""},
		{"empty", Meta{}, "", ""},
		// Rule 3, every signature positive.
		{"codex trailer", Meta{Trailers: co("Codex <noreply@openai.com>")}, agentkind.Codex, RuleSignatures},
		{"codex trailer case", Meta{Trailers: co("Codex <NoReply@OpenAI.com>")}, agentkind.Codex, RuleSignatures},
		{"cursor trailer", Meta{Trailers: co("Cursor <cursoragent@cursor.com>")}, agentkind.Cursor, RuleSignatures},
		{"cursor author is not a signature", Meta{AuthorName: "Cursor Agent", AuthorEmail: "cursoragent@cursor.com"}, "", ""},
		{"cursor marker", Meta{Body: "subject\n\nbody\n\nMade-with: Cursor"}, agentkind.Cursor, RuleSignatures},
		{"copilot author name", Meta{AuthorName: "copilot-swe-agent[bot]", AuthorEmail: "x@example.com"}, agentkind.Copilot, RuleSignatures},
		{"copilot author email", Meta{AuthorEmail: "198982749+Copilot@users.noreply.github.com"}, agentkind.Copilot, RuleSignatures},
		{"copilot committer", Meta{CommitterName: "copilot-swe-agent[bot]"}, agentkind.Copilot, RuleSignatures},
		// Rule 3, negatives.
		{"codex lookalike", Meta{Trailers: co("Codex <noreply@openai.org>")}, "", ""},
		{"codex name only", Meta{Trailers: co("Codex <me@example.com>")}, "", ""},
		{"cursor email as other address", Meta{Trailers: co("Cursor <cursor@example.com>")}, "", ""},
		{"cursor marker quoted in prose", Meta{Body: "I saw 'Made-with: Cursor' in a log and wrote Made-with: Cursor here"}, "", ""},
		{"cursor marker crlf", Meta{Body: "subject\r\n\r\nMade-with: Cursor\r\n"}, agentkind.Cursor, RuleSignatures},
		{"cursor marker different", Meta{Body: "Made-with: Vim"}, "", ""},
		{"copilot human github", Meta{AuthorName: "Jane", AuthorEmail: "123+jane@users.noreply.github.com"}, "", ""},
		{"copilot name lookalike", Meta{AuthorName: "copilot-swe-agent", AuthorEmail: "a@b.c"}, "", ""},
		{"vs code copilot is not the coding agent", Meta{Trailers: co("GitHub Copilot <copilot@github.com>")}, "", ""},
		{"trailer without address", Meta{Trailers: co("Codex")}, "", ""},
		// First match wins.
		{"rule 2 beats rule 3", Meta{Trailers: co("Claude <noreply@anthropic.com>", "Codex <noreply@openai.com>")}, agentkind.ClaudeCode, RuleTrailers},
		{"claude marker beats cursor marker", Meta{Body: "x\n\nGenerated with [Claude Code]\nMade-with: Cursor"}, agentkind.ClaudeCode, RuleTrailers},
		{"file order among signatures", Meta{Trailers: co("Codex <noreply@openai.com>"), Body: "Made-with: Cursor"}, agentkind.Codex, RuleSignatures},
	}
	for _, tc := range tests {
		kind, rule := Attribute(&tc.meta)
		if kind != tc.kind || rule != tc.rule {
			t.Errorf("%s: got (%q, %q) want (%q, %q)", tc.name, kind, rule, tc.kind, tc.rule)
		}
	}
}

func TestEmbeddedSignaturesAreValid(t *testing.T) {
	s := Builtin()
	if s.Version < 1 || s.Updated == "" || len(s.Agents) == 0 {
		t.Fatalf("signatures header: %+v", s)
	}
	seen := map[agentkind.Kind]bool{}
	for _, a := range s.Agents {
		if seen[a.Kind] || a.Kind == agentkind.ClaudeCode || a.Kind == agentkind.Unknown {
			t.Errorf("kind %q repeated or not allowed in rule 3", a.Kind)
		}
		seen[a.Kind] = true
	}
	for _, k := range []agentkind.Kind{agentkind.Codex, agentkind.Cursor, agentkind.Copilot, agentkind.Gemini} {
		if !seen[k] {
			t.Errorf("kind %q missing", k)
		}
	}
}

func TestParseSignaturesRejectsBadInput(t *testing.T) {
	if _, err := ParseSignatures([]byte(`{"agents":[{"kind":"gemni"}]}`)); err == nil {
		t.Error("unknown kind accepted")
	}
	if _, err := ParseSignatures([]byte(`{`)); err == nil {
		t.Error("bad json accepted")
	}
}

func TestCustomSignaturesApply(t *testing.T) {
	s, err := ParseSignatures([]byte(`{"version":2,"agents":[{"kind":"gemini","coAuthorEmails":["bot@example.com"],"bodyMarkers":["via Gemini"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if k, r := s.Attribute(&Meta{Trailers: co("G <bot@example.com>")}); k != agentkind.Gemini || r != RuleSignatures {
		t.Errorf("trailer: %q %q", k, r)
	}
	if k, _ := s.Attribute(&Meta{Body: "done\n\nvia Gemini"}); k != agentkind.Gemini {
		t.Errorf("marker: %q", k)
	}
	if k, _ := s.Attribute(&Meta{Trailers: co("Codex <noreply@openai.com>")}); k != "" {
		t.Errorf("builtin leaked: %q", k)
	}
}
