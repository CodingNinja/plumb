package parse

import (
	"bufio"
	"bytes"
	"html"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	ghtml "github.com/yuin/goldmark/renderer/html"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/gmext"
)

// plainMode says what a block's inlines are reduced to.
type plainMode int

const (
	// prose is the reader's text: link and image text, code span content,
	// wikilink aliases (or targets), math as written.
	prose plainMode = iota
	// slugText is the slugger's input contract (markdown/slug): the text
	// GitHub renders, where wikilinks are not links and stay as written.
	slugText
)

// plain collects the plain text of one block and its spans back to the source.
type plain struct {
	b     *builder
	mode  plainMode
	text  []byte
	spans []doc.TextSpan
}

// plainText reduces the inline children of block to plain text.
func (b *builder) plainText(block ast.Node, mode plainMode) *plain {
	p := &plain{b: b, mode: mode}
	p.children(block, doc.SpanText)
	p.trim()
	return p
}

// trim drops the separators before the first span and after the last (a
// line break next to a tag or a checkbox): they have no source.
func (p *plain) trim() {
	if len(p.spans) == 0 {
		p.text = p.text[:0]
		return
	}
	p.text = p.text[:p.spans[len(p.spans)-1].TextEnd]
	lead := p.spans[0].TextStart
	if lead == 0 {
		return
	}
	p.text = p.text[lead:]
	for i := range p.spans {
		p.spans[i].TextStart -= lead
		p.spans[i].TextEnd -= lead
	}
}

func (p *plain) children(n ast.Node, kind doc.SpanKind) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		p.node(c, kind)
	}
}

func (p *plain) node(n ast.Node, kind doc.SpanKind) {
	src := p.b.src
	switch v := n.(type) {
	case *ast.Text:
		seg := v.Segment
		val := seg.Value(src)
		switch {
		case kind == doc.SpanCode:
			// A code span's line ending is a space (CommonMark 6.1).
			if trimmed, ok := bytes.CutSuffix(val, []byte("\n")); ok {
				p.add(trimmed, kind, seg.Start, seg.Start+len(trimmed))
				p.sep(" ")
				return
			}
		case !v.IsRaw():
			val = decode(val)
		}
		p.add(val, kind, seg.Start, seg.Stop)
		if v.SoftLineBreak() || v.HardLineBreak() {
			p.sep(" ")
		}
	case *ast.String:
		p.sep(string(v.Value))
	case *ast.CodeSpan:
		p.children(v, doc.SpanCode)
	case *ast.Image:
		// GitHub builds heading ids from rendered text, which has no img alt.
		if p.mode == prose {
			p.children(v, doc.SpanLink)
		}
	case *ast.Link:
		p.children(v, doc.SpanLink)
	case *ast.AutoLink:
		if e, ok := p.b.rm.Lookup(v); ok {
			p.add(v.Label(src), doc.SpanLink, e.Inner.Start, e.Inner.End)
		}
	case *gmext.WikiLink:
		s := v.Full
		if p.mode == prose {
			s = v.Inner
			if v.AliasSpan.Len() > 0 {
				s = v.AliasSpan
			}
		}
		p.add(s.Slice(src), doc.SpanLink, s.Start, s.End)
	case *gmext.MathInline:
		if p.mode == prose {
			kind = doc.SpanCode
		}
		p.add(v.Full.Slice(src), kind, v.Full.Start, v.Full.End)
	case *ast.RawHTML, *east.TaskCheckBox, *east.FootnoteLink, *gmext.Anchor:
		// Tags, checkboxes and footnote markers carry no text; the text
		// between tags is in the siblings.
	default:
		p.children(n, kind)
	}
}

// add appends text that came from the normalised bytes [start, end).
func (p *plain) add(t []byte, kind doc.SpanKind, start, end int) {
	if len(t) == 0 {
		return
	}
	at := len(p.text)
	p.text = append(p.text, t...)
	src := p.b.norm.Map.Range(start, end)
	if k := len(p.spans) - 1; k >= 0 {
		last := &p.spans[k]
		if last.Kind == kind && last.TextEnd == at && last.Source.EndByte == src.StartByte {
			last.TextEnd = len(p.text)
			last.Source.EndByte, last.Source.EndLine = src.EndByte, src.EndLine
			return
		}
	}
	p.spans = append(p.spans, doc.TextSpan{TextStart: at, TextEnd: len(p.text), Kind: kind, Source: src})
}

// sep appends text that has no source (a line break turned into a space).
func (p *plain) sep(s string) { p.text = append(p.text, s...) }

// decode resolves backslash escapes and entity references in a text segment,
// exactly as goldmark's HTML writer does, without the HTML escaping.
func decode(v []byte) []byte {
	if bytes.IndexByte(v, '\\') < 0 && bytes.IndexByte(v, '&') < 0 {
		return v
	}
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	ghtml.DefaultWriter.Write(w, v)
	_ = w.Flush() // a bytes.Buffer never fails a write
	return []byte(html.UnescapeString(buf.String()))
}
