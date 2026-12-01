package docs

import (
	"context"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// knowledgeFiles are the committed knowledge files of the default snapshot.
func (e *env) knowledgeFiles(key store.SnapshotKey) []ProvisionalFile {
	e.t.Helper()
	var out []ProvisionalFile
	for _, f := range pages(e.t, func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return e.repo.Reader.SnapshotFiles(e.t.Context(), key, p)
	}) {
		if f.Kind == store.FileKnowledge && f.Status == store.FileClean && !f.Content.IsZero() {
			out = append(out, ProvisionalFile{Path: f.Path, Content: f.Content})
		}
	}
	return out
}

// The first scan's provisional documents show every committed knowledge file before history is read, and the real
// documents replace them in place: the same paths in the same order at every step, p_ ids gone at the end, and the
// rows the documents pass leaves are exactly the rows a cold run without provisional documents leaves.
func TestProvisionalDocumentsAreReplacedInPlace(t *testing.T) { //nolint:paralleltest // sets batchRows
	g := m2env.NewGit(t)
	root := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	want := newEnv(t, g, root, m2env.NewIndexDB(t), m2env.NewID())
	want.run()
	def := want.defaultKey()
	wantDump := want.dump()

	e := newEnv(t, m2env.NewGit(t), root, m2env.NewIndexDB(t), m2env.NewID())
	key, ok, err := e.pass.ProvisionalKey(t.Context())
	storetest.NoErr(t, err, "ProvisionalKey")
	if !ok || key != def {
		t.Fatalf("ProvisionalKey = %v, %v; want the default snapshot %v on an empty index", key, ok, def)
	}
	files := e.knowledgeFiles(key)
	if len(files) < 20 {
		t.Fatalf("fixture has %d knowledge files", len(files))
	}
	half := len(files) / 2
	storetest.NoErr(t, e.pass.WriteProvisional(t.Context(), key, files[:half]), "WriteProvisional")
	storetest.NoErr(t, e.pass.WriteProvisional(t.Context(), key, files), "WriteProvisional (cumulative)")
	rows := e.dump().Snapshots[key.ViewID()]
	if len(rows) != len(files) {
		t.Fatalf("%d provisional rows, want %d", len(rows), len(files))
	}
	var paths []string
	for i := range rows {
		if rows[i].Doc.Kind() != core.DocProvisional {
			t.Fatalf("%s is %s, want a p_ document", rows[i].Path, rows[i].Doc)
		}
		paths = append(paths, rows[i].Path.String())
	}
	if _, ok, _ := e.pass.ProvisionalKey(t.Context()); ok {
		t.Fatal("ProvisionalKey offers a second provisional stage on an index that holds documents")
	}

	// Run with batches of 5 rows (the first batch, then doubling): at every publish point the list holds the same
	// paths in the same order, whatever mix of real and provisional documents it shows.
	old := batchRows
	batchRows = 5
	t.Cleanup(func() { batchRows = old })
	batches := 0
	err = e.pass.RunBatched(t.Context(), func(context.Context, int) error {
		batches++
		got := e.dump().Snapshots[key.ViewID()]
		if len(got) != len(paths) {
			t.Fatalf("batch %d: the list shows %d rows, want %d", batches, len(got), len(paths))
		}
		real := 0
		for i := range got {
			if got[i].Path.String() != paths[i] {
				t.Fatalf("batch %d: row %d is %s, want %s: rows moved under the pointer", batches, i, got[i].Path, paths[i])
			}
			if got[i].Doc.Kind() == core.DocCommitted {
				real++
			}
		}
		if real == 0 || real == len(got) {
			t.Fatalf("batch %d: %d of %d rows are real documents, want some but not all", batches, real, len(got))
		}
		return nil
	})
	storetest.NoErr(t, err, "RunBatched")
	if batches < 2 {
		t.Fatalf("%d batches published, want the doubling batches (5, 10, ...)", batches)
	}
	sameDump(t, "after the swap", e.dump(), wantDump)
}
