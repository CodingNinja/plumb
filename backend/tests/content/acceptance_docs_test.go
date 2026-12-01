package content_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/markdown/render"
	gen "plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/testsupport/fixtree"
)

// telltaleDocs is the number of Markdown docs of fixtures/entropy-small/telltale
// (BUILD_PROMPT §6 M3 acceptance: "all 148 Markdown docs parse").
const telltaleDocs = 148

// markdownDocs returns the extracted Markdown files, whichever adapter read them
// (markdown, adr or agent-instructions).
func markdownDocs(xs []*extracted) []*extracted {
	var out []*extracted
	for _, x := range xs {
		if isMarkdownPath(x.Path) {
			out = append(out, x)
		}
	}
	return out
}

// TestAcceptanceFixtureDocs: every Markdown doc of telltale goes through the
// built-in registry and comes out with its sections, anchors, links, mentions
// and front matter.
func TestAcceptanceFixtureDocs(t *testing.T) {
	r := builtinRegistry(t)
	tree := fixtree.Open(t, "small", "telltale")
	all := extractTree(t, r, tree)
	docs := markdownDocs(all)

	parsed := 0
	var sections, anchors, links, mentions, withFrontmatter int
	for _, d := range docs {
		c := d.Output.Content
		size := len(d.Bytes)
		switch {
		case c.ParseStatus != doc.ParseComplete:
			t.Errorf("%s: parse status %s", d.Path, c.ParseStatus)
			continue
		case c.ByteSize != size:
			t.Errorf("%s: byte size %d, file has %d", d.Path, c.ByteSize, size)
			continue
		case strings.TrimSpace(c.Title) == "" || c.TitleSource.Validate() != nil:
			t.Errorf("%s: title %q source %q", d.Path, c.Title, c.TitleSource)
			continue
		case len(d.Output.Sections) == 0:
			t.Errorf("%s: no sections", d.Path)
			continue
		}
		ok := true
		for _, s := range d.Output.Sections {
			if err := s.Range.Validate(size); err != nil {
				t.Errorf("%s: section %q range: %v", d.Path, s.Heading, err)
				ok = false
			}
			if s.Heading != "" && s.Anchor == "" {
				t.Errorf("%s: heading %q has no anchor", d.Path, s.Heading)
				ok = false
			}
			if s.Anchor != "" {
				anchors++
			}
		}
		for _, l := range d.Output.Links {
			if err := l.Range.Validate(size); err != nil {
				t.Errorf("%s: link %q range: %v", d.Path, l.Raw, err)
				ok = false
			}
			if l.Kind.IsMention() {
				mentions++
			} else {
				links++
			}
		}
		if !ok {
			continue
		}
		sections += len(d.Output.Sections)
		parsed++
	}
	// Front matter: telltale has it only in its Cursor rule (.mdc), which the
	// agent-instructions adapter reads with the Markdown parser.
	for _, x := range all {
		if x.Output.Content.Frontmatter != nil {
			withFrontmatter++
		}
	}
	t.Logf("docs parsed: %d/%d", parsed, telltaleDocs)
	if len(docs) != telltaleDocs || parsed != telltaleDocs {
		t.Errorf("parsed %d of %d Markdown docs, want %d of %d", parsed, len(docs), telltaleDocs, telltaleDocs)
	}
	for name, n := range map[string]int{"sections": sections, "anchors": anchors, "links": links, "mentions": mentions, "docs with front matter": withFrontmatter} {
		if n == 0 {
			t.Errorf("no %s extracted from telltale", name)
		}
	}
}

// anchorSet returns the anchors of the Markdown file at p, from the parser, or
// nil when p is not a Markdown file of the tree.
func anchorSet(t testing.TB, tree *fixtree.Tree, files []core.RepoPath, cache map[string][]string, p string) ([]string, bool) {
	t.Helper()
	if got, ok := cache[p]; ok {
		return got, got != nil
	}
	rp, err := core.ParseRepoPath(p)
	if err != nil || !isMarkdownPath(rp) || !slices.Contains(files, rp) {
		cache[p] = nil
		return nil, false
	}
	res, err := parse.Parse(t.Context(), tree.ReadFile(t, rp), parse.Options{Path: p})
	if err != nil {
		t.Fatalf("parse %s: %v", p, err)
	}
	slugs := []string{}
	for _, a := range res.Doc.Anchors {
		slugs = append(slugs, a.Slug)
	}
	slices.Sort(slugs)
	cache[p] = slugs
	return slugs, true
}

// closest returns the candidate nearest to want by edit distance (the first of
// equals in sorted order), or "".
func closest(want string, candidates []string) string {
	best, bestD := "", -1
	for _, c := range candidates {
		if d := editDistance(want, c); bestD < 0 || d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// TestAcceptanceAnchorParity: every intra-repo anchor link of telltale
// resolves to an anchor of its target (the parser's GitHub-style slug of a
// heading, a {#custom-id} or an HTML id) except exactly the integrity.broken_anchor
// targets of the expectations, each with its expected suggestion.
func TestAcceptanceAnchorParity(t *testing.T) {
	r := builtinRegistry(t)
	tree := fixtree.Open(t, "small", "telltale")
	files := tree.Files(t)
	exp := loadExpectations(t, "small")

	type target struct{ From, Target, Suggestion string }
	var want []target
	for _, e := range exp.Findings {
		if e.Rule != "integrity.broken_anchor@1" {
			continue
		}
		d := detail[struct {
			Target     string `json:"target"`
			Suggestion string `json:"suggestion"`
		}](t, e)
		want = append(want, target{e.Path, d.Target, d.Suggestion})
	}
	if len(want) == 0 {
		t.Fatal("expectations list no integrity.broken_anchor@1 finding")
	}

	cache := map[string][]string{}
	var got []target
	checked := 0
	for _, d := range markdownDocs(extractTree(t, r, tree)) {
		for _, l := range d.Output.Links {
			if l.IsExternal || l.TargetAnchor == "" || l.Kind.IsMention() || l.Kind == doc.LinkImport {
				continue
			}
			path := l.TargetPath
			if path == "" {
				path = d.Path.String()
			}
			slugs, ok := anchorSet(t, tree, files, cache, path)
			if !ok {
				continue // an anchor into a file that is not Markdown or not in the tree
			}
			checked++
			if slices.Contains(slugs, l.TargetAnchor) {
				continue
			}
			// The expectation quotes the destination as written; the suggestion keeps its file part.
			file, _, _ := strings.Cut(l.Destination, "#")
			got = append(got, target{d.Path.String(), l.Destination, file + "#" + closest(l.TargetAnchor, slugs)})
		}
	}
	t.Logf("anchor links checked: %d, unresolved: %d", checked, len(got))
	if checked == 0 {
		t.Fatal("no anchor links in telltale")
	}
	less := func(a, b target) int { return strings.Compare(a.From+"|"+a.Target, b.From+"|"+b.Target) }
	slices.SortFunc(got, less)
	slices.SortFunc(want, less)
	if !slices.Equal(got, want) {
		t.Errorf("unresolved anchor links:\n got %+v\nwant %+v", got, want)
	}
}

// TestAcceptanceAnchorParityResolves is the positive half of anchor parity:
// telltale has a single intra-repo anchor link and it is the broken one, so
// for every heading anchor of every telltale doc a synthetic link to it is
// parsed and must keep exactly that anchor and resolve against the target.
func TestAcceptanceAnchorParityResolves(t *testing.T) {
	tree := fixtree.Open(t, "small", "telltale")
	files := tree.Files(t)
	cache := map[string][]string{}
	checked := 0
	for _, p := range files {
		if !isMarkdownPath(p) {
			continue
		}
		slugs, ok := anchorSet(t, tree, files, cache, p.String())
		if !ok {
			continue
		}
		for _, slug := range slugs {
			if slug == "" || strings.ContainsAny(slug, " ()<>[]\\") {
				continue // not expressible as a plain link destination
			}
			src := []byte("[x](/" + p.String() + "#" + slug + ")\n")
			res, err := parse.Parse(t.Context(), src, parse.Options{Path: "synthetic.md"})
			if err != nil {
				t.Fatalf("parse synthetic link to %s#%s: %v", p, slug, err)
			}
			if len(res.Doc.Links) != 1 {
				t.Errorf("synthetic link to %s#%s: %d links parsed, want 1", p, slug, len(res.Doc.Links))
				continue
			}
			l := res.Doc.Links[0]
			checked++
			if l.TargetAnchor != slug {
				t.Errorf("link to %s#%s parsed with anchor %q", p, slug, l.TargetAnchor)
				continue
			}
			if !slices.Contains(slugs, l.TargetAnchor) {
				t.Errorf("link to %s#%s does not resolve against its target's anchors %v", p, slug, slugs)
			}
		}
	}
	t.Logf("synthetic anchor links resolved: %d", checked)
	if checked == 0 {
		t.Fatal("telltale has no heading anchors to link to")
	}
}

// TestAcceptanceRenderTree: every Markdown doc of telltale, and of the encoding
// edge fixtures, converts to a valid plumb.v1 render tree whose block ranges
// lie inside the original bytes.
func TestAcceptanceRenderTree(t *testing.T) {
	trees := []struct {
		profile, name string
		minDocs       int
	}{
		{"small", "telltale", telltaleDocs},
		{"edge", "encodings", 4},
		{"edge", "nonEnglish", 8},
	}
	rendered := 0
	for _, fx := range trees {
		tree := fixtree.Open(t, fx.profile, fx.name)
		n := 0
		for _, p := range tree.Files(t) {
			if !isMarkdownPath(p) {
				continue
			}
			src := tree.ReadFile(t, p)
			res, err := parse.Parse(t.Context(), src, parse.Options{Path: p.String()})
			if err != nil {
				t.Fatalf("%s/%s: parse: %v", fx.name, p, err)
			}
			page, err := render.Build(t.Context(), res, &render.Options{
				DocUID:     "doc:" + p.String(),
				ContentOID: core.HashBlob(core.HashSHA1, src).String(),
				Path:       p.String(),
				Meta:       gen.ResultMeta{SnapshotID: "snapshot", Generation: 1},
				Resolve: func(l *doc.Link) gen.LinkResolution {
					if l.IsExternal {
						return gen.LinkResolution{Status: gen.LinkStatusExternalUnchecked, URL: l.Destination}
					}
					return gen.LinkResolution{Status: gen.LinkStatusOk, Path: l.TargetPath}
				},
			})
			if err != nil {
				t.Errorf("%s/%s: render: %v", fx.name, p, err)
				continue
			}
			if err := page.Validate(); err != nil {
				t.Errorf("%s/%s: render tree is not valid plumb.v1: %v", fx.name, p, err)
				continue
			}
			if len(page.Blocks) == 0 || int(page.TotalBlocks) != len(page.Blocks) {
				t.Errorf("%s/%s: %d blocks of %d", fx.name, p, len(page.Blocks), page.TotalBlocks)
			}
			checkBlockRanges(t, fx.name+"/"+p.String(), page.Blocks, len(src))
			n++
			rendered++
		}
		if n < fx.minDocs {
			t.Errorf("%s: rendered %d docs, want at least %d", fx.name, n, fx.minDocs)
		}
	}
	t.Logf("render trees checked: %d", rendered)
}

// checkBlockRanges checks that every block range is ordered and inside the
// original size, that line and column are positive, and that top-level blocks
// do not run backwards.
func checkBlockRanges(t testing.TB, name string, blocks []gen.RenderBlock, size int) {
	t.Helper()
	prev := int64(0)
	for _, b := range blocks {
		r := b.Range
		switch {
		case r.StartOffset < 0 || r.EndOffset < r.StartOffset || r.EndOffset > int64(size):
			t.Errorf("%s: block %s %s range [%d,%d) outside the %d original bytes", name, b.ID, b.Kind, r.StartOffset, r.EndOffset, size)
		case r.StartLine < 1 || r.EndLine < r.StartLine || r.StartColumn < 1:
			t.Errorf("%s: block %s %s has line %d:%d to %d", name, b.ID, b.Kind, r.StartLine, r.StartColumn, r.EndLine)
		case r.StartOffset < prev:
			t.Errorf("%s: block %s starts at %d before the previous block's start %d", name, b.ID, r.StartOffset, prev)
		}
		prev = r.StartOffset
	}
}
