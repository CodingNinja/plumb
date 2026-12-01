package parse

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/frontmatter"
	"plumb.app/backend/internal/markdown/ranges"
)

// FirstParagraphMax is the most characters (runes) kept of the first paragraph.
const FirstParagraphMax = 600

// pathSep joins a section's ancestors' headings and its own (APP_DESIGN §10.3).
const pathSep = " › "

// finish builds the sections from the top-level headings before the cut,
// assigns every record to its section, and fills d.
func (b *builder) finish(d *doc.ParsedDocument, t *Tree, typed *frontmatter.Typed, docPath string) {
	limit := t.limit
	content := slices.DeleteFunc(b.content, func(s ranges.Span) bool { return s.Start >= limit })
	slices.SortStableFunc(content, func(x, y ranges.Span) int { return cmp.Compare(x.Start, y.Start) })
	heads := slices.DeleteFunc(b.heads, func(h head) bool { return h.full.Start >= limit })

	d.Sections, t.sections = b.sections(content, heads, limit)
	byOrdinal := make(map[int]*doc.Section, len(d.Sections))
	for i := range d.Sections {
		byOrdinal[d.Sections[i].Ordinal] = &d.Sections[i]
	}

	d.Anchors = place(t, b.anchors, func(v *doc.Anchor, o int) { v.SectionOrdinal = o })
	d.CodeBlocks = place(t, b.codeBlocks, func(v *doc.CodeBlock, o int) { v.SectionOrdinal = o })
	d.Math = place(t, b.math, func(v *doc.Math, o int) { v.SectionOrdinal = o })
	d.Links = place(t, b.links, func(v *doc.Link, o int) { v.SectionOrdinal = o })
	d.TextBlocks = place(t, b.textBlocks, func(v *doc.TextBlock, o int) { v.SectionOrdinal = o })
	for _, tb := range d.TextBlocks {
		w := wordCount(tb.Text)
		d.WordCount += w
		if s := byOrdinal[tb.SectionOrdinal]; s != nil {
			s.WordCount += w
		}
	}
	for _, task := range b.tasks {
		if s := byOrdinal[t.SectionAt(task.pos)]; s != nil {
			s.Tasks.Total++
			if task.v {
				s.Tasks.Checked++
			}
		}
	}

	d.Title, d.TitleSource = title(typed, heads, docPath)
	d.FirstParagraph = firstParagraph(d.TextBlocks)
}

// place keeps the records before the cut, in document order, with their
// section ordinals set.
func place[T any](t *Tree, recs []at[T], set func(*T, int)) []T {
	slices.SortStableFunc(recs, func(x, y at[T]) int { return cmp.Compare(x.pos, y.pos) })
	out := make([]T, 0, len(recs))
	for _, r := range recs {
		if !t.Indexed(r.pos) {
			continue
		}
		set(&r.v, t.SectionAt(r.pos))
		out = append(out, r.v)
	}
	return out
}

// sections builds the preamble (when content precedes the first heading) and
// one section per top-level heading. A section's Range runs from its heading
// to the end of the last block before the next heading of the same or a
// higher level; its body (BodySHA256) is its own content only, up to the next
// heading of any level. It also returns where each section's own content
// starts (the preamble owns everything before the first heading).
func (b *builder) sections(content []ranges.Span, heads []head, limit int) ([]doc.Section, []sectionStart) {
	firstHead := limit
	if len(heads) > 0 {
		firstHead = heads[0].full.Start
	}
	var out []doc.Section
	var starts []sectionStart
	if len(content) > 0 && content[0].Start < firstHead {
		starts = append(starts, sectionStart{pos: 0, ordinal: 0})
		end := lastEnd(content, 0, firstHead, content[0].Start)
		out = append(out, doc.Section{
			Ordinal: 0, Parent: doc.NoSection, Level: 0,
			Range:      b.rng(ranges.Span{Start: content[0].Start, End: end}),
			BodySHA256: b.bodyHash(content[0].Start, end),
		})
	}
	type open struct {
		level   int
		ordinal int
		text    string
	}
	var stack []open
	for i, h := range heads {
		for len(stack) > 0 && stack[len(stack)-1].level >= h.level {
			stack = stack[:len(stack)-1]
		}
		parent := doc.NoSection
		names := make([]string, 0, len(stack)+1)
		for _, o := range stack {
			names = append(names, o.text)
		}
		names = append(names, h.text)
		if len(stack) > 0 {
			parent = stack[len(stack)-1].ordinal
		}
		ordinal := i + 1
		own, nested := limit, limit
		if i+1 < len(heads) {
			own = heads[i+1].full.Start
		}
		for _, n := range heads[i+1:] {
			if n.level <= h.level {
				nested = n.full.Start
				break
			}
		}
		ownEnd := lastEnd(content, h.full.Start, own, h.full.End)
		out = append(out, doc.Section{
			Ordinal: ordinal, Parent: parent, Level: h.level,
			Heading: h.text, Anchor: h.anchor, Path: strings.Join(names, pathSep),
			Range:        b.rng(ranges.Span{Start: h.full.Start, End: lastEnd(content, h.full.Start, nested, h.full.End)}),
			HeadingRange: b.rng(h.full),
			BodySHA256:   b.bodyHash(h.full.End, ownEnd),
		})
		starts = append(starts, sectionStart{pos: h.full.Start, ordinal: ordinal})
		stack = append(stack, open{level: h.level, ordinal: ordinal, text: h.text})
	}
	return out, starts
}

// lastEnd is the furthest end of the content spans starting in [from, to), or def.
func lastEnd(content []ranges.Span, from, to, def int) int {
	end := def
	for _, s := range content {
		if s.Start >= from && s.Start < to {
			end = max(end, s.End)
		}
	}
	return end
}

// bodyHash is the hex SHA-256 of the normalised text [start, end) without
// surrounding whitespace.
func (b *builder) bodyHash(start, end int) string {
	sum := sha256.Sum256(bytes.TrimSpace(b.src[start:max(start, end)]))
	return hex.EncodeToString(sum[:])
}

// wordCount counts the whitespace-separated tokens holding a letter or digit.
func wordCount(s string) int {
	n := 0
	for f := range strings.FieldsSeq(s) {
		if strings.IndexFunc(f, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			n++
		}
	}
	return n
}

// title picks the document title: the front matter's title, else the first
// top-level level-1 heading (ATX or setext), else the file's base name
// without its extension. With none of them (no path given) it is empty.
func title(typed *frontmatter.Typed, heads []head, docPath string) (string, doc.TitleSource) {
	if t := strings.TrimSpace(typed.Title); t != "" {
		return t, doc.TitleFromFrontmatter
	}
	for _, h := range heads {
		if h.level == 1 && h.text != "" {
			if h.setext {
				return h.text, doc.TitleFromSetext
			}
			return h.text, doc.TitleFromH1
		}
	}
	if docPath != "" {
		base := path.Base(docPath)
		if name := strings.TrimSuffix(base, path.Ext(base)); name != "" {
			return name, doc.TitleFromFilename
		}
		return base, doc.TitleFromFilename
	}
	return "", ""
}

// firstParagraph is the text of the first paragraph with prose in it (not
// only link text or code, so a row of badges is skipped), cut to
// FirstParagraphMax characters.
func firstParagraph(blocks []doc.TextBlock) string {
	for _, tb := range blocks {
		if tb.Kind != doc.TextParagraph || !hasProse(&tb) {
			continue
		}
		s := tb.Text
		if utf8.RuneCountInString(s) > FirstParagraphMax {
			cut, n := 0, 0
			for i := range s {
				if n == FirstParagraphMax {
					cut = i
					break
				}
				n++
			}
			s = strings.TrimRightFunc(s[:cut], unicode.IsSpace)
		}
		return s
	}
	return ""
}

func hasProse(tb *doc.TextBlock) bool {
	for _, sp := range tb.Spans {
		if sp.Kind == doc.SpanText && wordCount(tb.Text[sp.TextStart:sp.TextEnd]) > 0 {
			return true
		}
	}
	return false
}
