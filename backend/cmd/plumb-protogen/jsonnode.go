package main

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// node is a parsed JSON value that keeps object member order, so generated code follows the catalogue's order.
type node struct {
	kind    jsontext.Kind // '{', '[', '"', '0', 't', 'f' or 'n'
	members []member
	items   []*node
	str     string // string value, or the literal text of a number
	boolean bool
}

type member struct {
	key string
	val *node
}

func parseNode(data []byte) (*node, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	n, err := readNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); err == nil {
		return nil, errors.New("trailing data after the JSON value")
	}
	return n, nil
}

func readNode(dec *jsontext.Decoder) (*node, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	n := &node{kind: tok.Kind()}
	switch tok.Kind() {
	case '{':
		for dec.PeekKind() != '}' {
			keyTok, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			key := keyTok.String() // read before the next decoder call voids the token
			val, err := readNode(dec)
			if err != nil {
				return nil, err
			}
			n.members = append(n.members, member{key: key, val: val})
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
	case '[':
		for dec.PeekKind() != ']' {
			item, err := readNode(dec)
			if err != nil {
				return nil, err
			}
			n.items = append(n.items, item)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
	case '"', '0':
		n.str = tok.String()
	case 't', 'f':
		n.boolean = tok.Bool()
	case 'n':
	default:
		return nil, fmt.Errorf("unexpected JSON token %v", tok.Kind())
	}
	return n, nil
}

// get returns the member named key, or nil.
func (n *node) get(key string) *node {
	if n == nil || n.kind != '{' {
		return nil
	}
	for _, m := range n.members {
		if m.key == key {
			return m.val
		}
	}
	return nil
}

func (n *node) has(key string) bool { return n.get(key) != nil }

// onlyKeys fails if n has a member outside allowed: the generator supports a strict subset of the formats.
func (n *node) onlyKeys(where string, allowed ...string) error {
	for _, m := range n.members {
		if !slices.Contains(allowed, m.key) {
			return fmt.Errorf("%s: unsupported member %q", where, m.key)
		}
	}
	return nil
}

func (n *node) stringAt(where, key string, required bool) (string, error) {
	v := n.get(key)
	if v == nil {
		if required {
			return "", fmt.Errorf("%s: missing %q", where, key)
		}
		return "", nil
	}
	if v.kind != '"' {
		return "", fmt.Errorf("%s: %q must be a string", where, key)
	}
	return v.str, nil
}

func (n *node) boolAt(where, key string) (bool, error) {
	v := n.get(key)
	if v == nil {
		return false, fmt.Errorf("%s: missing %q", where, key)
	}
	if v.kind != 't' && v.kind != 'f' {
		return false, fmt.Errorf("%s: %q must be a boolean", where, key)
	}
	return v.boolean, nil
}

// intAt returns the integer member key; ok is false when it is absent.
func (n *node) intAt(where, key string) (val int64, ok bool, err error) {
	v := n.get(key)
	if v == nil {
		return 0, false, nil
	}
	if v.kind != '0' {
		return 0, false, fmt.Errorf("%s: %q must be a number", where, key)
	}
	i, err := strconv.ParseInt(v.str, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("%s: %q must be an integer: %w", where, key, err)
	}
	return i, true, nil
}

// writeJSON writes n as indented JSON in member order, skipping members for which drop returns true. Used for
// the MCP tool definitions.
func (n *node) writeJSON(b *strings.Builder, indent string, drop func(key string) bool) {
	switch n.kind {
	case '{':
		var kept []member
		for _, m := range n.members {
			if drop == nil || !drop(m.key) {
				kept = append(kept, m)
			}
		}
		if len(kept) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{\n")
		for i, m := range kept {
			b.WriteString(indent + "  ")
			b.WriteString(quoteJSON(m.key))
			b.WriteString(": ")
			m.val.writeJSON(b, indent+"  ", drop)
			if i < len(kept)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "}")
	case '[':
		if len(n.items) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[\n")
		for i, it := range n.items {
			b.WriteString(indent + "  ")
			it.writeJSON(b, indent+"  ", drop)
			if i < len(n.items)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(indent + "]")
	case '"':
		b.WriteString(quoteJSON(n.str))
	case '0':
		b.WriteString(n.str)
	case 't':
		b.WriteString("true")
	case 'f':
		b.WriteString("false")
	default:
		b.WriteString("null")
	}
}

func quoteJSON(s string) string {
	v, err := jsontext.AppendQuote(nil, s)
	if err != nil {
		// AppendQuote fails only on invalid UTF-8, which the decoder already rejected.
		panic(err)
	}
	return string(v)
}

// Constructors for nodes the generator synthesises.
func strNode(s string) *node { return &node{kind: '"', str: s} }

func boolNode(b bool) *node {
	if b {
		return &node{kind: 't', boolean: true}
	}
	return &node{kind: 'f'}
}

func objNode(members ...member) *node { return &node{kind: '{', members: members} }

func arrNode(items ...*node) *node { return &node{kind: '[', items: items} }
