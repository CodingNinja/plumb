package integration

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/expect"
)

// TestM3bNestedRepoNotIndexed: the walk stops at a nested .git (a directory or a file): nothing under the nested
// repositories is a snapshot file or a document, and the two outer documents are indexed once (§10.2, §10.17).
func TestM3bNestedRepoNotIndexed(t *testing.T) {
	e := coldEnv(t, "edge", "nestedRepo")
	ex := expect.Load(t, "edge")
	outer := 0
	for _, c := range ex.Counts(expect.Match{Scenario: "nestedRepo", Repo: "nestedRepo"}) {
		if c.Metric == "docs" {
			outer = c.Value
		}
	}
	if outer != 2 {
		t.Fatalf("expected outer docs = %d, want 2", outer)
	}
	var nested []string
	for _, d := range ex.Docs(expect.Match{Scenario: "nestedRepo", Repo: "nestedRepo"}) {
		nested = append(nested, d.Path)
	}
	if len(nested) != 2 {
		t.Fatalf("expected nested repos = %v", nested)
	}

	key := defaultKey(t, e)
	files := pageAll(t, "SnapshotFiles", func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return e.Index(t).SnapshotFiles(t.Context(), key, p)
	})
	for _, f := range files {
		for _, n := range nested {
			if strings.HasPrefix(f.Path.String(), n+"/") || f.Path.String() == n {
				t.Errorf("snapshot file %s is inside nested repository %s", f.Path, n)
			}
		}
	}
	docs := snapshotDocs(t, e, key)
	for p := range docs {
		for _, n := range nested {
			if strings.HasPrefix(p, n+"/") {
				t.Errorf("document %s is inside nested repository %s", p, n)
			}
		}
	}
	if len(docs) != outer {
		t.Errorf("%d documents, want %d", len(docs), outer)
	}
}
