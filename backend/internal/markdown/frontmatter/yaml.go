package frontmatter

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"plumb.app/backend/internal/markdown/doc"
)

// lineOffset converts a line inside the block to a file line: the content
// starts on line 2, after the opening fence.
const lineOffset = 1

var errBudget = errors.New("front matter expands to too many values (anchor/alias bomb?)")

type yamlWalker struct {
	budget  int
	anchors map[string]ast.Node
	depth   int
}

func parseYAML(content []byte) (fields []doc.Field, err error) {
	defer func() {
		if r := recover(); r != nil {
			fields, err = nil, fmt.Errorf("yaml: %v", r)
		}
	}()
	file, err := parser.ParseBytes(content, 0)
	if err != nil {
		return nil, fmt.Errorf("yaml: %w", err)
	}
	if len(file.Docs) == 0 || file.Docs[0].Body == nil {
		return []doc.Field{}, nil
	}
	w := &yamlWalker{budget: MaxNodes, anchors: map[string]ast.Node{}}
	body := w.unwrap(file.Docs[0].Body)
	switch body.(type) {
	case *ast.MappingNode, *ast.MappingValueNode:
	case *ast.NullNode:
		return []doc.Field{}, nil
	default:
		return nil, errors.New("yaml: front matter is not a mapping")
	}
	v, err := w.value(body)
	if err != nil {
		return nil, err
	}
	return v.Fields, nil
}

// unwrap strips tags (never evaluated) and anchors (recorded) off n.
func (w *yamlWalker) unwrap(n ast.Node) ast.Node {
	for {
		switch t := n.(type) {
		case *ast.TagNode:
			n = t.Value
		case *ast.AnchorNode:
			w.anchors[t.Name.String()] = t.Value
			n = t.Value
		default:
			return n
		}
	}
}

func (w *yamlWalker) value(n ast.Node) (doc.Value, error) {
	w.budget--
	if w.budget < 0 {
		return doc.Value{}, errBudget
	}
	w.depth++
	defer func() { w.depth-- }()
	if w.depth > 64 {
		return doc.Value{}, errors.New("yaml: nesting too deep")
	}
	n = w.unwrap(n)
	switch t := n.(type) {
	case nil, *ast.NullNode:
		return doc.Value{Kind: doc.ValueNull}, nil
	case *ast.AliasNode:
		target, ok := w.anchors[t.Value.String()]
		if !ok {
			return doc.Value{}, fmt.Errorf("yaml: unknown alias *%s", t.Value.String())
		}
		return w.value(target)
	case *ast.MappingNode:
		return w.mapping(t.Values)
	case *ast.MappingValueNode:
		return w.mapping([]*ast.MappingValueNode{t})
	case *ast.SequenceNode:
		items := make([]doc.Value, 0, len(t.Values))
		for _, it := range t.Values {
			v, err := w.value(it)
			if err != nil {
				return doc.Value{}, err
			}
			items = append(items, v)
		}
		return doc.Value{Kind: doc.ValueList, Items: items, Fields: []doc.Field{}}, nil
	case *ast.LiteralNode:
		return doc.Value{Kind: doc.ValueString, Text: t.Value.Value}, nil
	case *ast.StringNode:
		if t.Token.Type == token.StringType && isTimestamp(t.Value) {
			return doc.Value{Kind: doc.ValueDateTime, Text: t.Value}, nil
		}
		return doc.Value{Kind: doc.ValueString, Text: t.Value}, nil
	case *ast.IntegerNode:
		return doc.Value{Kind: doc.ValueInt, Text: t.Token.Value}, nil
	case *ast.FloatNode:
		return doc.Value{Kind: doc.ValueFloat, Text: t.Token.Value}, nil
	case *ast.InfinityNode:
		return doc.Value{Kind: doc.ValueFloat, Text: t.Token.Value}, nil
	case *ast.NanNode:
		return doc.Value{Kind: doc.ValueFloat, Text: t.Token.Value}, nil
	case *ast.BoolNode:
		return doc.Value{Kind: doc.ValueBool, Text: strconv.FormatBool(t.Value)}, nil
	case *ast.MergeKeyNode:
		return doc.Value{Kind: doc.ValueString, Text: "<<"}, nil
	}
	return doc.Value{Kind: doc.ValueString, Text: n.String()}, nil
}

func (w *yamlWalker) mapping(values []*ast.MappingValueNode) (doc.Value, error) {
	fields := make([]doc.Field, 0, len(values))
	for _, mv := range values {
		key, err := w.keyText(mv.Key)
		if err != nil {
			return doc.Value{}, err
		}
		v, err := w.value(mv.Value)
		if err != nil {
			return doc.Value{}, err
		}
		fields = append(fields, doc.Field{Key: key, Value: v, Line: mv.Key.GetToken().Position.Line + lineOffset})
	}
	return doc.Value{Kind: doc.ValueMap, Items: []doc.Value{}, Fields: fields}, nil
}

func (w *yamlWalker) keyText(k ast.Node) (string, error) {
	if mk, ok := k.(*ast.MappingKeyNode); ok {
		k = mk.Value
	}
	v, err := w.value(k)
	if err != nil {
		return "", err
	}
	if v.Kind == doc.ValueList || v.Kind == doc.ValueMap {
		return k.String(), nil
	}
	return v.Text, nil
}

var timestampRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([Tt ]\d{2}:\d{2}:\d{2}(\.\d+)?\s*(Z|[+-]\d{2}(:?\d{2})?)?)?$`)

func isTimestamp(s string) bool { return timestampRE.MatchString(s) }
