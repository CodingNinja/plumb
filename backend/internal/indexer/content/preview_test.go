package content

import (
	"context"
	"testing"

	"plumb.app/backend/internal/store/storetest"
)

func TestPreviewTitleFollowsTheFullExtractionsRule(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text, path, title, source string
	}{
		{"h1", "# Hello world\n\nbody\n", "docs/a.md", "Hello world", "h1"},
		{"closing hashes", "# Hello ##\n", "a.md", "Hello", "h1"},
		{"front matter wins", "---\ntitle: \"From front matter\"\ntags: [a]\n---\n# Heading\n", "a.md", "From front matter", "frontmatter"},
		{"front matter without a title", "---\ntags: [a]\n---\n\n# Heading\n", "a.md", "Heading", "h1"},
		{"bom and crlf", "\xef\xbb\xbf# Windows\r\n\r\nbody\r\n", "a.md", "Windows", "h1"},
		{"setext", "Setext title\n============\n\nbody\n", "a.md", "Setext title", "setext"},
		{"a level 2 heading is not the title", "## Second\n\ntext\n", "notes/PLAN.md", "PLAN", "filename"},
		{"heading in a code fence is skipped", "```\n# not a title\n```\n\n# Real\n", "a.md", "Real", "h1"},
		{"nothing readable", "", "docs/empty.md", "empty", "filename"},
		{"plain text file", "just words\n", "docs/NOTES.txt", "NOTES", "filename"},
	} {
		title, source := PreviewTitle([]byte(c.text), c.path)
		if title != c.title || source != c.source {
			t.Errorf("%s: PreviewTitle = %q (%s), want %q (%s)", c.name, title, source, c.title, c.source)
		}
	}
}

// Preview stores a provisional row for each knowledge file it reads, hands the batch on, never overwrites a stored
// content, and the full extraction that follows replaces the provisional row in place.
func TestPreviewWritesProvisionalRowsThatTheFullExtractionReplaces(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	var got []Preview
	n, err := e.pass.Preview(t.Context(), key, func(_ context.Context, b []Preview) error { got = append(got, b...); return nil })
	storetest.NoErr(t, err, "Preview")
	if n == 0 || n != len(got) {
		t.Fatalf("Preview = %d, handed on %d", n, len(got))
	}
	for i := range got {
		rec, err := e.contents.Content(t.Context(), got[i].Content)
		storetest.NoErr(t, err, "Content")
		if rec.AdapterID != PreviewAdapter || rec.Title != got[i].Title || got[i].Title == "" {
			t.Fatalf("%s: stored %q by %s, previewed %q", got[i].Path, rec.Title, rec.AdapterID, got[i].Title)
		}
		if rec.ByteSize != 0 {
			t.Fatalf("%s: provisional byte size %d: the search projection would index a truncated read", got[i].Path, rec.ByteSize)
		}
	}
	// A second preview finds the contents stored and leaves them alone.
	before := e.sel.main.calls.Load()
	if _, err := e.pass.Preview(t.Context(), key, nil); err != nil {
		t.Fatal(err)
	}
	// The full extraction takes the provisional rows over.
	res := e.ingest(key)
	if res.Extracted == 0 || e.sel.main.calls.Load() == before {
		t.Fatalf("the full extraction found the provisional rows current: %+v", res)
	}
	for i := range got {
		rec, err := e.contents.Content(t.Context(), got[i].Content)
		storetest.NoErr(t, err, "Content")
		if rec.AdapterID == PreviewAdapter {
			t.Fatalf("%s: still provisional after the full extraction", got[i].Path)
		}
	}
}
