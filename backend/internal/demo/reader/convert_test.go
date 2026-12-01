package reader

import (
	"bytes"
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// docEnv loads the committed text of the reader-set document at path and the environment to convert it in.
func docEnv(t testing.TB, path string) (*world.Doc, []byte, *Env) {
	t.Helper()
	w := hosttest.World(t)
	for i := range w.Docs {
		d := &w.Docs[i]
		if d.Path == path && d.Source != "" {
			src, err := w.Source(d.ID)
			if err != nil {
				t.Fatal(err)
			}
			res := NewResolver(w, d.RepoID, codeFiles(), func(string) (map[string]bool, bool) { return nil, false })
			return d, src, &Env{DocUID: d.ID, DocPath: d.Path, Resolver: res}
		}
	}
	t.Fatalf("no reader-set document %s", path)
	return nil, nil, nil
}

func convertDoc(t testing.TB, path string) (*Tree, []byte, *Env) {
	t.Helper()
	_, src, env := docEnv(t, path)
	tree, err := Convert(src, env)
	if err != nil {
		t.Fatal(err)
	}
	return tree, src, env
}

var allBlockKinds = []gen.RenderBlockKind{
	gen.RenderBlockKindHeading, gen.RenderBlockKindParagraph, gen.RenderBlockKindBlockquote, gen.RenderBlockKindList, gen.RenderBlockKindCallout,
	gen.RenderBlockKindCode, gen.RenderBlockKindMermaid, gen.RenderBlockKindMath, gen.RenderBlockKindTable, gen.RenderBlockKindThematicBreak,
	gen.RenderBlockKindDetails, gen.RenderBlockKindHtmlRaw, gen.RenderBlockKindFootnoteDefinition,
}

var allInlineKinds = []gen.RenderInlineKind{
	gen.RenderInlineKindText, gen.RenderInlineKindEmphasis, gen.RenderInlineKindStrong, gen.RenderInlineKindStrikethrough, gen.RenderInlineKindCode,
	gen.RenderInlineKindLink, gen.RenderInlineKindImage, gen.RenderInlineKindWikilink, gen.RenderInlineKindMention, gen.RenderInlineKindFootnoteRef,
	gen.RenderInlineKindMath, gen.RenderInlineKindHtmlInline, gen.RenderInlineKindSoftBreak, gen.RenderInlineKindHardBreak, gen.RenderInlineKindHtmlRaw,
}

type kindSet struct {
	blocks  map[gen.RenderBlockKind]bool
	inlines map[gen.RenderInlineKind]bool
}

func kindsOf(blocks []gen.RenderBlock) kindSet {
	ks := kindSet{map[gen.RenderBlockKind]bool{}, map[gen.RenderInlineKind]bool{}}
	walkBlocks(blocks, func(b *gen.RenderBlock) {
		ks.blocks[b.Kind] = true
		for _, run := range blockInlines(b) {
			walkInlines(run, func(in *gen.RenderInline) { ks.inlines[in.Kind] = true })
		}
	})
	return ks
}

// TestReaderElementsYieldsEveryKind: READER_ELEMENTS.md is the fixture that shows every element the reader
// renders, so its tree must hold every block kind and every inline kind the schema has. The fixture belongs to the
// world (m6a-02) and has no plain block quote, thematic break, hard break, bare path token or unsafe inline tag,
// so for those five kinds a snippet converted in the same environment stands in until the fixture shows them.
func TestReaderElementsYieldsEveryKind(t *testing.T) {
	tree, _, env := convertDoc(t, "demo/READER_ELEMENTS.md")
	got := kindsOf(tree.Blocks)
	snippet := func(md string) kindSet {
		tr, err := Convert([]byte(md), env)
		if err != nil {
			t.Fatal(err)
		}
		return kindsOf(tr.Blocks)
	}
	// Kinds the fixture does not show yet (listed in handoffs/m6a-04.md under Needs); a snippet stands in for each.
	snippets := map[string]kindSet{
		"blockquote":     snippet("> A plain quotation.\n"),
		"thematic_break": snippet("Above\n\n---\n\nBelow\n"),
		"hard_break":     snippet("Line one  \nline two\n"),
		"mention":        snippet("See src/trim/README.md for the controller.\n"),
		"html_raw":       snippet("An unsafe <span>inline</span> tag.\n"),
	}
	for _, k := range allBlockKinds {
		if !got.blocks[k] && !snippets[string(k)].blocks[k] {
			t.Errorf("READER_ELEMENTS.md yields no %s block", k)
		}
	}
	for _, k := range allInlineKinds {
		if !got.inlines[k] && !snippets[string(k)].inlines[k] {
			t.Errorf("READER_ELEMENTS.md yields no %s inline", k)
		}
	}
}

func TestSlugger(t *testing.T) {
	sl := newSlugger()
	var got []string
	for _, h := range []string{"Setup", "Setup", "A & B: c_d-e", "Setup"} {
		got = append(got, sl.next(h))
	}
	if want := "setup,setup-1,a--b-c_d-e,setup-2"; strings.Join(got, ",") != want {
		t.Fatalf("slugs %v, want %s", got, want)
	}
}

// TestRangesSliceTheSource: the byte offsets of headings, code blocks and links cut the raw file back to the
// element, and every range is consistent with its line and column numbers and nests in its parent.
func TestRangesSliceTheSource(t *testing.T) {
	w := hosttest.World(t)
	for _, d := range readerSet(w) {
		if d.SourceOnly || d.Empty {
			continue
		}
		tree, src, _ := convertDoc(t, d.Path)
		li := newLineIndex(src)
		check := func(what string, r *gen.SourceRange) string {
			if r.StartOffset < 0 || r.EndOffset < r.StartOffset || int(r.EndOffset) > len(src) {
				t.Fatalf("%s %s: offsets %d..%d outside a file of %d bytes", d.Path, what, r.StartOffset, r.EndOffset, len(src))
			}
			if got := li.rng(int(r.StartOffset), int(r.EndOffset)); got != *r {
				t.Fatalf("%s %s: range %+v disagrees with its offsets (%+v)", d.Path, what, *r, got)
			}
			return string(src[r.StartOffset:r.EndOffset])
		}
		var nest func(parent *gen.SourceRange, bs []gen.RenderBlock)
		nest = func(parent *gen.SourceRange, bs []gen.RenderBlock) {
			for i := range bs {
				b := &bs[i]
				slice := check(string(b.Kind), &b.Range)
				if parent != nil && (b.Range.StartOffset < parent.StartOffset || b.Range.EndOffset > parent.EndOffset) {
					t.Errorf("%s: %s block %q lies outside its parent", d.Path, b.Kind, trunc(slice))
				}
				switch v := b.Data.(type) {
				case *gen.RenderHeading:
					if !strings.Contains(slice, "#") && !strings.ContainsAny(slice, "=-") {
						t.Errorf("%s: heading slice %q has no marker", d.Path, slice)
					}
					for _, in := range v.Inlines {
						if in.Kind == gen.RenderInlineKindText && !strings.Contains(slice, strings.TrimSpace(in.Data.(*gen.RenderText).Text)) {
							t.Errorf("%s: heading slice %q lacks its text %q", d.Path, slice, in.Data.(*gen.RenderText).Text)
						}
					}
				case *gen.RenderCode:
					if !strings.HasPrefix(slice, "```") && !strings.HasPrefix(slice, "~~~") && !strings.HasPrefix(slice, "    ") && !strings.HasPrefix(slice, "\t") {
						t.Errorf("%s: code slice %q does not start at its fence", d.Path, trunc(slice))
					}
					if v.Text != "" && !strings.Contains(slice, strings.TrimRight(v.Text, "\n")) {
						t.Errorf("%s: code slice does not contain the block text", d.Path)
					}
				}
				for _, run := range blockInlines(b) {
					walkInlines(run, func(in *gen.RenderInline) {
						s := check(string(in.Kind), &in.Range)
						switch v := in.Data.(type) {
						case *gen.RenderLink:
							bracketed := strings.HasPrefix(s, "[") && (strings.HasSuffix(s, ")") || strings.HasSuffix(s, "]"))
							autolink := strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">")
							if !bracketed && !autolink {
								t.Errorf("%s: link slice %q is not a link", d.Path, s)
							}
							if v.RawTarget != "" && !strings.Contains(s, strings.Trim(v.RawTarget, "<>")) && !strings.HasSuffix(s, "]") {
								t.Errorf("%s: link slice %q lacks its target %q", d.Path, s, v.RawTarget)
							}
						case *gen.RenderInlineCode:
							if !strings.HasPrefix(s, "`") || !strings.HasSuffix(s, "`") {
								t.Errorf("%s: inline code slice %q lacks its backticks", d.Path, s)
							}
						case *gen.RenderImage:
							if !strings.HasPrefix(s, "![") {
								t.Errorf("%s: image slice %q", d.Path, s)
							}
						}
					})
				}
				for _, kids := range blockChildren(b) {
					nest(&b.Range, kids)
				}
			}
		}
		nest(nil, tree.Blocks)
	}
}

func TestReaderElementsDetails(t *testing.T) {
	tree, _, _ := convertDoc(t, "demo/READER_ELEMENTS.md")
	var tables []*gen.RenderTable
	var code []*gen.RenderCode
	var callouts []*gen.RenderCallout
	walkBlocks(tree.Blocks, func(b *gen.RenderBlock) {
		switch v := b.Data.(type) {
		case *gen.RenderTable:
			tables = append(tables, v)
		case *gen.RenderCode:
			code = append(code, v)
		case *gen.RenderCallout:
			callouts = append(callouts, v)
		}
	})
	if len(tables) != 1 {
		t.Fatalf("%d tables, want 1", len(tables))
	}
	tb := tables[0]
	if len(tb.Alignments) != 5 || tb.Alignments[1] != gen.TableAlignmentCenter || tb.Alignments[2] != gen.TableAlignmentRight {
		t.Errorf("alignments %v", tb.Alignments)
	}
	numeric := []bool{}
	for _, c := range tb.Rows[0].Cells {
		numeric = append(numeric, c.Numeric)
	}
	if want := []bool{false, false, true, true, false}; !equalBools(numeric, want) {
		t.Errorf("numeric cells of row 1 = %v, want %v", numeric, want)
	}
	for _, c := range tb.Header {
		if c.Numeric {
			t.Error("a header cell is marked numeric")
		}
	}
	gh, ob := 0, 0
	for _, c := range callouts {
		if c.Source == gen.CalloutSourceGithub {
			gh++
		} else {
			ob++
		}
	}
	if len(callouts) != 4 || gh != 2 || ob != 2 {
		t.Errorf("callouts: %d github and %d obsidian, want 2 and 2", gh, ob)
	}
	if callouts[1].CalloutKind != gen.CalloutKindWarning || callouts[2].CalloutKind != gen.CalloutKindTip || callouts[3].CalloutKind != gen.CalloutKindOther || callouts[3].RawType != "question" {
		t.Errorf("callout kinds: %s %s %s", callouts[1].CalloutKind, callouts[2].CalloutKind, callouts[3].CalloutKind)
	}
	highlighted, plain := 0, 0
	for _, c := range code {
		if c.Highlights == nil {
			plain++
		} else {
			highlighted++
			last := int64(0)
			for _, h := range c.Highlights {
				if h.Start < last || h.End <= h.Start || int(h.End) > len(c.Text) || !h.Token.Known() {
					t.Fatalf("%s highlights are not ordered spans inside the text: %+v", c.Language, h)
				}
				last = h.End
			}
		}
	}
	if highlighted < 5 || plain < 1 {
		t.Errorf("%d highlighted and %d plain code blocks", highlighted, plain)
	}
	if code[0].Language != "swift" || !hasToken(code[0], gen.SyntaxTokenKeyword) || !hasToken(code[0], gen.SyntaxTokenNumber) {
		t.Errorf("the swift block has no keyword and number tokens: %+v", code[0].Highlights)
	}
	// a link to a file that exists and an image that is remote
	var links []*gen.RenderLink
	var images []*gen.RenderImage
	for _, h := range tree.Blocks {
		for _, run := range blockInlines(&h) {
			walkInlines(run, func(in *gen.RenderInline) {
				switch v := in.Data.(type) {
				case *gen.RenderLink:
					links = append(links, v)
				case *gen.RenderImage:
					images = append(images, v)
				}
			})
		}
	}
	if len(images) != 2 || images[0].RemoteBlocked || !images[1].RemoteBlocked || images[1].Resolution.Status != gen.LinkStatusExternalUnchecked {
		t.Errorf("images: %+v", images)
	}
	var autolinks int
	for _, l := range links {
		if l.Resolution.Status == gen.LinkStatusExternalUnchecked {
			autolinks++
		}
	}
	if autolinks != 1 {
		t.Errorf("%d external links, want the one autolink", autolinks)
	}
	anchors := map[string]gen.AnchorSource{}
	for _, a := range tree.Anchors {
		anchors[a.Slug] = a.Source
	}
	if anchors["headings-section"] != gen.AnchorSourceCustom || anchors["custom-id"] != gen.AnchorSourceCustom || anchors["lists"] != gen.AnchorSourceHeading {
		t.Errorf("anchors %v", anchors)
	}
	if tree.Frontmatter == nil || tree.Frontmatter.Error != nil || len(tree.Frontmatter.Properties) < 5 || tree.Frontmatter.Properties[0].Key != "title" {
		t.Errorf("frontmatter %+v", tree.Frontmatter)
	}
}

func hasToken(c *gen.RenderCode, k gen.SyntaxToken) bool {
	for _, h := range c.Highlights {
		if h.Token == k {
			return true
		}
	}
	return false
}

func equalBools(a, b []bool) bool {
	return len(a) == len(b) && bytes.Equal(boolBytes(a), boolBytes(b))
}

func boolBytes(a []bool) []byte {
	out := make([]byte, len(a))
	for i, v := range a {
		if v {
			out[i] = 1
		}
	}
	return out
}

func trunc(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}
