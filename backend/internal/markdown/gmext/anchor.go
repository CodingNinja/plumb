package gmext

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// KindAnchor is the kind of Anchor nodes.
var KindAnchor = ast.NewNodeKind("Anchor")

// AnchorAttr is one name or id attribute of an anchor tag. Value is the raw
// attribute text between the quotes: character references are not decoded.
type AnchorAttr struct {
	Name  string // "name" or "id", lower case
	Value string
	Full  Span // name="value", from the attribute name to the closing quote
	Inner Span // value, without quotes
}

// Anchor is an <a ...> open tag that carries a name or id attribute, a target
// for #fragment links. It is a child of the RawHTML node (inline) or the
// HTMLBlock node that holds the tag, and has no children. Full is the whole
// tag, "<a" through ">"; Inner is the value of the first of its Attrs.
// Attrs lists the non-empty name and id attributes in source order.
type Anchor struct {
	ast.BaseInline
	Attrs       []AnchorAttr
	Full, Inner Span
}

// Kind implements ast.Node.
func (n *Anchor) Kind() ast.NodeKind { return KindAnchor }

// Dump implements ast.Node.
func (n *Anchor) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// IDs returns the anchor's fragment names: its name and id values.
func (n *Anchor) IDs() []string {
	ids := make([]string, 0, len(n.Attrs))
	for _, a := range n.Attrs {
		ids = append(ids, a.Value)
	}
	return ids
}

type anchorTransformer struct{}

func (anchorTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch h := n.(type) {
		case *ast.RawHTML:
			if h.Segments.Len() == 0 {
				return ast.WalkContinue, nil
			}
			lo := h.Segments.At(0).Start
			hi := h.Segments.At(h.Segments.Len() - 1).Stop
			attach(h, src, lo, hi)
		case *ast.HTMLBlock:
			// Types 1-5 are script/pre/style, comments, processing
			// instructions, declarations and CDATA: no anchors there.
			if h.HTMLBlockType != ast.HTMLBlockType6 && h.HTMLBlockType != ast.HTMLBlockType7 {
				return ast.WalkContinue, nil
			}
			for i := range h.Lines().Len() {
				l := h.Lines().At(i)
				attach(h, src, l.Start, l.Stop)
			}
		}
		return ast.WalkContinue, nil
	})
}

// attach appends an Anchor child to parent for every anchor open tag found in
// src[lo:hi].
func attach(parent ast.Node, src []byte, lo, hi int) {
	for i := lo; i+2 < hi; i++ {
		if src[i] != '<' || (src[i+1] != 'a' && src[i+1] != 'A') {
			continue
		}
		if a, end := parseAnchor(src, i, hi); a != nil {
			parent.AppendChild(parent, a)
			i = end - 1
		}
	}
}

// parseAnchor parses an "<a" open tag at src[i], not reaching past hi. It
// returns nil unless the tag is well formed and has a non-empty name or id.
func parseAnchor(src []byte, i, hi int) (*Anchor, int) {
	j := i + 2
	if j >= hi || !isHTMLSpace(src[j]) {
		return nil, 0
	}
	a := &Anchor{}
	for {
		for j < hi && isHTMLSpace(src[j]) {
			j++
		}
		if j >= hi {
			return nil, 0
		}
		if src[j] == '>' || (src[j] == '/' && j+1 < hi && src[j+1] == '>') {
			if src[j] == '/' {
				j++
			}
			break
		}
		// attribute name
		ns := j
		if !isAttrStart(src[j]) {
			return nil, 0
		}
		for j < hi && isAttrChar(src[j]) {
			j++
		}
		name := bytes.ToLower(src[ns:j])
		k := j
		for k < hi && isHTMLSpace(src[k]) {
			k++
		}
		if k >= hi || src[k] != '=' {
			continue // valueless attribute
		}
		k++
		for k < hi && isHTMLSpace(src[k]) {
			k++
		}
		if k >= hi {
			return nil, 0
		}
		var v Span
		switch q := src[k]; q {
		case '"', '\'':
			e := bytes.IndexByte(src[k+1:hi], q)
			if e < 0 {
				return nil, 0
			}
			v = Span{k + 1, k + 1 + e}
			j = v.End + 1
		default:
			v.Start = k
			for k < hi && !isHTMLSpace(src[k]) && !bytes.ContainsRune([]byte("\"'=<>`"), rune(src[k])) {
				k++
			}
			if k == v.Start {
				return nil, 0
			}
			v.End, j = k, k
		}
		if (string(name) == "name" || string(name) == "id") && v.Len() > 0 {
			a.Attrs = append(a.Attrs, AnchorAttr{
				Name: string(name), Value: string(v.Slice(src)),
				Full: Span{ns, j}, Inner: v,
			})
		}
	}
	if len(a.Attrs) == 0 {
		return nil, 0
	}
	a.Full = Span{i, j + 1}
	a.Inner = a.Attrs[0].Inner
	setPos(a, a.Full)
	return a, a.Full.End
}

func isHTMLSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
func isAttrStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == ':'
}

func isAttrChar(c byte) bool {
	return isAttrStart(c) || c >= '0' && c <= '9' || c == '.' || c == '-'
}
