// Package render converts a parsed document (markdown/parse) into the reader's
// render tree, the plumb.v1 RenderPage that documents.render serves and
// PlumbRender draws (AM1 §7; APP_DESIGN §10.3; decisions/m6a-01-render-tree.md):
// blocks and inlines with source ranges in the ORIGINAL file bytes, anchors,
// links resolved by the caller, code tokens, mermaid and math sources, and the
// frontmatter properties.
//
// The tree is built from the one goldmark tree Parse already made; nothing is
// parsed twice and nothing is fetched. Disallowed HTML becomes html_raw (shown
// dimmed as source, never executed); a remote image carries remote_blocked
// unless the caller passes the remote_images consent. Only the indexed part
// of a partial parse is rendered.
//
// Build is pure and deterministic: the same parse, options and resolver give
// the same page, block ids included.
package render

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/gmext"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/markdown/ranges"
	"plumb.app/backend/internal/markdown/text"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/source/contract"
)

// RendererVersion is the version of this converter. Clients and caches key a
// render on it together with the content_oid; bump it whenever the output for
// the same bytes changes (block ids included).
const RendererVersion = "md-1"

// Schema limits the page must respect (RenderPage, RenderFrontmatter).
const (
	maxAnchors    = 5000
	maxProperties = 200
)

// Resolver says where a link, image, wikilink or mention points and whether it
// resolves (APP_DESIGN §10.5). It receives the parser's record of the link,
// with its range in the original bytes; it must not modify the record or
// fetch anything.
type Resolver func(*doc.Link) gen.LinkResolution

// Options are the inputs of Build besides the parsed document.
type Options struct {
	// DocUID and ContentOID identify the document and its content; they are
	// copied to the page.
	DocUID     string
	ContentOID string
	// Meta is the freshness of the index state the caller read.
	Meta gen.ResultMeta
	// Path is the document's repo-relative path, the base of relative links
	// (the same value parse.Options.Path had).
	Path string
	// Resolve resolves every link, image, wikilink and mention. Required.
	Resolve Resolver
	// RemoteImages is the repository's remote_images consent: without it a
	// remote image is marked remote_blocked.
	RemoteImages bool
	// Highlighter highlights code blocks of a known language; nil renders
	// every code block plain (no highlights).
	Highlighter contract.Highlighter
}

// ErrNoResolver means Options.Resolve was nil.
var ErrNoResolver = errors.New("render: no link resolver")

// Build converts parsed into the render tree of the whole document: every
// top-level block in one page (paging is the op's job), every anchor, and the
// frontmatter. It fails only when the context is done or the options are
// incomplete.
func Build(ctx context.Context, parsed *parse.Result, opts *Options) (*gen.RenderPage, error) {
	if opts == nil || opts.Resolve == nil {
		return nil, ErrNoResolver
	}
	if parsed == nil || parsed.Doc == nil || parsed.Tree == nil {
		return nil, errors.New("render: no parsed document")
	}
	c := newConv(ctx, parsed, opts)
	blocks, err := c.topLevel()
	if err != nil {
		return nil, err
	}
	c.fixFootnoteRefs()
	page := &gen.RenderPage{
		DocUID:          opts.DocUID,
		ContentOid:      opts.ContentOID,
		RendererVersion: RendererVersion,
		Frontmatter:     c.frontmatter(),
		Anchors:         c.anchors(),
		Blocks:          blocks,
		TotalBlocks:     int64(len(blocks)),
		Meta:            opts.Meta,
	}
	return page, nil
}

// conv holds the state of one Build.
type conv struct {
	ctx  context.Context
	opts *Options
	d    *doc.ParsedDocument
	tree *parse.Tree
	src  []byte // the text the tree was parsed from (normalised)
	rm   *ranges.Map
	om   *text.OffsetMap

	sections map[int]*doc.Section
	paths    map[int][]string

	// links indexes the parser's links and mentions by original byte range.
	links map[[2]int][]*doc.Link
	// prose lists the prose path mentions by original start byte.
	prose []*doc.Link
	// headingAnchors maps a heading's original start byte to its anchor.
	headingAnchors map[int]doc.Anchor
	// footLabels maps a goldmark footnote index to its label.
	footLabels map[int]string

	ids      map[string]int
	placed   []placed
	headIDs  map[int]string // heading original start byte -> block id
	footIDs  map[string]string
	footRefs []*gen.RenderFootnoteRef

	// clip, when above zero, drops inline text before this normalised
	// offset (the [!TYPE] marker of a callout).
	clip int
}

// placed is a block's id and original byte range, in pre-order, for mapping
// HTML anchors to the innermost block that holds them.
type placed struct {
	id         string
	start, end int
	depth      int
}

func newConv(ctx context.Context, p *parse.Result, opts *Options) *conv {
	c := &conv{
		ctx: ctx, opts: opts, d: p.Doc, tree: p.Tree,
		src: p.Tree.Source(), rm: p.Tree.Ranges(), om: p.Tree.Normalised().Map,
		sections:       make(map[int]*doc.Section, len(p.Doc.Sections)),
		paths:          map[int][]string{},
		links:          make(map[[2]int][]*doc.Link, len(p.Doc.Links)),
		headingAnchors: map[int]doc.Anchor{},
		footLabels:     map[int]string{},
		ids:            map[string]int{},
		headIDs:        map[int]string{},
		footIDs:        map[string]string{},
	}
	for i := range p.Doc.Sections {
		c.sections[p.Doc.Sections[i].Ordinal] = &p.Doc.Sections[i]
	}
	for i := range p.Doc.Links {
		l := &p.Doc.Links[i]
		k := [2]int{l.Range.StartByte, l.Range.EndByte}
		c.links[k] = append(c.links[k], l)
		if l.Kind == doc.LinkPathMention {
			c.prose = append(c.prose, l)
		}
	}
	slices.SortStableFunc(c.prose, func(a, b *doc.Link) int { return a.Range.Compare(b.Range) })
	for _, a := range p.Doc.Anchors {
		if a.Source == doc.AnchorHeading || a.Source == doc.AnchorCustomID {
			c.headingAnchors[a.Range.StartByte] = a
		}
	}
	return c
}

// rng converts the normalised span [start, end) to a SourceRange over the
// original bytes.
func (c *conv) rng(start, end int) gen.SourceRange {
	so, sl, sc := c.om.Position(start)
	eo, el, ec := c.om.Position(end)
	return gen.SourceRange{
		StartLine: int64(sl), StartColumn: int64(sc), EndLine: int64(el), EndColumn: int64(ec),
		StartOffset: int64(so), EndOffset: int64(eo),
	}
}

// entry is n's ranges: markdown/ranges for goldmark's nodes, the node's own
// spans for Plumb's extension nodes (markdown/gmext), which ranges does not
// map.
func (c *conv) entry(n ast.Node) (ranges.Entry, bool) {
	switch v := n.(type) {
	case *gmext.MathBlock:
		return ranges.Entry{Node: n, Full: ranges.Span(v.Full), Inner: ranges.Span(v.Inner)}, true
	case *gmext.MathInline:
		return ranges.Entry{Node: n, Full: ranges.Span(v.Full), Inner: ranges.Span(v.Inner)}, true
	case *gmext.WikiLink:
		return ranges.Entry{Node: n, Full: ranges.Span(v.Full), Inner: ranges.Span(v.Inner)}, true
	}
	return c.rm.Lookup(n)
}

func (c *conv) span(s ranges.Span) gen.SourceRange { return c.rng(s.Start, s.End) }

// sectionPath returns the headings of the sections enclosing the normalised
// offset pos, outermost first.
func (c *conv) sectionPath(pos int) []string {
	ord := c.tree.SectionAt(pos)
	if p, ok := c.paths[ord]; ok {
		return p
	}
	var rev []string
	for o, seen := ord, 0; o != doc.NoSection && seen <= len(c.sections); seen++ {
		s, ok := c.sections[o]
		if !ok {
			break
		}
		if s.Level > 0 {
			rev = append(rev, s.Heading)
		}
		o = s.Parent
	}
	slices.Reverse(rev)
	if rev == nil {
		rev = []string{}
	}
	c.paths[ord] = rev
	return rev
}

// mk returns a block of kind at the normalised span s, with its id, range and
// section path. Ids hash the parent id, the kind, the section path and the
// block's source, with an ordinal for identical siblings, so they are stable
// for the same content and survive edits to other blocks.
func (c *conv) mk(kind gen.RenderBlockKind, s ranges.Span, parentID string, depth int) gen.RenderBlock {
	path := c.sectionPath(s.Start)
	h := sha256.New()
	for _, part := range []string{parentID, string(kind), strings.Join(path, "\x1f")} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	h.Write(c.src[s.Start:s.End])
	id := "b" + hex.EncodeToString(h.Sum(nil)[:8])
	if n := c.ids[id]; n > 0 {
		c.ids[id] = n + 1
		id += "-" + strconv.Itoa(n)
	} else {
		c.ids[id] = 1
	}
	r := c.span(s)
	c.placed = append(c.placed, placed{id: id, start: int(r.StartOffset), end: int(r.EndOffset), depth: depth})
	return gen.RenderBlock{ID: id, Kind: kind, Range: r, SectionPath: path}
}

// topLevel converts the document's top-level blocks in source order. Goldmark
// moves footnote definitions to a list at the end; each one is placed where it
// was written.
func (c *conv) topLevel() ([]gen.RenderBlock, error) {
	root := c.tree.Root()
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if f, ok := n.(*east.Footnote); ok && entering {
			c.footLabels[f.Index] = string(f.Ref)
		}
		return ast.WalkContinue, nil
	})
	var nodes []ast.Node
	var notes []ast.Node
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		if fl, ok := n.(*east.FootnoteList); ok {
			for f := fl.FirstChild(); f != nil; f = f.NextSibling() {
				notes = append(notes, f)
			}
			continue
		}
		nodes = append(nodes, n)
	}
	out := []gen.RenderBlock{}
	add := func(bs []gen.RenderBlock) { out = append(out, bs...) }
	// Top-level blocks are converted one at a time so the context is
	// checked between them; details pairing needs the sibling list.
	for i := 0; i < len(nodes); {
		if err := c.ctx.Err(); err != nil {
			return nil, err
		}
		e, ok := c.entry(nodes[i])
		if ok && !c.tree.Indexed(e.Full.Start) {
			break
		}
		bs, next := c.blockAt(nodes, i, "", 0)
		add(bs)
		i = next
	}
	for _, f := range notes {
		if err := c.ctx.Err(); err != nil {
			return nil, err
		}
		if e, ok := c.rm.Lookup(f); ok && c.tree.Indexed(e.Full.Start) {
			bs, _ := c.blockAt([]ast.Node{f}, 0, "", 0)
			add(bs)
		}
	}
	slices.SortStableFunc(out, func(a, b gen.RenderBlock) int {
		return int(a.Range.StartOffset - b.Range.StartOffset)
	})
	return out, nil
}

// fixFootnoteRefs points every footnote reference at its definition block.
func (c *conv) fixFootnoteRefs() {
	for _, r := range c.footRefs {
		r.BlockID = c.footIDs[r.Label]
	}
}

// anchors lists every anchor of the document with the block it lands on: a
// heading's slug on the heading, an HTML name or id on the innermost block
// that holds the tag.
func (c *conv) anchors() []gen.RenderAnchor {
	out := []gen.RenderAnchor{}
	for _, a := range c.d.Anchors {
		if len(out) == maxAnchors {
			break
		}
		var id string
		src := gen.AnchorSourceHtml
		switch a.Source {
		case doc.AnchorHeading:
			id, src = c.headIDs[a.Range.StartByte], gen.AnchorSourceHeading
		case doc.AnchorCustomID:
			id, src = c.headIDs[a.Range.StartByte], gen.AnchorSourceCustom
		default:
			id = c.innermost(a.Range.StartByte, a.Range.EndByte)
		}
		if id == "" || a.Slug == "" {
			continue
		}
		out = append(out, gen.RenderAnchor{Slug: a.Slug, BlockID: id, Source: src})
	}
	return out
}

// innermost returns the id of the deepest block whose range holds the
// original byte range [start, end), or "".
func (c *conv) innermost(start, end int) string {
	id, depth := "", -1
	for _, p := range c.placed {
		if p.start <= start && end <= p.end && p.depth > depth {
			id, depth = p.id, p.depth
		}
	}
	return id
}
