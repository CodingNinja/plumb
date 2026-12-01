package knowledge

import (
	"regexp"
	"strings"
)

// BytesPerToken is the one estimate of text size in tokens: a token is about four bytes (APP_DESIGN §12.1 budgets).
const BytesPerToken = 4

// EstimateTokens returns the estimated token count of n bytes of text: ceil(n / BytesPerToken).
func EstimateTokens(n int) int {
	if n <= 0 {
		return 0
	}
	return (n + BytesPerToken - 1) / BytesPerToken
}

// Clean drops from s the characters an injected instruction hides behind: C0 and C1 controls except newline and
// tab, bidirectional controls U+202A-202E and U+2066-2069, invisibles U+200B-200F, U+2060-2064 and U+FEFF, and
// the tag characters U+E0000-E007F (§15.3 #16). It is the minimal sanitiser; engines/sanitize (m5-26) replaces it
// (decisions/m8a-03-trust.md).
func Clean(s string) string {
	if !strings.ContainsFunc(s, hidden) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if hidden(r) {
			return -1
		}
		return r
	}, s)
}

func hidden(r rune) bool {
	switch {
	case r == '\n' || r == '\t':
		return false
	case r < 0x20, r >= 0x7f && r <= 0x9f:
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	case r >= 0x200b && r <= 0x200f, r >= 0x2060 && r <= 0x2064, r == 0xfeff:
		return true
	case r >= 0xe0000 && r <= 0xe007f:
		return true
	}
	return false
}

var safePath = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,120}$`)

// SafePath reports whether p may appear in an agent-facing template unquoted: 1 to 120 characters of
// [A-Za-z0-9._/-] (§15.3 #16).
func SafePath(p string) bool { return safePath.MatchString(p) }

const (
	wrapTag     = "untrusted-repo-content"
	wrapClose   = "</" + wrapTag
	wrapEscaped = "&lt;/" + wrapTag
)

// Wrap puts repository text in the untrusted-content wrapper, <untrusted-repo-content id="path#anchor">...
// </untrusted-repo-content> (§11.13). A closing tag inside text is escaped so the text cannot end the wrapper
// early; a path or anchor that is not SafePath is left out of the id (it would be repository-controlled text
// outside the wrapper's data part).
func Wrap(path, anchor, text string) string {
	id := ""
	if SafePath(path) {
		id = path
		if anchor != "" && SafePath(anchor) {
			id += "#" + anchor
		}
	}
	text = escapeClose(text)
	var b strings.Builder
	b.WriteString("<" + wrapTag)
	if id != "" {
		b.WriteString(` id="` + id + `"`)
	}
	b.WriteString(">\n")
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString("</" + wrapTag + ">")
	return b.String()
}

var closeTag = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(wrapClose))

// escapeClose rewrites every closing tag of the wrapper (any letter case) in text.
func escapeClose(text string) string { return closeTag.ReplaceAllLiteralString(text, wrapEscaped) }
