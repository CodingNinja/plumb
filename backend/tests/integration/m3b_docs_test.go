package integration

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m3env"
)

// telltaleDocs is the number of Markdown documents (.md, .markdown, .mdx) of fixtures/entropy-small/telltale
// (BUILD_PROMPT §6 M3). The default snapshot also holds the Cursor rule .cursor/rules/architecture.mdc, which the
// agent-instructions adapter reads: telltaleDocs + 1 documents in all (decisions/m3b-24-file-kinds.md).
const telltaleDocs = 148

const cursorRule = ".cursor/rules/architecture.mdc"

// pageAll collects every row of a paged list.
func pageAll[T any](t *testing.T, what string, list func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var all []T
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := list(page)
		storetest.NoErr(t, err, what)
		all = append(all, rows...)
		if next == "" {
			return all
		}
		page.Cursor = next
	}
}

// TestM3bFixtureDocsIndexed: a cold pipeline with the built-in adapter registry (the default selector) puts every
// knowledge document of the telltale fixture in the default snapshot, each with its contents row, sections and
// anchors, and its links, mentions and front matter wherever the document has them.
func TestM3bFixtureDocsIndexed(t *testing.T) {
	t.Parallel() // minutes under -race: overlap the package's other tests (go test's 10 min limit)
	sb := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	e := m3env.Open(t, filepath.Join(sb, "telltale"), m3env.Options{ParseTimeout: parseTimeout})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")

	ix := e.Index(t)
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	docs, err := recindex.NewDocuments(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	contents, err := recindex.NewContents(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewContents")

	snaps := pageAll(t, "Snapshots", func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return ix.Snapshots(t.Context(), p) })
	var def *store.Snapshot
	for i := range snaps {
		if snaps[i].Default {
			def = &snaps[i]
		}
	}
	if def == nil {
		t.Fatal("no default snapshot")
	}
	sdocs := pageAll(t, "SnapshotDocuments", func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return docs.SnapshotDocuments(t.Context(), def.Key, p)
	})

	type mentionWant struct {
		path, kind, target, raw string
		seen                    bool
	}
	knownMentions := []*mentionWant{
		{path: "CLAUDE.md", kind: "path_mention", target: "src/legacy/auth.ts"},
		{path: "CLAUDE.md", kind: "command_mention", raw: "make build"},
		{path: "SETUP.md", kind: "command_mention", raw: "npm install"},
	}
	guideSeen := false
	indexed, markdownIndexed, withFrontmatter, withLinks, withMentions, headed := 0, 0, 0, 0, 0, 0
	ruleSeen := false
	adapters := map[string]int{}
	for _, d := range sdocs {
		path := d.Path.String()
		c, err := contents.Content(t.Context(), d.Content)
		storetest.NoErr(t, err, "Content "+path)
		sections := pageAll(t, "Sections", func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
			return contents.Sections(t.Context(), d.Content, p)
		})
		links := pageAll(t, "Links", func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
			return contents.Links(t.Context(), d.Content, p)
		})
		adapters[c.AdapterID]++
		ok := true
		if strings.TrimSpace(c.Title) == "" {
			t.Errorf("%s: no title", path)
			ok = false
		}
		if len(sections) < 1 {
			t.Errorf("%s: no sections", path)
			ok = false
		}
		hasHeading := false
		for _, s := range sections {
			if s.Level > 0 {
				hasHeading = true
				if s.Anchor == "" {
					t.Errorf("%s: section %q has no anchor", path, s.Heading)
					ok = false
				}
			}
		}
		if ok {
			indexed++
			if p := strings.ToLower(path); strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".markdown") || strings.HasSuffix(p, ".mdx") {
				markdownIndexed++
			}
		}
		if hasHeading {
			headed++
		}
		hasLink, hasMention := false, false
		for _, l := range links {
			if strings.HasSuffix(l.Kind, "_mention") {
				hasMention = true
			} else {
				hasLink = true
			}
		}
		if hasLink {
			withLinks++
		}
		if hasMention {
			withMentions++
		}
		if c.Frontmatter != "" {
			withFrontmatter++
		}
		if path == cursorRule {
			ruleSeen = true
			if c.Frontmatter == "" || c.AdapterID != "agent-instructions" {
				t.Errorf("%s: front matter %q, adapter %s; want front matter and agent-instructions", path, c.Frontmatter, c.AdapterID)
			}
		}
		for _, w := range knownMentions {
			if w.path != path {
				continue
			}
			for _, l := range links {
				if l.Kind == w.kind && (l.TargetPath == w.target || (w.target == "" && strings.TrimSpace(l.Raw) == w.raw)) {
					w.seen = true
				}
			}
		}
		if path == "docs/operator-guide.md" {
			guideSeen = true
			// A known link: it points at hardware-matrix.md, which was renamed (the brokenLinks scenario).
			n := 0
			for _, l := range links {
				if l.Kind == "inline" && strings.HasSuffix(l.TargetPath, "hardware-matrix.md") {
					n++
				}
			}
			if n != 1 {
				t.Errorf("operator-guide.md -> hardware-matrix.md link rows = %d, want 1", n)
			}
		}
	}
	t.Logf("docs indexed: %d/%d (plus %d other documents; adapters %v; %d with links, %d with mentions, %d with front matter, %d with headings)",
		markdownIndexed, telltaleDocs, indexed-markdownIndexed, adapters, withLinks, withMentions, withFrontmatter, headed)

	if !guideSeen {
		t.Error("docs/operator-guide.md was not among the indexed documents")
	}
	for _, w := range knownMentions {
		if !w.seen {
			t.Errorf("%s: no %s row for %q%q", w.path, w.kind, w.target, w.raw)
		}
	}
	if markdownIndexed != telltaleDocs || indexed != telltaleDocs+1 || !ruleSeen {
		t.Errorf("docs indexed: %d Markdown (want %d), %d in all (want %d), cursor rule present %v",
			markdownIndexed, telltaleDocs, indexed, telltaleDocs+1, ruleSeen)
	}
	if withLinks == 0 || withMentions == 0 || withFrontmatter == 0 || headed == 0 {
		t.Errorf("expected links, mentions, front matter and headings somewhere: %d %d %d %d", withLinks, withMentions, withFrontmatter, headed)
	}

	// The default snapshot's file rows carry the registry's classification.
	files := pageAll(t, "SnapshotFiles", func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return ix.SnapshotFiles(t.Context(), def.Key, p)
	})
	var knowledge, source, withAdapter int
	for i := range files {
		if files[i].Kind == store.FileKnowledge {
			knowledge++
		}
		if files[i].Kind == store.FileSource {
			source++
		}
		if files[i].Adapter != "" {
			withAdapter++
		}
	}
	if knowledge < telltaleDocs || source == 0 || withAdapter < knowledge+source {
		t.Errorf("file kinds: knowledge %d (want >= %d), source %d, with adapter %d", knowledge, telltaleDocs, source, withAdapter)
	}
}

// parseTimeout is the adapters' parse time in the M3b acceptance tests (the default is 500 ms per content, which
// a heavily loaded machine under -race can exceed and turn into partial_timeout rows).
const parseTimeout = 2 * time.Minute
