package derive

import (
	"testing"

	"plumb.app/backend/internal/core"

	"plumb.app/backend/internal/store"
)

// The index stores front matter as {format, range, fields}; intent, authority and lifecycle must read it (m89-09 e).
const storedFM = `{"format":"yaml","range":{},"fields":[{"key":"type","value":{"kind":"string","text":"adr"},"line":2},` +
	`{"key":"status","value":{"kind":"string","text":" accepted "},"line":3},` +
	`{"key":"supersedes","value":{"kind":"list","items":[{"kind":"string","text":"docs/old.md"}]},"line":4}]}`

func TestM89FrontmatterReachesEngines(t *testing.T) {
	in, err := intentInput(&store.SnapshotDocumentRecord{}, &store.ContentRecord{Frontmatter: storedFM})
	if err != nil || in.Frontmatter["type"] != "adr" {
		t.Fatalf("intent frontmatter: %v %v", in.Frontmatter, err)
	}
	if got := frontmatterStatus(storedFM); got != "accepted" {
		t.Fatalf("authority status %q", got)
	}
	b := &lifecycleBuild{fm: map[core.ContentOID]map[string]any{}}
	fm := b.frontmatter(&store.ContentRecord{Frontmatter: storedFM})
	if l, ok := fm["supersedes"].([]any); !ok || len(l) != 1 || l[0] != "docs/old.md" {
		t.Fatalf("lifecycle supersedes %#v", fm["supersedes"])
	}
}
