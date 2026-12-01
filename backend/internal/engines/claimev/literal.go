package claimev

import (
	"bytes"
	"strings"
)

// literalKinds are the token kinds searched as literals in dependency files. Identifiers and paths resolve
// against the symbol index and the file set instead; versions and commands against the facts first.
var literalKinds = map[string]bool{
	"number_unit": true, "hex": true, "endpoint": true, "config_key": true, "flag": true, "version": true,
}

// IsLiteralKind reports whether tokens of this kind are searched in dependency files.
func IsLiteralKind(kind string) bool { return literalKinds[kind] }

// LiteralTokens returns the distinct literal values of the claims' tokens, in first-seen order.
func LiteralTokens(tokens []Token) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range tokens {
		if IsLiteralKind(t.Kind) && t.Value != "" && !seen[t.Value] {
			seen[t.Value] = true
			out = append(out, t.Value)
		}
	}
	return out
}

// FindLiteral looks for lit in body (at most MaxLiteralFileBytes of it) and returns the 1-based line of the first
// hit and the trimmed line as an excerpt. It is a plain byte search: a hex literal also matches in lower case.
func FindLiteral(body []byte, lit string) (line int, excerpt string, ok bool) {
	if lit == "" {
		return 0, "", false
	}
	if len(body) > MaxLiteralFileBytes {
		body = body[:MaxLiteralFileBytes]
	}
	i := bytes.Index(body, []byte(lit))
	if i < 0 {
		if lower := strings.ToLower(lit); lower != lit {
			i = bytes.Index(body, []byte(lower))
		}
	}
	if i < 0 {
		return 0, "", false
	}
	line = 1 + bytes.Count(body[:i], []byte{'\n'})
	start := bytes.LastIndexByte(body[:i], '\n') + 1
	end := bytes.IndexByte(body[i:], '\n')
	if end < 0 {
		end = len(body)
	} else {
		end += i
	}
	ex := strings.TrimSpace(string(body[start:end]))
	if r := []rune(ex); len(r) > 200 {
		ex = string(r[:200])
	}
	return line, ex, true
}
