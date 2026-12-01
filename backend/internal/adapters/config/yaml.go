package config

import (
	"fmt"
	"strings"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// maxYAMLEntries bounds the entries built from one document, so a hostile
// file cannot make the walk unbounded.
const maxYAMLEntries = 100_000

type yamlReader struct {
	idx    *lineIndex
	budget int
}

func parseYAML(src []byte, depth int) (root *Node, err error) {
	defer func() {
		if r := recover(); r != nil { // the YAML parser is third-party: never let it crash the indexer
			root, err = nil, fmt.Errorf("%w: yaml: %v", ErrSyntax, r)
		}
	}()
	f, perr := parser.ParseBytes(src, 0)
	if perr != nil {
		return nil, fmt.Errorf("%w: yaml: %w", ErrSyntax, perr)
	}
	r := &yamlReader{idx: newLineIndex(src), budget: maxYAMLEntries}
	if len(f.Docs) == 0 || f.Docs[0].Body == nil {
		return &Node{Kind: Mapping}, nil
	}
	n := r.node(f.Docs[0].Body, depth)
	if n.Kind != Mapping {
		return &Node{Kind: Mapping}, nil
	}
	return n, nil
}

func unwrapYAML(n ast.Node) ast.Node {
	for {
		switch t := n.(type) {
		case *ast.TagNode:
			n = t.Value
		case *ast.AnchorNode:
			n = t.Value
		default:
			return n
		}
	}
}

func (r *yamlReader) node(n ast.Node, depth int) *Node {
	n = unwrapYAML(n)
	switch t := n.(type) {
	case *ast.MappingNode:
		return r.mapping(t.Values, depth)
	case *ast.MappingValueNode:
		return r.mapping([]*ast.MappingValueNode{t}, depth)
	case *ast.SequenceNode:
		return &Node{Kind: Sequence}
	case nil, *ast.NullNode:
		return &Node{Kind: Scalar}
	}
	return &Node{Kind: Scalar, Text: yamlScalar(n)}
}

func (r *yamlReader) mapping(values []*ast.MappingValueNode, depth int) *Node {
	out := &Node{Kind: Mapping}
	if depth < 1 {
		return out
	}
	for _, mv := range values {
		if r.budget--; r.budget < 0 {
			break
		}
		if _, merge := mv.Key.(*ast.MergeKeyNode); merge {
			continue
		}
		tk := mv.Key.GetToken()
		if tk == nil {
			continue
		}
		e := Entry{Key: yamlScalar(mv.Key), Start: r.idx.at(tk.Position.Line, tk.Position.Column)}
		e.End = max(e.Start, r.idx.lineEnd(r.lastLine(mv)))
		e.Value = r.node(mv.Value, depth-1)
		out.Entries = append(out.Entries, e)
	}
	return out
}

// lastLine is the last source line any token of n reaches.
func (r *yamlReader) lastLine(n ast.Node) int {
	last := 1
	ast.Walk(lineVisitor{&last}, n)
	return last
}

type lineVisitor struct{ last *int }

func (v lineVisitor) Visit(n ast.Node) ast.Visitor {
	if tk := n.GetToken(); tk != nil {
		// A token's origin may start with the line break before it; only the
		// breaks inside the trimmed text belong to the token.
		end := tk.Position.Line + strings.Count(strings.TrimSpace(tk.Origin), "\n")
		*v.last = max(*v.last, end)
	}
	return v
}

func yamlScalar(n ast.Node) string {
	switch t := unwrapYAML(n).(type) {
	case *ast.StringNode:
		return t.Value
	case *ast.LiteralNode:
		return strings.TrimRight(t.Value.Value, "\n")
	case *ast.MappingKeyNode:
		return yamlScalar(t.Value)
	case *ast.AliasNode:
		return "*" + yamlScalar(t.Value)
	case nil:
		return ""
	default:
		if tk := n.GetToken(); tk != nil {
			return strings.TrimSpace(tk.Value)
		}
	}
	return ""
}
