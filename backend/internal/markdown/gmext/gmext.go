// Package gmext holds Plumb's own goldmark extensions (AM1 §4.2, APP_DESIGN
// §10.3): wikilinks, block and inline math, and capture of raw <a name|id>
// anchors. Each extension is a goldmark.Extender; markdown/gm registers them.
//
// Every node an extension creates carries its source range on the node itself
// (Full and, where it has content, Inner), as half-open byte offsets into the
// text that was parsed, which is the NORMALISED text (no BOM, LF endings).
// Ranges never include a final newline. Node Pos() is the start of Full, so
// markdown/ranges' sibling bounds stay right.
//
// None of the extensions ever fires inside code: code spans, fenced and
// indented code blocks and HTML blocks are consumed by goldmark before an
// extension sees their bytes, and the wikilink pass skips them explicitly.
package gmext

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/util"
)

// Span is a half-open byte range [Start, End) of the parsed text.
type Span struct{ Start, End int }

// Len is End-Start.
func (s Span) Len() int { return s.End - s.Start }

// Slice returns the bytes of src the span covers.
func (s Span) Slice(src []byte) []byte { return src[s.Start:s.End] }

// Priorities sit just before the goldmark parsers they must win against.
const (
	prioWikilinkTransform = 900
	prioAnchorTransform   = 910
	prioMathBlock         = 650 // before the fenced code block parser (700)
	prioMathInline        = 450
)

type extender struct {
	name   string
	extend func(m goldmark.Markdown)
}

func (e extender) Extend(m goldmark.Markdown) { e.extend(m) }

// Wikilinks parses [[Page]], [[Page#Heading]], [[Page|alias]] and
// [[Page#Heading|alias]] into WikiLink nodes.
var Wikilinks goldmark.Extender = extender{"wikilinks", func(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(wikilinkTransformer{}, prioWikilinkTransform)))
}}

// BlockMath parses $$ ... $$ blocks and ```math fences into MathBlock nodes.
var BlockMath goldmark.Extender = extender{"block math", func(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithBlockParsers(
		util.Prioritized(mathBlockParser{}, prioMathBlock)))
}}

// InlineMath parses conservative $...$ spans into MathInline nodes; the rule
// is in inlineMathParser.
var InlineMath goldmark.Extender = extender{"inline math", func(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(
		util.Prioritized(inlineMathParser{}, prioMathInline)))
}}

// Anchors captures <a name="..."> and <a id="..."> (raw HTML, inline or in an
// HTML block) as Anchor nodes, children of the RawHTML or HTMLBlock node that
// holds the tag. The HTML node itself is kept, so link extraction still sees it.
var Anchors goldmark.Extender = extender{"anchors", func(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(anchorTransformer{}, prioAnchorTransform)))
}}

// All is every extension in this package, in registration order.
func All() []goldmark.Extender {
	return []goldmark.Extender{Wikilinks, BlockMath, InlineMath, Anchors}
}

// setPos stamps n's Pos with the start of its Full span.
func setPos(n ast.Node, s Span) { n.SetPos(s.Start) }
