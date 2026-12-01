package config

import (
	"errors"
	"fmt"

	"plumb.app/backend/internal/markdown/toml"
)

func parseTOML(src []byte, depth int) (*Node, error) {
	root, err := toml.Parse(src)
	if err != nil {
		if _, ok := errors.AsType[*toml.Error](err); ok {
			return nil, fmt.Errorf("%w: toml: %w", ErrSyntax, err)
		}
		return nil, err
	}
	idx := newLineIndex(src)
	return tomlNode(&root, depth, idx), nil
}

func tomlNode(v *toml.Value, depth int, idx *lineIndex) *Node {
	switch v.Kind {
	case toml.Table:
		n := &Node{Kind: Mapping}
		if depth < 1 {
			return n
		}
		for i := range v.Fields {
			f := &v.Fields[i]
			start := idx.lineStart(f.Line)
			e := Entry{Key: f.Key, Start: start + keyColumn(idx, f.Line)}
			e.End = max(e.Start, idx.lineEnd(lastTOMLLine(&f.Value, f.Line)))
			e.Value = tomlNode(&f.Value, depth-1, idx)
			n.Entries = append(n.Entries, e)
		}
		return n
	case toml.Array:
		return &Node{Kind: Sequence}
	case toml.String, toml.Integer, toml.Float, toml.Bool, toml.DateTime:
		return &Node{Kind: Scalar, Text: v.Text}
	}
	return &Node{Kind: Scalar, Text: v.Text}
}

// keyColumn is the byte offset of the first non-blank byte of a line, where a
// key or a "[table]" header starts.
func keyColumn(idx *lineIndex, line int) int {
	start := idx.lineStart(line)
	i := start
	for i < len(idx.text) && (idx.text[i] == ' ' || idx.text[i] == '\t') {
		i++
	}
	return i - start
}

// lastTOMLLine is the last line any value inside v starts on (the reader
// records start lines only), at least line.
func lastTOMLLine(v *toml.Value, line int) int {
	last := max(line, v.Line)
	for i := range v.Items {
		last = max(last, lastTOMLLine(&v.Items[i], last))
	}
	for i := range v.Fields {
		last = max(last, v.Fields[i].Line, lastTOMLLine(&v.Fields[i].Value, last))
	}
	return last
}
