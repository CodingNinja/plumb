// Package gm builds the one goldmark configuration Plumb parses Markdown with
// (AM1 §4.2): CommonMark plus the GitHub extensions (tables, task lists,
// strikethrough, extended autolinks), footnotes, and heading attributes so a
// trailing {#custom-id} on a heading is read as its id.
//
// Goldmark's automatic heading ids are left off on purpose: Plumb computes
// GitHub-compatible slugs itself (APP_DESIGN §10.3, markdown/slug), and a
// second, different slug from the parser would only be a trap. Typographer and
// other text-rewriting extensions are left off too, so every text node stays a
// slice of the source and markdown/ranges can locate it.
//
// Parse reads the NORMALISED UTF-8 text (no BOM, LF line endings). It never
// modifies src, and the returned tree's segments index into src.
package gm

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"plumb.app/backend/internal/markdown/gmext"
)

// New returns a goldmark instance with Plumb's extensions and parser options.
// Instances are safe for concurrent use by several goroutines.
//
// With no options every Plumb extension (markdown/gmext) is on; pass the
// Without options to leave one out.
func New(opts ...Option) goldmark.Markdown {
	c := config{wikilinks: true, blockMath: true, inlineMath: true, anchors: true}
	for _, o := range opts {
		o(&c)
	}
	exts := []goldmark.Extender{extension.GFM, extension.Footnote}
	if c.wikilinks {
		exts = append(exts, gmext.Wikilinks)
	}
	if c.blockMath {
		exts = append(exts, gmext.BlockMath)
	}
	if c.inlineMath {
		exts = append(exts, gmext.InlineMath)
	}
	if c.anchors {
		exts = append(exts, gmext.Anchors)
	}
	return goldmark.New(
		goldmark.WithExtensions(exts...),
		goldmark.WithParserOptions(parser.WithHeadingAttribute()),
	)
}

type config struct{ wikilinks, blockMath, inlineMath, anchors bool }

// An Option changes which of Plumb's own extensions New enables.
type Option func(*config)

// WithWikilinks turns [[Page]] wikilinks on or off.
func WithWikilinks(on bool) Option { return func(c *config) { c.wikilinks = on } }

// WithBlockMath turns "$$" blocks and ```math fences on or off.
func WithBlockMath(on bool) Option { return func(c *config) { c.blockMath = on } }

// WithInlineMath turns conservative inline $...$ math on or off.
func WithInlineMath(on bool) Option { return func(c *config) { c.inlineMath = on } }

// WithAnchors turns capture of <a name|id> anchors on or off.
func WithAnchors(on bool) Option { return func(c *config) { c.anchors = on } }

var shared = New()

// Parse parses src with the shared instance and returns the document node.
func Parse(src []byte) ast.Node {
	return shared.Parser().Parse(text.NewReader(src))
}
