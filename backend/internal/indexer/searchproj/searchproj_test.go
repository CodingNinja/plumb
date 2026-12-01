package searchproj_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/searchproj"
	"plumb.app/backend/internal/store"
)

// fakeIndex records projections; it stands in for the store (the real one is exercised by the knowledgesearch tests).
type fakeIndex struct {
	mu        sync.Mutex
	projected map[core.ContentOID]bool
	writes    atomic.Int64
	texts     map[core.ContentOID]store.SectionTexts
}

func (f *fakeIndex) Projected(_ context.Context, oids []core.ContentOID) (map[core.ContentOID]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[core.ContentOID]bool{}
	for _, o := range oids {
		if f.projected[o] {
			out[o] = true
		}
	}
	return out, nil
}

func (f *fakeIndex) ProjectContent(_ context.Context, t store.SectionTexts) error {
	f.writes.Add(1)
	time.Sleep(time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projected[t.OID] = true
	f.texts[t.OID] = t
	return nil
}

func (f *fakeIndex) Search(context.Context, store.SearchQuery) ([]store.SearchHit, error) {
	return nil, nil
}

// Names returns the names of the projected contents among oids (the title; the projector never reads them).
func (f *fakeIndex) Names(_ context.Context, oids []core.ContentOID) ([]store.ContentNames, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.ContentNames
	for _, o := range oids {
		if f.projected[o] {
			out = append(out, store.ContentNames{OID: o})
		}
	}
	return out, nil
}

func (f *fakeIndex) Rebuild(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projected = map[core.ContentOID]bool{}
	return nil
}

// fakeContents serves the content and section rows of the documents; the embedded nil interface panics on any
// other call, which would be a bug in the projector.
type fakeContents struct {
	store.ContentReader
	recs map[core.ContentOID]store.ContentRecord
	secs map[core.ContentOID][]store.SectionRecord
}

func (f *fakeContents) Content(_ context.Context, oid core.ContentOID) (store.ContentRecord, error) {
	r, ok := f.recs[oid]
	if !ok {
		return store.ContentRecord{}, store.ErrNotFound
	}
	return r, nil
}

func (f *fakeContents) Sections(_ context.Context, oid core.ContentOID, _ store.Page) ([]store.SectionRecord, store.Cursor, error) {
	return f.secs[oid], "", nil
}

type fakeBlobs map[core.ContentOID][]byte

func (b fakeBlobs) Read(_ context.Context, d searchproj.Doc) ([]byte, bool, error) {
	data, ok := b[d.Content]
	return data, ok, nil
}

type world struct {
	docs []searchproj.Doc
	deps *searchproj.Deps
	idx  *fakeIndex
}

func newWorld(t *testing.T, n int) *world {
	t.Helper()
	w := &world{idx: &fakeIndex{projected: map[core.ContentOID]bool{}, texts: map[core.ContentOID]store.SectionTexts{}}}
	cr := &fakeContents{recs: map[core.ContentOID]store.ContentRecord{}, secs: map[core.ContentOID][]store.SectionRecord{}}
	blobs := fakeBlobs{}
	for i := range n {
		data := []byte(fmt.Sprintf("# Title %d\n\nbody of %d\n\n## Part\n\npart text %d\n", i, i, i))
		oid := core.HashBlob(core.HashSHA1, data)
		path, err := core.ParseRepoPath(fmt.Sprintf("docs/d%03d.md", i))
		if err != nil {
			t.Fatal(err)
		}
		cut := len(fmt.Sprintf("# Title %d\n\nbody of %d\n\n", i, i))
		cr.recs[oid] = store.ContentRecord{OID: oid, ByteSize: len(data), Title: fmt.Sprintf("Title %d", i)}
		cr.secs[oid] = []store.SectionRecord{
			{Ordinal: 0, Level: 1, Heading: fmt.Sprintf("Title %d", i), StartByte: 0, EndByte: cut},
			{Ordinal: 1, Level: 2, Heading: "Part", StartByte: cut, EndByte: len(data)},
		}
		blobs[oid] = data
		w.docs = append(w.docs, searchproj.Doc{Path: path, Content: oid})
	}
	w.deps = &searchproj.Deps{Key: t.Name(), Index: w.idx, Contents: cr, Blobs: blobs, Clock: clock.System{}}
	return w
}

func TestCatchUpIsBoundedAndResumes(t *testing.T) {
	w := newWorld(t, searchproj.MaxContents+50)
	p, err := searchproj.CatchUp(t.Context(), w.deps, w.docs)
	if err != nil {
		t.Fatal(err)
	}
	if p.Projected != searchproj.MaxContents || p.Remaining != 50 {
		t.Fatalf("first call = %+v, want %d projected and 50 remaining", p, searchproj.MaxContents)
	}
	p, err = searchproj.CatchUp(t.Context(), w.deps, w.docs)
	if err != nil {
		t.Fatal(err)
	}
	if p.Projected != 50 || p.Remaining != 0 {
		t.Fatalf("second call = %+v, want 50 projected and none remaining", p)
	}
	if n := w.idx.writes.Load(); n != int64(len(w.docs)) {
		t.Fatalf("%d writes for %d contents", n, len(w.docs))
	}
}

func TestSectionBodiesAreCutByByteRange(t *testing.T) {
	w := newWorld(t, 1)
	if _, err := searchproj.CatchUp(t.Context(), w.deps, w.docs); err != nil {
		t.Fatal(err)
	}
	got := w.idx.texts[w.docs[0].Content]
	if got.Path != "docs/d000.md" || got.Title != "Title 0" || len(got.Sections) != 2 {
		t.Fatalf("projected %+v", got)
	}
	if got.Sections[0].Heading != "Title 0" || got.Sections[0].Body != "\nbody of 0\n\n" {
		t.Fatalf("section 0 = %+v", got.Sections[0])
	}
	if got.Sections[1].Heading != "Part" || got.Sections[1].Body != "\npart text 0\n" {
		t.Fatalf("section 1 = %+v", got.Sections[1])
	}
}

func TestConcurrentCatchUpProjectsEachContentOnce(t *testing.T) {
	w := newWorld(t, 60)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := searchproj.CatchUp(t.Context(), w.deps, w.docs); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := w.idx.writes.Load(); n != 60 {
		t.Fatalf("%d writes for 60 contents: the single flight let a content be projected twice", n)
	}
}

func TestSkippedContentsAreCounted(t *testing.T) {
	w := newWorld(t, 4)
	cr := w.deps.Contents.(*fakeContents)
	rec := cr.recs[w.docs[0].Content]
	rec.IsLFSPointer = true
	cr.recs[w.docs[0].Content] = rec
	rec = cr.recs[w.docs[1].Content]
	rec.GeneratedReason = "header"
	cr.recs[w.docs[1].Content] = rec
	delete(w.deps.Blobs.(fakeBlobs), w.docs[2].Content)
	p, err := searchproj.CatchUp(t.Context(), w.deps, w.docs)
	if err != nil {
		t.Fatal(err)
	}
	if p.Projected != 1 || p.Skipped != 3 || p.Remaining != 0 {
		t.Fatalf("progress = %+v, want 1 projected, 3 skipped", p)
	}
}

func TestRebuildProjectsAgain(t *testing.T) {
	w := newWorld(t, 5)
	if _, err := searchproj.CatchUp(t.Context(), w.deps, w.docs); err != nil {
		t.Fatal(err)
	}
	p, err := searchproj.Rebuild(t.Context(), w.deps, w.docs)
	if err != nil {
		t.Fatal(err)
	}
	if p.Projected != 5 || w.idx.writes.Load() != 10 {
		t.Fatalf("rebuild = %+v, %d writes", p, w.idx.writes.Load())
	}
}
