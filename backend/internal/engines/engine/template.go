package engine

import (
	"errors"
	"fmt"
	"strings"
)

// ErrTemplate reports a malformed template or a missing value.
var ErrTemplate = errors.New("engine: template")

// RenderTemplate fills a rule's title or fix-prompt template (§10.12) with values. It is deterministic: the
// output is a function of tpl and values only. The syntax:
//
//   - {name} is replaced by values[name]; name is a lower-case identifier ([a-z][a-z0-9_]*). A name that is not
//     in values is an error (an empty value is fine).
//   - {name? "then" : "else"} renders "then" when values[name] is present and non-empty, else "else". The two
//     branches are double-quoted and may hold {name} placeholders (but not another conditional); inside them \"
//     is a quote and \\ a backslash. Only the branch taken must have its values: §10.12's
//     {renamed_to? "It now lives at `{renamed_to}`." : "Its replacement appears to be `{candidate}`."} needs
//     renamed_to or candidate, not both.
//   - {{ and }} are a literal { and }.
//
// Anything else after a { (or a lone }) is a syntax error; CheckTemplate finds those without values.
func RenderTemplate(tpl string, values map[string]string) (string, error) {
	var b strings.Builder
	if err := render(tpl, values, true, false, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}

// CheckTemplate reports whether tpl is well formed, without values.
func CheckTemplate(tpl string) error {
	var b strings.Builder
	return render(tpl, nil, false, false, &b)
}

// render writes tpl to b. With fill false it checks the syntax of every part and needs no values. nested is true
// inside a conditional branch, where another conditional is refused.
func render(tpl string, values map[string]string, fill, nested bool, b *strings.Builder) error {
	for i := 0; i < len(tpl); {
		c := tpl[i]
		switch {
		case c == '{' && strings.HasPrefix(tpl[i:], "{{"):
			b.WriteByte('{')
			i += 2
		case c == '}' && strings.HasPrefix(tpl[i:], "}}"):
			b.WriteByte('}')
			i += 2
		case c == '}':
			return fmt.Errorf("%w: %q: lone } at byte %d (write }})", ErrTemplate, tpl, i)
		case c == '{':
			n, err := placeholder(tpl, i, values, fill, nested, b)
			if err != nil {
				return err
			}
			i = n
		default:
			b.WriteByte(c)
			i++
		}
	}
	return nil
}

// placeholder renders the placeholder starting at tpl[at] == '{' and returns the index after it.
func placeholder(tpl string, at int, values map[string]string, fill, nested bool, b *strings.Builder) (int, error) {
	i := at + 1
	j := i
	for j < len(tpl) && isIdentByte(tpl[j]) {
		j++
	}
	name := tpl[i:j]
	if !isIdent(name) {
		return 0, fmt.Errorf("%w: %q: byte %d: want {name}, {name? \"…\" : \"…\"} or {{", ErrTemplate, tpl, at)
	}
	if j < len(tpl) && tpl[j] == '}' {
		if fill {
			v, ok := values[name]
			if !ok {
				return 0, fmt.Errorf("%w: %q: no value for {%s}", ErrTemplate, tpl, name)
			}
			b.WriteString(v)
		}
		return j + 1, nil
	}
	if j >= len(tpl) || tpl[j] != '?' {
		return 0, fmt.Errorf("%w: %q: byte %d: {%s is not closed", ErrTemplate, tpl, at, name)
	}
	if nested {
		return 0, fmt.Errorf("%w: %q: {%s? …}: a conditional inside a conditional branch", ErrTemplate, tpl, name)
	}
	j = skipSpaces(tpl, j+1)
	then, j, err := quoted(tpl, j)
	if err != nil {
		return 0, err
	}
	j = skipSpaces(tpl, j)
	if j >= len(tpl) || tpl[j] != ':' {
		return 0, fmt.Errorf("%w: %q: byte %d: {%s? \"…\" needs : \"…\"", ErrTemplate, tpl, j, name)
	}
	els, j, err := quoted(tpl, skipSpaces(tpl, j+1))
	if err != nil {
		return 0, err
	}
	j = skipSpaces(tpl, j)
	if j >= len(tpl) || tpl[j] != '}' {
		return 0, fmt.Errorf("%w: %q: byte %d: {%s? … is not closed", ErrTemplate, tpl, j, name)
	}
	// Both branches must be well formed, whichever is taken.
	var scratch strings.Builder
	for _, branch := range []string{then, els} {
		if err := render(branch, nil, false, true, &scratch); err != nil {
			return 0, err
		}
	}
	if fill {
		taken := els
		if values[name] != "" {
			taken = then
		}
		if err := render(taken, values, true, true, b); err != nil {
			return 0, err
		}
	}
	return j + 1, nil
}

// quoted reads a double-quoted branch starting at tpl[i] and returns its unescaped text and the index after it.
func quoted(tpl string, i int) (string, int, error) {
	if i >= len(tpl) || tpl[i] != '"' {
		return "", 0, fmt.Errorf("%w: %q: byte %d: want a double-quoted branch", ErrTemplate, tpl, i)
	}
	var out strings.Builder
	for j := i + 1; j < len(tpl); j++ {
		switch tpl[j] {
		case '"':
			return out.String(), j + 1, nil
		case '\\':
			if j+1 >= len(tpl) || (tpl[j+1] != '"' && tpl[j+1] != '\\') {
				return "", 0, fmt.Errorf("%w: %q: byte %d: only \\\" and \\\\ are escapes", ErrTemplate, tpl, j)
			}
			j++
			out.WriteByte(tpl[j])
		default:
			out.WriteByte(tpl[j])
		}
	}
	return "", 0, fmt.Errorf("%w: %q: byte %d: unterminated branch", ErrTemplate, tpl, i)
}

func skipSpaces(s string, i int) int {
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}

func isIdentByte(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' }
