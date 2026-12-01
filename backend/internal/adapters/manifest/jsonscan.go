package manifest

import (
	"errors"
	"strconv"
	"unicode/utf8"
)

// jval is a JSON value with the byte offset where it starts. Object members
// keep document order and duplicates (encoding/json would drop them).
type jval struct {
	kind   byte // 'o' object, 'a' array, 's' string, 'v' number, bool or null
	str    string
	fields []jfield
	items  []jval
	off    int
}

type jfield struct {
	key string
	val jval
	off int // offset of the key
}

func (v *jval) get(key string) (jval, bool) {
	for i := range v.fields {
		if v.fields[i].key == key {
			return v.fields[i].val, true
		}
	}
	return jval{}, false
}

const maxJSONDepth = 200

type jparser struct {
	src   []byte
	pos   int
	depth int
}

var errJSON = errors.New("invalid JSON")

func parseJSON(src []byte) (jval, error) {
	p := &jparser{src: src}
	p.ws()
	v, err := p.value()
	if err != nil {
		return jval{}, err
	}
	p.ws()
	if p.pos != len(p.src) {
		return jval{}, p.fail("trailing characters")
	}
	return v, nil
}

func (p *jparser) fail(msg string) error {
	return errors.Join(errJSON, errors.New(msg+" at byte "+strconv.Itoa(p.pos)))
}

func (p *jparser) ws() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *jparser) value() (jval, error) {
	if p.pos >= len(p.src) {
		return jval{}, p.fail("unexpected end")
	}
	start := p.pos
	switch p.src[p.pos] {
	case '{':
		return p.object()
	case '[':
		return p.array()
	case '"':
		s, err := p.str()
		return jval{kind: 's', str: s, off: start}, err
	default:
		for p.pos < len(p.src) && !isJSONEnd(p.src[p.pos]) {
			p.pos++
		}
		if p.pos == start {
			return jval{}, p.fail("unexpected character")
		}
		return jval{kind: 'v', str: string(p.src[start:p.pos]), off: start}, nil
	}
}

func isJSONEnd(c byte) bool {
	switch c {
	case ',', '}', ']', ' ', '\t', '\n', '\r', ':':
		return true
	}
	return false
}

func (p *jparser) enter() error {
	p.depth++
	if p.depth > maxJSONDepth {
		return p.fail("nesting too deep")
	}
	return nil
}

func (p *jparser) object() (jval, error) {
	v := jval{kind: 'o', off: p.pos}
	if err := p.enter(); err != nil {
		return v, err
	}
	defer func() { p.depth-- }()
	p.pos++
	p.ws()
	if p.pos < len(p.src) && p.src[p.pos] == '}' {
		p.pos++
		return v, nil
	}
	for {
		p.ws()
		if p.pos >= len(p.src) || p.src[p.pos] != '"' {
			return v, p.fail("expected a key")
		}
		off := p.pos
		key, err := p.str()
		if err != nil {
			return v, err
		}
		p.ws()
		if p.pos >= len(p.src) || p.src[p.pos] != ':' {
			return v, p.fail("expected ':'")
		}
		p.pos++
		p.ws()
		val, err := p.value()
		if err != nil {
			return v, err
		}
		v.fields = append(v.fields, jfield{key: key, val: val, off: off})
		p.ws()
		if p.pos >= len(p.src) {
			return v, p.fail("unexpected end")
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return v, nil
		default:
			return v, p.fail("expected ',' or '}'")
		}
	}
}

func (p *jparser) array() (jval, error) {
	v := jval{kind: 'a', off: p.pos}
	if err := p.enter(); err != nil {
		return v, err
	}
	defer func() { p.depth-- }()
	p.pos++
	p.ws()
	if p.pos < len(p.src) && p.src[p.pos] == ']' {
		p.pos++
		return v, nil
	}
	for {
		p.ws()
		item, err := p.value()
		if err != nil {
			return v, err
		}
		v.items = append(v.items, item)
		p.ws()
		if p.pos >= len(p.src) {
			return v, p.fail("unexpected end")
		}
		switch p.src[p.pos] {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return v, nil
		default:
			return v, p.fail("expected ',' or ']'")
		}
	}
}

// str reads a string literal at p.pos.
func (p *jparser) str() (string, error) {
	start := p.pos
	p.pos++
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case '\\':
			p.pos += 2
			continue
		case '"':
			p.pos++
			s, err := strconv.Unquote(string(p.src[start:p.pos]))
			if err != nil {
				// JSON escapes Go does not know (\/, lone surrogates): keep the raw text.
				raw := string(p.src[start+1 : p.pos-1])
				if !utf8.ValidString(raw) {
					return "", p.fail("invalid string")
				}
				return raw, nil
			}
			return s, nil
		case '\n':
			return "", p.fail("newline in string")
		}
		p.pos++
	}
	return "", p.fail("unterminated string")
}
