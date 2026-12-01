package config

import (
	"bytes"
	"errors"
	"strings"

	"plumb.app/backend/internal/core"
)

// Format is a structured-data file format.
type Format string

// The formats this package reads.
const (
	YAML Format = "yaml"
	JSON Format = "json"
	TOML Format = "toml"
	Env  Format = "env"
)

// FormatOf names the format of path: "*.yaml|*.yml", "*.json", "*.toml", or
// ".env.example" (never ".env" or any other ".env.*": they may hold secrets).
func FormatOf(p core.RepoPath) (Format, bool) {
	base := p.Base()
	if base == ".env.example" {
		return Env, true
	}
	switch strings.ToLower(p.Ext()) {
	case ".yaml", ".yml":
		return YAML, true
	case ".json":
		return JSON, true
	case ".toml":
		return TOML, true
	}
	return "", false
}

// NodeKind is the shape of a Node.
type NodeKind string

// Node kinds. A mapping or sequence cut off by the depth limit keeps its kind
// and has no entries.
const (
	Scalar   NodeKind = "scalar"
	Mapping  NodeKind = "mapping"
	Sequence NodeKind = "sequence"
)

// Node is a parsed value. Offsets are into the normalised text given to Parse.
type Node struct {
	Kind NodeKind
	// Text is a scalar's text: strings decoded, other scalars as written.
	Text string
	// Entries holds a mapping's keys in document order.
	Entries []Entry
}

// Entry is one key of a mapping.
type Entry struct {
	Key string
	// Start is the offset of the key; End the offset after the last byte of
	// the entry's value (the end of its last line for multi-line values).
	Start, End int
	Value      *Node
}

// Get returns the value of the first entry named key.
func (n *Node) Get(key string) (*Node, bool) {
	if n == nil {
		return nil, false
	}
	for i := range n.Entries {
		if n.Entries[i].Key == key {
			return n.Entries[i].Value, true
		}
	}
	return nil, false
}

// ErrSyntax is wrapped by every Parse error caused by malformed input.
var ErrSyntax = errors.New("config: malformed input")

// Parse reads src (normalised UTF-8, LF line ends) in the given format and
// returns its root. Only mappings are descended into, and only depth levels
// deep: depth 1 keeps the root's keys, depth 3 their children and
// grandchildren. A document whose root is not a mapping yields an empty
// Mapping root. The Env format yields one scalar-free entry per key.
func Parse(format Format, src []byte, depth int) (*Node, error) {
	switch format {
	case YAML:
		return parseYAML(src, depth)
	case JSON:
		return parseJSON(src, depth)
	case TOML:
		return parseTOML(src, depth)
	case Env:
		return parseEnv(src), nil
	}
	return nil, errors.New("config: unknown format " + string(format))
}

// lineIndex maps lines to offsets of one text.
type lineIndex struct {
	text   []byte
	starts []int
}

func newLineIndex(text []byte) *lineIndex {
	starts := []int{0}
	for i, c := range text {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return &lineIndex{text: text, starts: starts}
}

// lineStart is the offset of the start of 1-based line.
func (x *lineIndex) lineStart(line int) int {
	line = max(1, min(line, len(x.starts)))
	return x.starts[line-1]
}

// lineEnd is the offset of the end of 1-based line, before its line break and
// trailing spaces.
func (x *lineIndex) lineEnd(line int) int {
	line = max(1, min(line, len(x.starts)))
	end := len(x.text)
	if line < len(x.starts) {
		end = x.starts[line] - 1
	}
	return x.lineStart(line) + len(bytes.TrimRight(x.text[x.lineStart(line):end], " \t\r"))
}

// at is the offset of 1-based line and 1-based column counted in runes.
func (x *lineIndex) at(line, col int) int {
	start := x.lineStart(line)
	end := x.lineEnd(line)
	line0 := string(x.text[start:end])
	n := 0
	for i := range line0 {
		n++
		if n >= col {
			return start + i
		}
	}
	return end
}
