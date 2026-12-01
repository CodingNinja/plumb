// Package toml is a small TOML reader shared by the front matter, config and
// manifest adapters (APP_DESIGN §10.3, §10.4). It reads tables, dotted keys,
// arrays of tables, strings (basic, literal, multi-line), integers, floats,
// booleans, dates (kept as the text written), arrays and inline tables, and
// records the 1-based line of every key and value. Anything else is a
// positioned *Error. It is pure: bytes in, a tree out, no clock, no I/O.
package toml

import (
	"fmt"
)

// Kind is the type of a Value.
type Kind string

// Value kinds. Scalars keep their text in Value.Text: strings decoded, numbers
// as written with the digit-group underscores removed, dates as written.
const (
	String   Kind = "string"
	Integer  Kind = "int"
	Float    Kind = "float"
	Bool     Kind = "bool"
	DateTime Kind = "datetime"
	Array    Kind = "array"
	Table    Kind = "table"
)

// Value is a parsed TOML value.
type Value struct {
	Kind Kind
	// Text is the scalar's text (empty for Array and Table).
	Text string
	// Items holds an array's elements, in order.
	Items []Value
	// Fields holds a table's entries, in document order.
	Fields []Field
	// Line is the 1-based line where the value starts.
	Line int
}

// Field is one key of a table.
type Field struct {
	Key   string
	Value Value
	// Line is the 1-based line of the key.
	Line int
}

// Lookup returns the entry named key of a table value.
func (v *Value) Lookup(key string) (Value, bool) {
	for i := range v.Fields {
		if v.Fields[i].Key == key {
			return v.Fields[i].Value, true
		}
	}
	return Value{}, false
}

// Error is a positioned parse error.
type Error struct {
	Line, Col int // 1-based; Col counts bytes
	Msg       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("toml: line %d, column %d: %s", e.Line, e.Col, e.Msg)
}

// MaxDepth bounds nesting of arrays, inline tables and dotted tables.
const MaxDepth = 64

// Parse reads a TOML document. The result is a Table value holding the root
// entries. A leading UTF-8 BOM is not expected (callers normalise first).
func Parse(src []byte) (root Value, err error) {
	p := &parser{src: src, line: 1, lineStart: 0}
	n := &node{kind: Table, line: 1, defined: true}
	p.root = n
	defer func() {
		if r := recover(); r != nil {
			pe, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			root, err = Value{}, pe
		}
	}()
	p.document()
	return n.freeze(), nil
}

// node is the mutable tree built while parsing.
type node struct {
	kind    Kind
	text    string
	line    int
	items   []*node
	fields  []*entry
	defined bool // table: header or inline definition seen
	inline  bool // inline table or static array: closed to extension
	aot     bool // array of tables
}

type entry struct {
	key  string
	line int
	val  *node
}

func (n *node) get(key string) *entry {
	for _, e := range n.fields {
		if e.key == key {
			return e
		}
	}
	return nil
}

func (n *node) freeze() Value {
	v := Value{Kind: n.kind, Text: n.text, Line: n.line}
	switch n.kind { //nolint:exhaustive // scalars carry only text
	case Array:
		v.Items = make([]Value, len(n.items))
		for i, it := range n.items {
			v.Items[i] = it.freeze()
		}
	case Table:
		v.Fields = make([]Field, len(n.fields))
		for i, e := range n.fields {
			v.Fields[i] = Field{Key: e.key, Value: e.val.freeze(), Line: e.line}
		}
	}
	return v
}

type parser struct {
	src       []byte
	pos       int
	line      int
	lineStart int
	root      *node
	cur       *node // table receiving key/value lines
	depth     int
}

func (p *parser) fail(msg string) {
	panic(&Error{Line: p.line, Col: p.pos - p.lineStart + 1, Msg: msg})
}

func (p *parser) hasPrefix(s string) bool {
	return len(p.src)-p.pos >= len(s) && string(p.src[p.pos:p.pos+len(s)]) == s
}

func (p *parser) eof() bool { return p.pos >= len(p.src) }

func (p *parser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

func (p *parser) newline() {
	p.line++
	p.lineStart = p.pos
}

func (p *parser) skipSpace() {
	for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

// skipComment skips a '#' comment up to (not including) the line break.
func (p *parser) skipComment() {
	if p.peek() != '#' {
		return
	}
	for !p.eof() && p.src[p.pos] != '\n' {
		c := p.src[p.pos]
		if c == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
			break
		}
		if c < 0x20 && c != '\t' || c == 0x7f {
			p.fail("control character in comment")
		}
		p.pos++
	}
}

// eol consumes optional space, a comment and the line break (or end of input).
func (p *parser) eol() {
	p.skipSpace()
	p.skipComment()
	switch {
	case p.eof():
	case p.src[p.pos] == '\n':
		p.pos++
		p.newline()
	case p.src[p.pos] == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n':
		p.pos += 2
		p.newline()
	default:
		p.fail("expected end of line")
	}
}

func (p *parser) document() {
	p.cur = p.root
	for !p.eof() {
		p.skipSpace()
		switch {
		case p.eof():
			return
		case p.peek() == '#' || p.peek() == '\n' || p.peek() == '\r':
			p.eol()
		case p.peek() == '[':
			p.header()
			p.eol()
		default:
			p.keyValue(p.cur)
			p.eol()
		}
	}
}

func (p *parser) header() {
	p.pos++
	array := p.peek() == '['
	if array {
		p.pos++
	}
	p.skipSpace()
	line := p.line
	path := p.key()
	p.skipSpace()
	if p.peek() != ']' {
		p.fail("expected ]")
	}
	p.pos++
	if array {
		if p.peek() != ']' {
			p.fail("expected ]]")
		}
		p.pos++
	}
	t := p.root
	last := len(path) - 1
	for i, k := range path {
		if i == last {
			t = p.defineLast(t, k, line, array)
			break
		}
		t = p.descend(t, k, line)
	}
	p.cur = t
}

// descend finds or creates the intermediate table k of t (an implicit table);
// an array of tables resolves to its last element.
func (p *parser) descend(t *node, k string, line int) *node {
	e := t.get(k)
	if e == nil {
		n := &node{kind: Table, line: line}
		t.fields = append(t.fields, &entry{key: k, line: line, val: n})
		return n
	}
	switch {
	case e.val.kind == Table && !e.val.inline:
		return e.val
	case e.val.kind == Array && e.val.aot:
		return e.val.items[len(e.val.items)-1]
	}
	p.fail(fmt.Sprintf("key %q is not a table", k))
	return nil
}

func (p *parser) defineLast(t *node, k string, line int, array bool) *node {
	e := t.get(k)
	if array {
		if e == nil {
			arr := &node{kind: Array, line: line, aot: true}
			t.fields = append(t.fields, &entry{key: k, line: line, val: arr})
			e = t.fields[len(t.fields)-1]
		} else if e.val.kind != Array || !e.val.aot {
			p.fail(fmt.Sprintf("key %q is already defined", k))
		}
		n := &node{kind: Table, line: line, defined: true}
		e.val.items = append(e.val.items, n)
		return n
	}
	if e == nil {
		n := &node{kind: Table, line: line, defined: true}
		t.fields = append(t.fields, &entry{key: k, line: line, val: n})
		return n
	}
	if e.val.kind != Table || e.val.inline || e.val.defined {
		p.fail(fmt.Sprintf("table %q is already defined", k))
	}
	e.val.defined = true
	return e.val
}

// key reads a possibly dotted key.
func (p *parser) key() []string {
	var parts []string
	for {
		p.skipSpace()
		parts = append(parts, p.keyPart())
		p.skipSpace()
		if p.peek() != '.' {
			return parts
		}
		p.pos++
	}
}

func isBare(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

func (p *parser) keyPart() string {
	switch c := p.peek(); {
	case c == '"':
		return p.basicString()
	case c == '\'':
		return p.literalString()
	case isBare(c):
		start := p.pos
		for !p.eof() && isBare(p.src[p.pos]) {
			p.pos++
		}
		return string(p.src[start:p.pos])
	}
	p.fail("expected a key")
	return ""
}

// keyValue parses "key = value" into table t (dotted keys create sub-tables).
func (p *parser) keyValue(t *node) {
	line := p.line
	path := p.key()
	p.skipSpace()
	if p.peek() != '=' {
		p.fail("expected =")
	}
	p.pos++
	p.skipSpace()
	cur := t
	for _, k := range path[:len(path)-1] {
		e := cur.get(k)
		switch {
		case e == nil:
			n := &node{kind: Table, line: line, defined: true}
			cur.fields = append(cur.fields, &entry{key: k, line: line, val: n})
			cur = n
		case e.val.kind == Table && !e.val.inline:
			cur = e.val
		default:
			p.fail(fmt.Sprintf("key %q is not a table", k))
		}
	}
	last := path[len(path)-1]
	if cur.get(last) != nil {
		p.fail(fmt.Sprintf("duplicate key %q", last))
	}
	v := p.value()
	cur.fields = append(cur.fields, &entry{key: last, line: line, val: v})
}

func (p *parser) value() *node {
	p.depth++
	if p.depth > MaxDepth {
		p.fail("nesting too deep")
	}
	defer func() { p.depth-- }()
	line := p.line
	switch c := p.peek(); {
	case p.eof() || c == '\n' || c == '\r':
		p.fail("expected a value")
	case c == '"':
		if p.hasPrefix(`"""`) {
			return &node{kind: String, line: line, text: p.multiBasic()}
		}
		return &node{kind: String, line: line, text: p.basicString()}
	case c == '\'':
		if p.hasPrefix("'''") {
			return &node{kind: String, line: line, text: p.multiLiteral()}
		}
		return &node{kind: String, line: line, text: p.literalString()}
	case c == '[':
		return p.array()
	case c == '{':
		return p.inlineTable()
	}
	return p.scalar()
}

func (p *parser) array() *node {
	n := &node{kind: Array, line: p.line, inline: true}
	p.pos++
	for {
		p.skipArraySpace()
		if p.peek() == ']' {
			p.pos++
			return n
		}
		n.items = append(n.items, p.value())
		p.skipArraySpace()
		switch p.peek() {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return n
		default:
			p.fail("expected , or ] in array")
		}
	}
}

// skipArraySpace skips whitespace, comments and line breaks inside an array.
func (p *parser) skipArraySpace() {
	for {
		p.skipSpace()
		p.skipComment()
		switch {
		case p.eof():
			p.fail("unterminated array")
		case p.src[p.pos] == '\n':
			p.pos++
			p.newline()
		case p.src[p.pos] == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n':
			p.pos += 2
			p.newline()
		default:
			return
		}
	}
}

func (p *parser) inlineTable() *node {
	n := &node{kind: Table, line: p.line, defined: true, inline: true}
	p.pos++
	p.skipSpace()
	if p.peek() == '}' {
		p.pos++
		return n
	}
	for {
		p.skipSpace()
		p.keyValue(n)
		p.skipSpace()
		switch p.peek() {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return n
		default:
			p.fail("expected , or } in inline table")
		}
	}
}

func isDelim(c byte) bool {
	return c == ',' || c == ']' || c == '}' || c == '#' || c == '\n' || c == '\r' || c == ' ' || c == '\t'
}

// scalar reads a boolean, number or date/time.
func (p *parser) scalar() *node {
	line := p.line
	start := p.pos
	for !p.eof() && !isDelim(p.src[p.pos]) {
		p.pos++
	}
	tok := string(p.src[start:p.pos])
	if tok == "" {
		p.fail("expected a value")
	}
	if tok == "true" || tok == "false" {
		return &node{kind: Bool, line: line, text: tok}
	}
	if isDate(tok) {
		// A date and a time may be separated by one space.
		if len(tok) == 10 && p.peek() == ' ' && p.pos+1 < len(p.src) && isDigit(p.src[p.pos+1]) {
			save := p.pos
			p.pos++
			ts := p.pos
			for !p.eof() && !isDelim(p.src[p.pos]) {
				p.pos++
			}
			if t := string(p.src[ts:p.pos]); isTimeStart(t) {
				tok += " " + t
			} else {
				p.pos = save
			}
		}
		if !validDateTime(tok) {
			p.pos = start
			p.fail("invalid date or time")
		}
		return &node{kind: DateTime, line: line, text: tok}
	}
	if isTimeStart(tok) {
		if !validDateTime(tok) {
			p.pos = start
			p.fail("invalid time")
		}
		return &node{kind: DateTime, line: line, text: tok}
	}
	if k, text, ok := number(tok); ok {
		return &node{kind: k, line: line, text: text}
	}
	p.pos = start
	p.fail("invalid value")
	return nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isDate(s string) bool {
	return len(s) >= 10 && isDigit(s[0]) && isDigit(s[1]) && isDigit(s[2]) && isDigit(s[3]) && s[4] == '-'
}

func isTimeStart(s string) bool {
	return len(s) >= 5 && isDigit(s[0]) && isDigit(s[1]) && s[2] == ':'
}
