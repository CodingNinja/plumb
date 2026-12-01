// Package parse turns the bytes of one Markdown content into a
// doc.ParsedDocument (APP_DESIGN §10.3): it normalises the bytes (markdown/text),
// splits off the front matter (markdown/frontmatter), parses the body with
// Plumb's goldmark builder (markdown/gm) and reads the structure from the tree:
// sections, anchors, title, first paragraph, word and line counts, code blocks,
// math, task counts and the prose TextBlocks that the claim and directive
// passes read. It also lists the links and mentions (links.go, mentions.go,
// target.go: the pure destination normaliser).
//
// Every SourceRange refers to the ORIGINAL bytes: the ranges goldmark and
// markdown/ranges give over the normalised text go through the offset map.
//
// Parse is pure (no clock, no files) and deterministic: its result depends only
// on the bytes, the options and, when the caller's deadline fires, on how far
// it got. The work budget (Budget, decisions/m3a-07-parse-budget.md) decides
// where a too-large document stops being indexed, the same way on every
// machine; the context is the caller's 500 ms deadline and is checked between
// top-level blocks. Either way ParseStatus becomes partial_timeout and every
// section completed before the cut is kept. Parse starts no goroutines.
package parse

import (
	"context"
	"fmt"

	"github.com/yuin/goldmark/ast"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/frontmatter"
	"plumb.app/backend/internal/markdown/gm"
	"plumb.app/backend/internal/markdown/ranges"
	"plumb.app/backend/internal/markdown/text"
)

// Options are the inputs of a parse besides the bytes.
type Options struct {
	// Path is the document's repo-relative path. Its base name without the
	// extension is the title when neither the front matter nor an H1 gives one.
	Path string
	// Budget bounds the work; zero fields take DefaultBudget's values.
	Budget Budget
}

// Result is a parsed document and the tree it was read from.
type Result struct {
	Doc  *doc.ParsedDocument
	Tree *Tree
}

// Tree is the parsed syntax tree with what is needed to read more from it
// without parsing again (links and mentions, m3a-08; the render tree, m3a-23).
// It is read-only once Parse returns.
type Tree struct {
	src      []byte
	root     ast.Node
	rm       *ranges.Map
	norm     *text.Normalised
	limit    int
	sections []sectionStart
}

// sectionStart is where a section's own content starts in the normalised text.
type sectionStart struct {
	pos     int
	ordinal int
}

// Root returns the goldmark document node.
func (t *Tree) Root() ast.Node { return t.root }

// Source returns the text the tree was parsed from: the normalised UTF-8 text
// with the front matter blanked out (each byte but the newlines replaced by a
// space, so offsets do not move), cut short when the budget stopped the parse
// before the end. Segments in the tree index into it. Do not modify it.
func (t *Tree) Source() []byte { return t.src }

// Ranges returns the normalised-text spans of every node.
func (t *Tree) Ranges() *ranges.Map { return t.rm }

// Normalised returns the normalisation of the original bytes (encoding, line
// endings and the offset map back to the original bytes).
func (t *Tree) Normalised() *text.Normalised { return t.norm }

// Range converts a span of the normalised text into original-file bytes.
func (t *Tree) Range(s ranges.Span) doc.SourceRange { return t.norm.Map.Range(s.Start, s.End) }

// Indexed reports whether the normalised offset pos lies in the part of the
// document that was indexed (before the cut of a partial parse).
func (t *Tree) Indexed(pos int) bool { return pos < t.limit }

// SectionAt returns the ordinal of the section whose own content holds the
// normalised offset pos (the innermost one), or doc.NoSection when pos lies
// before the first section or beyond the indexed part.
func (t *Tree) SectionAt(pos int) int {
	if pos >= t.limit {
		return doc.NoSection
	}
	ord := doc.NoSection
	lo, hi := 0, len(t.sections)
	for lo < hi { // last section starting at or before pos
		mid := int(uint(lo+hi) >> 1)
		if t.sections[mid].pos <= pos {
			ord = t.sections[mid].ordinal
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return ord
}

// Parse parses src, the bytes of one content as they are stored. It returns an
// error only when an internal invariant fails (a tree that markdown/ranges
// cannot map); malformed Markdown or front matter never fails a parse.
func Parse(ctx context.Context, src []byte, opts Options) (*Result, error) {
	budget := opts.Budget.withDefaults()
	n := text.Normalise(src)
	d := &doc.ParsedDocument{
		Encoding:    n.Encoding,
		BOMLength:   n.BOMLength,
		LineEndings: n.LineEndings,
		ParseStatus: doc.ParseComplete,
		ByteSize:    len(src),
		LineCount:   lineCount(n.Text),
		Generated:   n.Sniff.Generated,
	}
	fm := frontmatter.Parse(n.Text, n.Map.Range)
	d.Frontmatter, d.FrontmatterError = fm.Frontmatter, fm.Error

	body := blankFrontmatter(n.Text, fm.Length)
	partial := false
	if cut := budget.cut(body, fm.Length); cut < len(body) {
		body, partial = body[:cut], true
	}
	if ctx.Err() != nil {
		body, partial = body[:fm.Length], true
	}
	root := gm.Parse(body)
	rm, err := ranges.Compute(body, root)
	if err != nil {
		return nil, fmt.Errorf("parse: map node ranges: %w", err)
	}

	b := newBuilder(body, rm, n, budget, opts.Path)
	limit, partial := b.walk(ctx, root, partial)
	if partial {
		d.ParseStatus = doc.ParsePartialTimeout
	}
	tree := &Tree{src: body, root: root, rm: rm, norm: n, limit: limit}
	b.finish(d, tree, &fm.Typed, opts.Path)
	return &Result{Doc: d, Tree: tree}, nil
}

// lineCount counts lines as a text editor shows them: a final line break does
// not start another line, and an empty file has none. The normalised text has
// the original's line structure (every LF, CRLF and lone CR became one LF).
func lineCount(t []byte) int {
	lines := 0
	for _, c := range t {
		if c == '\n' {
			lines++
		}
	}
	if len(t) > 0 && t[len(t)-1] != '\n' {
		lines++
	}
	return lines
}

// blankFrontmatter returns t with its first n bytes (the front matter block)
// turned into blank lines, so the Markdown parser sees no front matter and
// every offset still matches the normalised text. t itself is never modified.
func blankFrontmatter(t []byte, n int) []byte {
	if n == 0 {
		return t
	}
	out := make([]byte, len(t))
	copy(out, t)
	for i := range n {
		if out[i] != '\n' {
			out[i] = ' '
		}
	}
	return out
}
