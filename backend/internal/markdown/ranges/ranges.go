// Package ranges maps every node of a goldmark tree (markdown/gm) to the byte
// ranges it covers in the NORMALISED UTF-8 text the tree was parsed from (V54,
// AM1 §10; APP_DESIGN §10.3: sections, anchors, links, code blocks and every
// render block carry a source range).
//
// Goldmark records only part of what is needed: text segments, the content
// lines of leaf blocks, and the start (Pos) of most nodes. Where it has no end,
// or its start is wrong (nested emphasis runs, extended autolinks), a post-pass
// reads the raw bytes around what goldmark did record. The table of node kind
// to source is decisions/m3a-02-range-strategy.md.
//
// Ranges here are offsets into the normalised text only. Converting them to
// original-file bytes (doc.SourceRange) is the offset map's job (m3a-03), so
// this package takes plain []byte and knows nothing of encodings or BOMs.
package ranges

import (
	"cmp"
	"errors"
	"slices"

	"github.com/yuin/goldmark/ast"
)

// Span is a half-open byte range [Start, End) of the normalised text. No span
// includes the newline that ends its last line.
type Span struct {
	Start int
	End   int
}

// Len is the number of bytes in s.
func (s Span) Len() int { return s.End - s.Start }

// Contains reports whether o lies inside s.
func (s Span) Contains(o Span) bool { return s.Start <= o.Start && o.End <= s.End }

// Kind names the construct an Entry covers.
type Kind string

// The kinds. Blocks first, then inlines.
const (
	KindHeading        Kind = "heading"         // ATX or setext
	KindParagraph      Kind = "paragraph"       // also goldmark's TextBlock (tight list item text)
	KindBlockquote     Kind = "blockquote"      //
	KindList           Kind = "list"            //
	KindListItem       Kind = "list_item"       //
	KindFencedCode     Kind = "fenced_code"     //
	KindIndentedCode   Kind = "indented_code"   //
	KindHTMLBlock      Kind = "html_block"      //
	KindThematicBreak  Kind = "thematic_break"  //
	KindLinkDefinition Kind = "link_definition" // [label]: destination "title"
	KindTable          Kind = "table"           //
	KindTableRow       Kind = "table_row"       // header row and body rows
	KindTableCell      Kind = "table_cell"      //
	KindFootnote       Kind = "footnote"        // [^label]: definition
	KindText           Kind = "text"            //
	KindCodeSpan       Kind = "code_span"       //
	KindEmphasis       Kind = "emphasis"        // level 1 and 2
	KindStrikethrough  Kind = "strikethrough"   //
	KindLink           Kind = "link"            // inline, full, collapsed and shortcut reference
	KindImage          Kind = "image"           //
	KindAutoLink       Kind = "autolink"        // <...> and GFM extended (www., http://, email)
	KindRawHTML        Kind = "raw_html"        //
	KindTaskCheckBox   Kind = "task_checkbox"   // [ ] or [x]
	KindFootnoteRef    Kind = "footnote_ref"    // [^label]
)

// Entry is the ranges of one node.
//
// Full is the whole construct, markers included (the "#" of a heading, the
// fences of a code block, the "[...](...)" of a link). Inner is its content:
// heading text, link text, image alt text, code span or code block body, the
// trimmed text of a table cell, the label of a link definition or footnote.
// For constructs without separate markers Inner equals Full. A block's Full
// starts at the first byte goldmark gives for it, which is after any
// indentation and container prefix ("> ", list marker) on its first line.
type Entry struct {
	Node  ast.Node
	Kind  Kind
	Full  Span
	Inner Span
	// Dest is the destination of a link, image, autolink or link definition,
	// without angle brackets. For a reference link it is the destination in
	// the matching definition, so it lies outside Full. HasDest is false when
	// there is none (an unresolved form, or not a link kind).
	Dest    Span
	HasDest bool
	// Info is the info string of a fenced code block; HasInfo is false when
	// the fence has none.
	Info    Span
	HasInfo bool
}

// Map holds the entries of one document.
type Map struct {
	entries []Entry
	index   map[ast.Node]int
	// unranged lists nodes of a ranged kind whose range could not be read.
	unranged []ast.Node
}

// ErrNotNormalised means the input still contains a carriage return: ranges
// work on normalised text (LF line endings only).
var ErrNotNormalised = errors.New("ranges: input is not normalised (contains CR)")

// ErrNoDocument means root was nil.
var ErrNoDocument = errors.New("ranges: no document node")

// Compute maps every node under root that has a place in src. root must be
// the tree goldmark parsed from exactly src. Nodes goldmark synthesises
// (the footnote list and its backlinks, padding cells of a short table row)
// have no source; padding cells get an empty span at the end of their row,
// the others no entry. A node of a ranged kind that the post-pass could not
// read safely also gets no entry, and its ancestors' spans are then built from
// the remaining children, so they may be short. Such nodes are listed by
// Map.Unranged: callers that need every range must treat a non-empty list as a
// partial parse.
func Compute(src []byte, root ast.Node) (*Map, error) {
	if root == nil {
		return nil, ErrNoDocument
	}
	if slices.Contains(src, '\r') {
		return nil, ErrNotNormalised
	}
	b := newBuilder(src, root)
	b.visit(root, 0, len(src))
	b.resolveReferences()
	slices.SortStableFunc(b.entries, func(x, y Entry) int {
		if c := cmp.Compare(x.Full.Start, y.Full.Start); c != 0 {
			return c
		}
		return cmp.Compare(y.Full.End, x.Full.End)
	})
	m := &Map{entries: b.entries, index: make(map[ast.Node]int, len(b.entries)), unranged: b.dropped}
	for i := range m.entries {
		m.index[m.entries[i].Node] = i
	}
	return m, nil
}

// Entries returns every entry ordered by start, and an enclosing entry before
// the ones it contains. The slice is shared; do not modify it.
func (m *Map) Entries() []Entry { return m.entries }

// Lookup returns n's entry.
func (m *Map) Lookup(n ast.Node) (Entry, bool) {
	i, ok := m.index[n]
	if !ok {
		return Entry{}, false
	}
	return m.entries[i], true
}

// Unranged returns the nodes of a ranged kind that have no entry because their
// range could not be read from the source. It is empty for a fully ranged
// document. The slice is shared; do not modify it.
func (m *Map) Unranged() []ast.Node { return m.unranged }
