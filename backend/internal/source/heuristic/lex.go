package heuristic

import (
	"bytes"
	"regexp"
)

type strMode uint8

const (
	sqNone   strMode = iota // no single-quoted strings
	sqString                // 'text', ends on the same line (or any line when sqMulti)
	sqChar                  // 'x' and '\n' only: other quotes are apostrophes or lifetimes
)

// lexSpec says how one language writes comments and strings. The lexer only
// has to know enough to keep braces, quotes and comment markers inside
// strings and comments from fooling the line rules.
type lexSpec struct {
	lineComments  []string
	blockComments [][2]string
	nest          bool // block comments nest (Swift, Rust, Kotlin, Scala, Dart)
	hashAtWord    bool // '#' starts a comment only at a word start (Bash)
	hashNotAttr   bool // '#[' is an attribute, not a comment (PHP)
	rubyBegin     bool // =begin ... =end
	luaLong       bool // --[[ ]] comments and [[ ]] strings
	dq            bool
	dqMulti       bool // double-quoted strings may span lines
	sq            strMode
	sqMulti       bool
	tripleDq      bool
	tripleSq      bool
	backtick      byte // 0, 't' template literal (escapes), 'r' raw string
	regex         bool // JavaScript regular expression literals
	heredoc       byte // 0, 'b' Bash, 'r' Ruby, 'p' PHP
	rustRaw       bool
	cppRaw        bool
	csVerbatim    bool
	interp        bool // Ruby #{...} inside double quotes
	escapeOutside bool // Bash: a backslash escapes the next character outside quotes
}

// rawComment is one comment as written: a line comment, or a whole block.
type rawComment struct {
	start, end int
	style      string
}

// span is a string literal's bytes, quotes included.
type span struct{ start, end int }

// lexed is the lexer's output: code has comments blanked; skel also has string
// interiors blanked. Both keep line terminators and offsets.
type lexed struct {
	code, skel []byte
	comments   []rawComment
	strs       []span
}

type heredoc struct {
	word   string
	indent bool // the closing word may be indented
}

type lexer struct {
	sp   *lexSpec
	src  []byte
	out  lexed
	docs []heredoc
}

func lex(sp *lexSpec, src []byte) lexed {
	x := &lexer{sp: sp, src: src, out: lexed{code: bytes.Clone(src), skel: bytes.Clone(src)}}
	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		switch c {
		case '\n':
			i++
			if len(x.docs) > 0 {
				i = x.consumeHeredocs(i)
			}
		case ' ', '\t', '\r':
			i++
		default:
			if j, ok := x.comment(i); ok {
				i = j
			} else if j, ok := x.str(i); ok {
				i = j
			} else if j, ok := x.heredocStart(i); ok {
				i = j
			} else if sp.escapeOutside && c == '\\' {
				i += 2
			} else {
				i++
			}
		}
	}
	return x.out
}

func isIdent(b byte) bool {
	return b == '_' || b == '$' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
}

// blank replaces [a, b) with spaces, keeping line terminators. Comments are
// blanked in code too; string interiors only in skel.
func (x *lexer) blank(a, b int, code bool) {
	b = min(b, len(x.src))
	for k := a; k < b; k++ {
		if c := x.src[k]; c != '\n' && c != '\r' {
			x.out.skel[k] = ' '
			if code {
				x.out.code[k] = ' '
			}
		}
	}
}

func (x *lexer) comment(i int) (int, bool) {
	sp, src := x.sp, x.src
	rest := src[i:]
	if sp.rubyBegin && src[i] == '=' && (i == 0 || src[i-1] == '\n') && bytes.HasPrefix(rest, []byte("=begin")) {
		end := len(src)
		if k := bytes.Index(rest, []byte("\n=end")); k >= 0 {
			end = i + k + len("\n=end")
			for end < len(src) && src[end] != '\n' && src[end] != '\r' {
				end++
			}
		}
		return x.record(i, end, "=begin"), true
	}
	if sp.luaLong && bytes.HasPrefix(rest, []byte("--[")) {
		if lvl, ok := longBracket(src, i+2); ok {
			end := longBracketEnd(src, i+2, lvl)
			return x.record(i, end, "--[["), true
		}
	}
	for _, b := range sp.blockComments {
		if !bytes.HasPrefix(rest, []byte(b[0])) {
			continue
		}
		return x.record(i, x.blockEnd(i, b), ""), true
	}
	for _, lc := range sp.lineComments {
		if !bytes.HasPrefix(rest, []byte(lc)) {
			continue
		}
		if lc == "#" && !x.hashStartsComment(i) {
			continue
		}
		end := i
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		if lc == "#" && i == 0 && bytes.HasPrefix(rest, []byte("#!")) {
			x.blank(i, end, true) // a shebang line is neither code nor a comment
			return end, true
		}
		return x.record(i, end, ""), true
	}
	return 0, false
}

func (x *lexer) hashStartsComment(i int) bool {
	if x.sp.hashNotAttr && i+1 < len(x.src) && x.src[i+1] == '[' {
		return false
	}
	if !x.sp.hashAtWord || i == 0 {
		return true
	}
	switch x.src[i-1] {
	case ' ', '\t', '\n', '\r', ';', '&', '|', '(', ')':
		return true
	}
	return false
}

// blockEnd returns the end of the block comment opening at i, nesting if the language does.
func (x *lexer) blockEnd(i int, b [2]string) int {
	depth := 1
	j := i + len(b[0])
	for j < len(x.src) {
		switch {
		case bytes.HasPrefix(x.src[j:], []byte(b[1])):
			depth--
			j += len(b[1])
			if depth == 0 {
				return j
			}
		case x.sp.nest && bytes.HasPrefix(x.src[j:], []byte(b[0])):
			depth++
			j += len(b[0])
		default:
			j++
		}
	}
	return len(x.src)
}

func (x *lexer) record(start, end int, style string) int {
	if style == "" {
		style = commentStyle(x.src[start:end])
	}
	x.out.comments = append(x.out.comments, rawComment{start: start, end: end, style: style})
	x.blank(start, end, true)
	return end
}

// longBracket reports the level of a Lua long bracket "[==[" starting at i.
func longBracket(src []byte, i int) (int, bool) {
	if i >= len(src) || src[i] != '[' {
		return 0, false
	}
	lvl := 0
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '=':
			lvl++
		case '[':
			return lvl, true
		default:
			return 0, false
		}
	}
	return 0, false
}

// longBracketEnd returns the offset after the "]==]" that closes the bracket opened at i.
func longBracketEnd(src []byte, i, lvl int) int {
	closer := append(append([]byte{']'}, bytes.Repeat([]byte{'='}, lvl)...), ']')
	if k := bytes.Index(src[i+lvl+2:], closer); k >= 0 {
		return i + lvl + 2 + k + len(closer)
	}
	return len(src)
}

// str lexes a string literal starting at i and blanks its interior in skel.
func (x *lexer) str(i int) (int, bool) {
	sp, src := x.sp, x.src
	c := src[i]
	prevIdent := i > 0 && isIdent(src[i-1])
	switch {
	case sp.rustRaw && c == 'r' && !prevIdent:
		return x.rustRawString(i)
	case sp.cppRaw && c == 'R' && i+1 < len(src) && src[i+1] == '"' && (!prevIdent || i >= 1 && (src[i-1] == '8' || src[i-1] == 'u' || src[i-1] == 'U' || src[i-1] == 'L')):
		return x.cppRawString(i)
	case sp.luaLong && c == '[':
		if lvl, ok := longBracket(src, i); ok {
			end := longBracketEnd(src, i, lvl)
			return x.literal(i, end, i+lvl+2, max(i+lvl+2, end-lvl-2)), true
		}
		return 0, false
	case c == '"':
		if sp.tripleDq && bytes.HasPrefix(src[i:], []byte(`"""`)) {
			return x.triple(i, `"""`), true
		}
		if sp.csVerbatim && i > 0 && (src[i-1] == '@' || i > 1 && src[i-2] == '@' && src[i-1] == '$') {
			return x.verbatim(i), true
		}
		if sp.dq {
			return x.dqString(i), true
		}
	case c == '\'':
		if sp.tripleSq && bytes.HasPrefix(src[i:], []byte("'''")) {
			return x.triple(i, "'''"), true
		}
		switch sp.sq {
		case sqString:
			return x.sqString(i)
		case sqChar:
			return x.charLiteral(i)
		case sqNone:
		}
	case c == '`' && sp.backtick != 0:
		return x.backtickString(i), true
	case c == '/' && sp.regex:
		return x.regexLiteral(i)
	}
	return 0, false
}

// literal records the string [start, end) and blanks [in, out).
func (x *lexer) literal(start, end, in, out int) int {
	x.out.strs = append(x.out.strs, span{start, end})
	if out > in {
		x.blank(in, out, false)
	}
	return end
}

func (x *lexer) triple(i int, q string) int {
	src := x.src
	j := i + 3
	for j < len(src) {
		if src[j] == '\\' {
			j += 2
			continue
		}
		if bytes.HasPrefix(src[j:], []byte(q)) {
			return x.literal(i, j+3, i+3, j)
		}
		j++
	}
	return x.literal(i, len(src), i+3, len(src))
}

func (x *lexer) verbatim(i int) int {
	src := x.src
	for j := i + 1; j < len(src); j++ {
		if src[j] != '"' {
			continue
		}
		if j+1 < len(src) && src[j+1] == '"' {
			j++
			continue
		}
		return x.literal(i, j+1, i+1, j)
	}
	return x.literal(i, len(src), i+1, len(src))
}

func (x *lexer) dqString(i int) int {
	src := x.src
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			if j+1 < len(src) && src[j+1] != '\n' && src[j+1] != '\r' {
				j++
			}
		case '"':
			return x.literal(i, j+1, i+1, j)
		case '\n', '\r':
			if !x.sp.dqMulti {
				return x.literal(i, j, i+1, j)
			}
		case '#':
			if x.sp.interp && j+1 < len(src) && src[j+1] == '{' {
				j = skipBraces(src, j+1) - 1
			}
		}
	}
	return x.literal(i, len(src), i+1, len(src))
}

// skipBraces returns the offset after the brace group opening at i.
func skipBraces(src []byte, i int) int {
	depth := 0
	for j := i; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return len(src)
}

func (x *lexer) sqString(i int) (int, bool) {
	src := x.src
	bash := x.sp.hashAtWord
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			if !bash {
				j++
			}
		case '\'':
			return x.literal(i, j+1, i+1, j), true
		case '\n', '\r':
			if !x.sp.sqMulti {
				return 0, false
			}
		}
	}
	return 0, false
}

// charLiteral accepts only a real character literal ('x', '\n', '\u{1F600}'),
// so apostrophes, Rust lifetimes and C++ digit separators stay code.
func (x *lexer) charLiteral(i int) (int, bool) {
	src := x.src
	if i+2 >= len(src) {
		return 0, false
	}
	if src[i+1] == '\\' {
		for j := i + 2; j < len(src) && j < i+14; j++ {
			if src[j] == '\'' {
				return x.literal(i, j+1, i+1, j), true
			}
			if src[j] == '\n' {
				break
			}
		}
		return 0, false
	}
	if src[i+1] == '\'' || src[i+1] == '\n' || src[i+1] == '\r' {
		return 0, false
	}
	size := 1
	for b := src[i+1]; b >= 0xC0 && size < 4; b <<= 1 { // UTF-8 lead byte: count its continuation bytes
		size++
	}
	if end := i + 1 + size; end < len(src) && src[end] == '\'' {
		return x.literal(i, end+1, i+1, end), true
	}
	return 0, false
}

func (x *lexer) backtickString(i int) int {
	src := x.src
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			if x.sp.backtick == 't' {
				j++
			}
		case '`':
			return x.literal(i, j+1, i+1, j)
		}
	}
	return x.literal(i, len(src), i+1, len(src))
}

// regexLiteral lexes /.../flags when the previous token cannot end an operand.
func (x *lexer) regexLiteral(i int) (int, bool) {
	src := x.src
	if i+1 >= len(src) || src[i+1] == '/' || src[i+1] == '*' || !x.regexAllowed(i) {
		return 0, false
	}
	inClass := false
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '\n', '\r':
			return 0, false
		case '/':
			if !inClass {
				end := j + 1
				for end < len(src) && isIdent(src[end]) {
					end++
				}
				return x.literal(i, end, i+1, j), true
			}
		}
	}
	return 0, false
}

var regexKeywords = map[string]bool{
	"return": true, "typeof": true, "case": true, "in": true, "of": true, "yield": true,
	"await": true, "delete": true, "void": true, "throw": true, "else": true, "do": true,
}

func (x *lexer) regexAllowed(i int) bool {
	j := i - 1
	for j >= 0 && (x.out.skel[j] == ' ' || x.out.skel[j] == '\t' || x.out.skel[j] == '\n' || x.out.skel[j] == '\r') {
		j--
	}
	if j < 0 {
		return true
	}
	p := x.out.skel[j]
	if isIdent(p) {
		k := j
		for k >= 0 && isIdent(x.out.skel[k]) {
			k--
		}
		return regexKeywords[string(x.out.skel[k+1:j+1])]
	}
	switch p {
	case '(', ',', '=', ':', '[', '!', '&', '|', '?', '{', ';', '+', '-', '*', '%', '<', '>', '~', '^':
		return true
	}
	return false
}

func (x *lexer) rustRawString(i int) (int, bool) {
	src := x.src
	j := i + 1
	hashes := 0
	for j < len(src) && src[j] == '#' {
		hashes++
		j++
	}
	if j >= len(src) || src[j] != '"' {
		return 0, false
	}
	closer := append([]byte{'"'}, bytes.Repeat([]byte{'#'}, hashes)...)
	if k := bytes.Index(src[j+1:], closer); k >= 0 {
		end := j + 1 + k + len(closer)
		return x.literal(i, end, j+1, j+1+k), true
	}
	return x.literal(i, len(src), j+1, len(src)), true
}

func (x *lexer) cppRawString(i int) (int, bool) {
	src := x.src
	j := i + 2
	for j < len(src) && j < i+20 && src[j] != '(' && src[j] != '"' && src[j] != '\n' {
		j++
	}
	if j >= len(src) || src[j] != '(' {
		return 0, false
	}
	closer := append(append([]byte{')'}, src[i+2:j]...), '"')
	if k := bytes.Index(src[j+1:], closer); k >= 0 {
		end := j + 1 + k + len(closer)
		return x.literal(i, end, j+1, j+1+k), true
	}
	return x.literal(i, len(src), j+1, len(src)), true
}

var (
	bashHeredoc = regexp.MustCompile(`^<<(-?)[ \t]*(?:'([^'\n]+)'|"([^"\n]+)"|([A-Z_][A-Z0-9_]*))`)
	rubyHeredoc = regexp.MustCompile(`^<<([-~]?)(?:'([^'\n]+)'|"([^"\n]+)"|([A-Z_][A-Z0-9_]*))`)
	phpHeredoc  = regexp.MustCompile(`^<<<[ \t]*(?:'([^'\n]+)'|"([^"\n]+)"|([A-Za-z_][A-Za-z0-9_]*))`)
)

// heredocStart notes a here-document whose body begins on the next line.
func (x *lexer) heredocStart(i int) (int, bool) {
	if x.sp.heredoc == 0 || x.src[i] != '<' || i+2 >= len(x.src) || x.src[i+1] != '<' {
		return 0, false
	}
	window := x.src[i:min(len(x.src), i+80)]
	var m [][]byte
	var h heredoc
	switch x.sp.heredoc {
	case 'b':
		if m = bashHeredoc.FindSubmatch(window); m == nil {
			return 0, false
		}
		h = heredoc{word: firstNonEmpty(m[2], m[3], m[4]), indent: len(m[1]) > 0}
	case 'r':
		if m = rubyHeredoc.FindSubmatch(window); m == nil {
			return 0, false
		}
		if len(m[1]) == 0 && !x.prevAllowsBareHeredoc(i) {
			return 0, false
		}
		h = heredoc{word: firstNonEmpty(m[2], m[3], m[4]), indent: len(m[1]) > 0}
	default:
		if m = phpHeredoc.FindSubmatch(window); m == nil {
			return 0, false
		}
		h = heredoc{word: firstNonEmpty(m[1], m[2], m[3]), indent: true}
	}
	x.docs = append(x.docs, h)
	return i + len(m[0]), true
}

func (x *lexer) prevAllowsBareHeredoc(i int) bool {
	for j := i - 1; j >= 0; j-- {
		switch x.out.skel[j] {
		case ' ', '\t':
		case '=', '(', ',':
			return true
		default:
			return false
		}
	}
	return false
}

func firstNonEmpty(parts ...[]byte) string {
	for _, p := range parts {
		if len(p) > 0 {
			return string(p)
		}
	}
	return ""
}

// consumeHeredocs blanks the bodies of the pending here-documents, which
// start at i, and returns the offset after the last closing line.
func (x *lexer) consumeHeredocs(i int) int {
	src := x.src
	for _, h := range x.docs {
		for i < len(src) {
			end := i
			for end < len(src) && src[end] != '\n' {
				end++
			}
			line := bytes.TrimRight(src[i:end], "\r")
			if h.indent {
				line = bytes.TrimLeft(line, " \t")
			}
			x.blank(i, end, false)
			i = min(end+1, len(src))
			if string(line) == h.word || (x.sp.heredoc == 'p' && bytes.HasPrefix(line, []byte(h.word)) && (len(line) == len(h.word) || !isIdent(line[len(h.word)]))) {
				break
			}
		}
	}
	x.docs = nil
	return i
}
