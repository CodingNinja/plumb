package toml

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// number classifies tok as an integer or float and returns its text with the
// digit-group underscores removed.
func number(tok string) (Kind, string, bool) {
	s := tok
	sign := ""
	if s != "" && (s[0] == '+' || s[0] == '-') {
		sign, s = s[:1], s[1:]
	}
	switch s {
	case "inf", "nan":
		return Float, tok, true
	}
	if len(s) > 2 && s[0] == '0' && sign == "" {
		base := map[byte]int{'x': 16, 'o': 8, 'b': 2}[s[1]]
		if base != 0 {
			digits, ok := stripUnderscores(s[2:], func(c byte) bool { return digitIn(c, base) })
			if !ok {
				return "", "", false
			}
			return Integer, s[:2] + digits, true
		}
	}
	clean, ok := stripUnderscores(s, func(c byte) bool { return isDigit(c) || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-' })
	if !ok || clean == "" {
		return "", "", false
	}
	if strings.ContainsAny(clean, ".eE") {
		if !validFloat(clean) {
			return "", "", false
		}
		return Float, sign + clean, true
	}
	if !allDigits(clean) || len(clean) > 1 && clean[0] == '0' {
		return "", "", false
	}
	return Integer, sign + clean, true
}

func allDigits(s string) bool {
	for i := range len(s) {
		if !isDigit(s[i]) {
			return false
		}
	}
	return s != ""
}

func digitIn(c byte, base int) bool {
	switch base {
	case 2:
		return c == '0' || c == '1'
	case 8:
		return c >= '0' && c <= '7'
	}
	return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// stripUnderscores removes underscores that sit between two allowed bytes.
func stripUnderscores(s string, ok func(byte) bool) (string, bool) {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c == '_' {
			if i == 0 || i == len(s)-1 || !isAlnum(s[i-1]) || !isAlnum(s[i+1]) {
				return "", false
			}
			continue
		}
		if !ok(c) {
			return "", false
		}
		b.WriteByte(c)
	}
	return b.String(), true
}

func isAlnum(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// validFloat checks the TOML float grammar: int [frac] [exp].
func validFloat(s string) bool {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	if i == 0 || (s[0] == '0' && i > 1) {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		j := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		if i == j {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		j := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		if i == j {
			return false
		}
	}
	return i == len(s)
}

// validDateTime checks the shape of an RFC 3339 style date, time or both.
func validDateTime(s string) bool {
	if isDate(s) {
		if !digitsAt(s, 0, 4) || s[4] != '-' || !digitsAt(s, 5, 2) || s[7] != '-' || !digitsAt(s, 8, 2) {
			return false
		}
		mo, _ := strconv.Atoi(s[5:7])
		d, _ := strconv.Atoi(s[8:10])
		if mo < 1 || mo > 12 || d < 1 || d > 31 {
			return false
		}
		if len(s) == 10 {
			return true
		}
		if s[10] != 'T' && s[10] != 't' && s[10] != ' ' {
			return false
		}
		return validTime(s[11:], true)
	}
	return validTime(s, false)
}

func digitsAt(s string, i, n int) bool {
	if i+n > len(s) {
		return false
	}
	return allDigits(s[i : i+n])
}

func validTime(s string, offsetOK bool) bool {
	if len(s) < 8 || !digitsAt(s, 0, 2) || s[2] != ':' || !digitsAt(s, 3, 2) || s[5] != ':' || !digitsAt(s, 6, 2) {
		return false
	}
	h, _ := strconv.Atoi(s[0:2])
	m, _ := strconv.Atoi(s[3:5])
	sec, _ := strconv.Atoi(s[6:8])
	if h > 23 || m > 59 || sec > 60 {
		return false
	}
	rest := s[8:]
	if strings.HasPrefix(rest, ".") {
		i := 1
		for i < len(rest) && isDigit(rest[i]) {
			i++
		}
		if i == 1 {
			return false
		}
		rest = rest[i:]
	}
	switch {
	case rest == "":
		return true
	case !offsetOK:
		return false
	case rest == "Z" || rest == "z":
		return true
	case len(rest) == 6 && (rest[0] == '+' || rest[0] == '-') && digitsAt(rest, 1, 2) && rest[3] == ':' && digitsAt(rest, 4, 2):
		return true
	}
	return false
}

// basicString reads a "..." string with escapes (single line).
func (p *parser) basicString() string {
	p.pos++
	var b strings.Builder
	for {
		if p.eof() || p.src[p.pos] == '\n' || p.src[p.pos] == '\r' {
			p.fail("unterminated string")
		}
		c := p.src[p.pos]
		switch {
		case c == '"':
			p.pos++
			return b.String()
		case c == '\\':
			p.escape(&b)
		case c < 0x20 && c != '\t' || c == 0x7f:
			p.fail("control character in string")
		default:
			p.rune(&b)
		}
	}
}

// rune copies one valid UTF-8 character.
func (p *parser) rune(b *strings.Builder) {
	r, n := utf8.DecodeRune(p.src[p.pos:])
	if r == utf8.RuneError && n <= 1 {
		p.fail("invalid UTF-8")
	}
	b.Write(p.src[p.pos : p.pos+n])
	p.pos += n
}

func (p *parser) escape(b *strings.Builder) {
	p.pos++
	if p.eof() {
		p.fail("unterminated escape")
	}
	c := p.src[p.pos]
	p.pos++
	switch c {
	case 'b':
		b.WriteByte('\b')
	case 't':
		b.WriteByte('\t')
	case 'n':
		b.WriteByte('\n')
	case 'f':
		b.WriteByte('\f')
	case 'r':
		b.WriteByte('\r')
	case 'e':
		b.WriteByte(0x1b)
	case '"', '\\':
		b.WriteByte(c)
	case 'u':
		p.unicode(b, 4)
	case 'U':
		p.unicode(b, 8)
	default:
		p.pos--
		p.fail("invalid escape")
	}
}

func (p *parser) unicode(b *strings.Builder, n int) {
	if p.pos+n > len(p.src) {
		p.fail("short unicode escape")
	}
	v, err := strconv.ParseInt(string(p.src[p.pos:p.pos+n]), 16, 32)
	if err != nil || v < 0 || !utf8.ValidRune(rune(v)) {
		p.fail("invalid unicode escape")
	}
	b.WriteRune(rune(v))
	p.pos += n
}

func (p *parser) literalString() string {
	p.pos++
	start := p.pos
	for {
		if p.eof() || p.src[p.pos] == '\n' || p.src[p.pos] == '\r' {
			p.fail("unterminated string")
		}
		c := p.src[p.pos]
		if c == '\'' {
			s := p.src[start:p.pos]
			p.pos++
			if !utf8.Valid(s) {
				p.fail("invalid UTF-8")
			}
			return string(s)
		}
		if c < 0x20 && c != '\t' || c == 0x7f {
			p.fail("control character in string")
		}
		p.pos++
	}
}

// openMulti consumes the opening delimiter and one immediately following newline.
func (p *parser) openMulti() {
	p.pos += 3
	if p.peek() == '\n' {
		p.pos++
		p.newline()
	} else if p.peek() == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
		p.pos += 2
		p.newline()
	}
}

func (p *parser) multiBasic() string {
	p.openMulti()
	var b strings.Builder
	for {
		if p.eof() {
			p.fail("unterminated multi-line string")
		}
		c := p.src[p.pos]
		switch {
		case c == '"' && p.closesMulti('"'):
			return b.String()
		case c == '\\':
			if p.lineEndingBackslash() {
				continue
			}
			p.escape(&b)
		case c == '\n':
			b.WriteByte('\n')
			p.pos++
			p.newline()
		case c == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n':
			b.WriteByte('\n')
			p.pos += 2
			p.newline()
		case c < 0x20 && c != '\t' || c == 0x7f:
			p.fail("control character in string")
		default:
			p.rune(&b)
		}
	}
}

// lineEndingBackslash handles "\" followed by optional space and a newline,
// which removes the newline and the whitespace that follows.
func (p *parser) lineEndingBackslash() bool {
	i := p.pos + 1
	for i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i++
	}
	if i < len(p.src) && p.src[i] == '\r' && i+1 < len(p.src) && p.src[i+1] == '\n' {
		i++
	}
	if i >= len(p.src) || p.src[i] != '\n' {
		return false
	}
	p.pos = i
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case '\n':
			p.pos++
			p.newline()
		case ' ', '\t', '\r':
			p.pos++
		default:
			return true
		}
	}
	return true
}

// closesMulti reports whether a run of three or more q ends the string; up to
// two extra quotes belong to the content, and the final three close it.
func (p *parser) closesMulti(q byte) bool {
	n := 0
	for p.pos+n < len(p.src) && p.src[p.pos+n] == q {
		n++
	}
	if n < 3 {
		return false
	}
	if n > 5 {
		p.fail("too many quotes in multi-line string")
	}
	// The content keeps n-3 quotes, handled by the caller reading them first.
	if n > 3 {
		return false
	}
	p.pos += 3
	return true
}

func (p *parser) multiLiteral() string {
	p.openMulti()
	var b strings.Builder
	for {
		if p.eof() {
			p.fail("unterminated multi-line string")
		}
		c := p.src[p.pos]
		switch {
		case c == '\'' && p.closesMulti('\''):
			return b.String()
		case c == '\n':
			b.WriteByte('\n')
			p.pos++
			p.newline()
		case c == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n':
			b.WriteByte('\n')
			p.pos += 2
			p.newline()
		case c < 0x20 && c != '\t' || c == 0x7f:
			p.fail("control character in string")
		default:
			p.rune(&b)
		}
	}
}
