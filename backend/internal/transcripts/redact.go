package transcripts

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The secret scanner of APP_DESIGN 13.4, applied to imported transcripts before anything is stored. It lives here
// until a second user (doc findings, excerpts, agent_events.detail) needs it; then it moves to a shared package
// unchanged.

type secretRule struct {
	name  string
	re    *regexp.Regexp
	group int               // the submatch that is the secret (0: the whole match)
	check func(string) bool // optional: the candidate must pass (entropy)
}

// Rule order matters: the specific provider keys run before the OpenAI-style "sk-" and the generic assignment, so a
// key gets its provider's name. A placeholder (⟦...⟧) never matches a later rule.
var secretRules = []secretRule{
	{name: "private_key", re: regexp.MustCompile(`(?s)-----BEGIN (?:RSA |EC |OPENSSH |PGP |DSA |ENCRYPTED )?PRIVATE KEY(?: BLOCK)?-----(?:.*?-----END [A-Z ]*PRIVATE KEY(?: BLOCK)?-----|[A-Za-z0-9+/=\s\\]*)`)},
	{name: "aws", re: regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{name: "github", re: regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`)},
	{name: "anthropic", re: regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`)},
	{name: "stripe", re: regexp.MustCompile(`\b(?:sk|rk)_live_[0-9A-Za-z]{16,}`)},
	{name: "openai", re: regexp.MustCompile(`\bsk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{20,}`)},
	{name: "slack", re: regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}`)},
	{name: "google", re: regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{name: "jwt", re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
	{name: "bearer", re: regexp.MustCompile(`(?i)\bbearer\s+([A-Za-z0-9._~+/=-]{16,})`), group: 1},
	{name: "url_password", re: regexp.MustCompile(`\b[a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@⟦]+:([^/\s@⟦]+)@`), group: 1},
	{name: "assignment", re: regexp.MustCompile(`(?i)(?:secret|token|password|passwd|api[_-]?key)[A-Za-z0-9_-]*\\?["']?\s*[:=]\s*\\?["']?([^\s"'\\,;⟦⟧]{16,})`),
		group: 1, check: func(s string) bool { return entropy(s) > 3.5 }},
}

// Redactor replaces secrets with ⟦REDACTED:<rule>#n⟧. The same secret gets the same n everywhere in one transcript,
// so a reader can still see that two turns used the same key; Count is the number of different secrets found.
type Redactor struct {
	seen map[string]int
}

// NewRedactor returns a redactor for one transcript.
func NewRedactor() *Redactor { return &Redactor{seen: map[string]int{}} }

// Count is the number of different secrets replaced so far.
func (r *Redactor) Count() int { return len(r.seen) }

// Text returns s with every secret replaced.
func (r *Redactor) Text(s string) string {
	if s == "" {
		return s
	}
	for i := range secretRules {
		rule := &secretRules[i]
		locs := rule.re.FindAllStringSubmatchIndex(s, -1)
		if len(locs) == 0 {
			continue
		}
		var b strings.Builder
		last := 0
		for _, loc := range locs {
			start, end := loc[2*rule.group], loc[2*rule.group+1]
			if start < 0 || start < last {
				continue
			}
			secret := s[start:end]
			if rule.check != nil && !rule.check(secret) {
				continue
			}
			n, ok := r.seen[secret]
			if !ok {
				n = len(r.seen) + 1
				r.seen[secret] = n
			}
			b.WriteString(s[last:start])
			b.WriteString("⟦REDACTED:" + rule.name + "#" + strconv.Itoa(n) + "⟧")
			last = end
		}
		if last > 0 {
			b.WriteString(s[last:])
			s = b.String()
		}
	}
	return s
}

// Transcript replaces the secrets in every turn's text and tool paths and returns the number of different secrets
// found in the transcript.
func (r *Redactor) Transcript(t *Transcript) int {
	for i := range t.Turns {
		tu := &t.Turns[i]
		tu.Text = r.Text(tu.Text)
		for j := range tu.Tools {
			tu.Tools[j].Path = r.Text(tu.Tools[j].Path)
		}
	}
	t.CWD = r.Text(t.CWD)
	return r.Count()
}

// entropy is the Shannon entropy of s in bits per character.
func entropy(s string) float64 {
	counts := map[rune]int{}
	n := 0
	for _, c := range s {
		counts[c]++
		n++
	}
	var h float64
	for _, k := range counts {
		p := float64(k) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}
