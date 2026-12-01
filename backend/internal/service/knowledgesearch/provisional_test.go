package knowledgesearch

import (
	"context"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/store"
)

// knowledge.search leaves out a first scan's provisional documents (b2-08) until the full extraction replaces their
// preview content, and keeps every other document, an untracked file's p_ document included.
func TestProvisionalDocumentsAreSkipped(t *testing.T) {
	oid := func(c string) core.ContentOID {
		o, err := core.ParseContentOID(strings.Repeat(c, 40))
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	preview, extracted, empty, missing := oid("a"), oid("b"), oid("c"), oid("d")
	contents := map[core.ContentOID]store.ContentRecord{
		preview:   {OID: preview, AdapterID: content.PreviewAdapter, ByteSize: 0},
		extracted: {OID: extracted, AdapterID: "markdown", ByteSize: 120},
		empty:     {OID: empty, AdapterID: "markdown", ByteSize: 0}, // a real, empty file
	}
	lookups := 0
	contentOf := func(_ context.Context, o core.ContentOID) (store.ContentRecord, error) {
		lookups++
		rec, ok := contents[o]
		if !ok {
			return store.ContentRecord{}, store.ErrNotFound
		}
		return rec, nil
	}
	path, err := core.ParseRepoPath("docs/a.md")
	if err != nil {
		t.Fatal(err)
	}
	p := core.ProvisionalDocUID("repo", path, time.Unix(0, 0))
	d := core.CommittedDocUID(strings.Repeat("e", 40), path)
	for _, c := range []struct {
		name string
		doc  core.DocUID
		oid  core.ContentOID
		want bool
	}{
		{"provisional preview", p, preview, true},
		{"p_ with its full extraction", p, extracted, false},
		{"p_ of an empty file", p, empty, false},
		{"p_ whose content is not stored", p, missing, false},
		{"d_ on a preview content", d, preview, false},
	} {
		got, err := provisional(t.Context(), contentOf, &store.SnapshotDocumentRecord{Doc: c.doc, Content: c.oid})
		if err != nil || got != c.want {
			t.Errorf("%s: provisional = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if lookups != 4 {
		t.Errorf("%d content lookups, want 4: a d_ document costs none", lookups)
	}
}
