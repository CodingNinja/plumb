package derive_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// fakeAdapter counts its extractions and returns the byte count as the output's only fact.
type fakeAdapter struct {
	calls   atomic.Int64
	version int
	started chan struct{} // when set, Extract signals on it and then waits for the context
}

func (a *fakeAdapter) ID() adapter.ID { return "fake" }
func (a *fakeAdapter) Version() int   { return a.version }
func (a *fakeAdapter) Match(core.RepoPath, adapter.Sniff) (int, bool) {
	return 1, true
}

func (a *fakeAdapter) Extract(ctx context.Context, in adapter.Input) (adapter.Output, error) {
	a.calls.Add(1)
	if a.started != nil {
		a.started <- struct{}{}
		<-ctx.Done()
		return adapter.Output{}, ctx.Err()
	}
	return adapter.Output{Facts: []adapter.Fact{{Key: in.Path.String(), Value: string(in.Bytes)}}}, nil
}

type fakeSelector struct{ a *fakeAdapter }

func (s fakeSelector) Select(core.RepoPath, []byte) (adapter.Adapter, bool) { return s.a, true }
func (s fakeSelector) Versions() map[adapter.ID]int                         { return nil }

// countingSource counts the reads that reach the wrapped source; blobs (when set) replace it entirely.
type countingSource struct {
	repo.Source
	blobs     map[core.ContentOID][]byte
	avail     repo.Availability // returned instead of Present when set
	blobReads atomic.Int64
	files     atomic.Int64
}

func (s *countingSource) ReadBlob(ctx context.Context, oid core.ContentOID) (repo.Blob, repo.Availability, error) {
	s.blobReads.Add(1)
	if s.avail != "" {
		return repo.Blob{}, s.avail, nil
	}
	if s.blobs != nil {
		d := s.blobs[oid]
		return repo.Blob{OID: oid, Size: int64(len(d)), Data: d}, repo.Present, nil
	}
	return s.Source.ReadBlob(ctx, oid)
}

func (s *countingSource) ReadFile(ctx context.Context, wt string, p core.RepoPath) ([]byte, repo.Availability, error) {
	s.files.Add(1)
	if s.avail != "" {
		return nil, s.avail, nil
	}
	return s.Source.ReadFile(ctx, wt, p)
}

func newExtractor(t *testing.T, src repo.Source, a *fakeAdapter, d *derive.ExtractorDeps) derive.Extractor {
	t.Helper()
	d.Source, d.Selector = src, fakeSelector{a}
	x, err := derive.NewExtractor(d)
	storetest.NoErr(t, err, "NewExtractor")
	return x
}

func memBlobs(sizes ...int) (*countingSource, []core.ContentOID) {
	s := &countingSource{blobs: map[core.ContentOID][]byte{}}
	var oids []core.ContentOID
	for i, n := range sizes {
		d := []byte(strings.Repeat(string(rune('a'+i)), n))
		o := core.HashBlob(core.HashSHA1, d)
		s.blobs[o] = d
		oids = append(oids, o)
	}
	return s, oids
}

func rxPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

func TestExtractorTelltaleReadsOnce(t *testing.T) {
	g := m2env.NewGit(t)
	root := testsupport.Sandbox(t, "small", "telltale", "telltale-wt-can")
	r := g.OpenFresh(t, filepath.Join(root, "telltale"))
	dir := filepath.Join(root, "telltale")
	var rel, oidText string
	for line := range strings.SplitSeq(strings.TrimSpace(testsupport.ScratchGit(t, dir, "ls-tree", "-r", "HEAD")), "\n") {
		meta, name, _ := strings.Cut(line, "\t")
		if strings.HasSuffix(name, ".md") {
			f := strings.Fields(meta)
			rel, oidText = name, f[2]
			break
		}
	}
	if rel == "" {
		t.Skip("telltale has no markdown file")
	}
	oid, err := core.ParseContentOID(oidText)
	storetest.NoErr(t, err, "ParseContentOID")
	src := &countingSource{Source: r.Source}
	a := &fakeAdapter{version: 1}
	x := newExtractor(t, src, a, &derive.ExtractorDeps{Worktree: r.Root})
	path := rxPath(t, rel)
	want, err := os.ReadFile(filepath.Join(dir, rel)) //nolint:gosec // G304: a fixture path found by git ls-tree.
	storetest.NoErr(t, err, "ReadFile")
	for range 2 {
		out, av, err := x.Output(t.Context(), oid, path)
		storetest.NoErr(t, err, "Output")
		if av != repo.Present || len(out.Facts) != 1 || out.Facts[0].Value != string(want) {
			t.Fatalf("Output = %v %+v, want the file's bytes", av, out.Facts)
		}
	}
	b, av, err := x.Bytes(t.Context(), oid, path)
	storetest.NoErr(t, err, "Bytes")
	if av != repo.Present || !bytes.Equal(b, want) {
		t.Fatalf("Bytes differ from the file (%v)", av)
	}
	if src.blobReads.Load() != 1 || a.calls.Load() != 1 {
		t.Fatalf("reads = %d, extractions = %d, want 1 and 1", src.blobReads.Load(), a.calls.Load())
	}
	// An uncommitted read (zero oid) goes through ReadFile and reuses the cached output for the same bytes.
	out, av, err := x.Output(t.Context(), core.ContentOID{}, path)
	storetest.NoErr(t, err, "Output worktree")
	if av != repo.Present || len(out.Facts) != 1 || src.files.Load() != 1 || a.calls.Load() != 1 {
		t.Fatalf("worktree Output = %v, file reads %d, extractions %d", av, src.files.Load(), a.calls.Load())
	}
}

func TestExtractorSparseNeverOpened(t *testing.T) {
	g := m2env.NewGit(t)
	root := testsupport.Sandbox(t, "edge", "sparseCheckout")
	dir := filepath.Join(root, "sparseCheckout")
	r := g.OpenFresh(t, dir)
	var missing string
	for name := range strings.SplitSeq(strings.TrimSpace(testsupport.ScratchGit(t, dir, "ls-tree", "-r", "--name-only", "HEAD")), "\n") {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			missing = name
			break
		}
	}
	if missing == "" {
		t.Fatal("the fixture has no path outside the cone")
	}
	src := &countingSource{Source: r.Source}
	a := &fakeAdapter{version: 1}
	x := newExtractor(t, src, a, &derive.ExtractorDeps{Worktree: r.Root})
	_, av, err := x.Output(t.Context(), core.ContentOID{}, rxPath(t, missing))
	storetest.NoErr(t, err, "Output")
	if av != repo.NotCheckedOut || a.calls.Load() != 0 {
		t.Fatalf("availability %v, extractions %d, want not_checked_out and 0", av, a.calls.Load())
	}
	b, av, err := x.Bytes(t.Context(), core.ContentOID{}, rxPath(t, missing))
	storetest.NoErr(t, err, "Bytes")
	if av != repo.NotCheckedOut || b != nil {
		t.Fatalf("Bytes = %q, %v", b, av)
	}
}

func TestExtractorUnavailableReturnedWithoutReading(t *testing.T) {
	for _, av := range []repo.Availability{repo.Dataless, repo.BlobUnavailable, repo.OfflineVolume} {
		src, oids := memBlobs(10)
		src.avail = av
		src.Source = factsOnly{}
		a := &fakeAdapter{version: 1}
		x := newExtractor(t, src, a, &derive.ExtractorDeps{Worktree: "/wt"})
		for _, oid := range []core.ContentOID{oids[0], {}} {
			out, got, err := x.Output(t.Context(), oid, rxPath(t, "a.md"))
			storetest.NoErr(t, err, "Output")
			if got != av || len(out.Facts) != 0 || a.calls.Load() != 0 {
				t.Fatalf("%s: got %v, %d facts, %d extractions", av, got, len(out.Facts), a.calls.Load())
			}
		}
	}
}

// factsOnly is a Source that reports a SHA-1 repository and nothing else: any other call panics (nil embed).
type factsOnly struct{ repo.Source }

func (factsOnly) Facts(context.Context) (repo.Facts, error) {
	return repo.Facts{ObjectFormat: repo.SHA1}, nil
}

func TestExtractorEvictsUnderByteLimit(t *testing.T) {
	src, oids := memBlobs(60, 60, 500)
	a := &fakeAdapter{version: 1}
	x := newExtractor(t, src, a, &derive.ExtractorDeps{MaxBytes: 100})
	read := func(i int) {
		t.Helper()
		_, _, err := x.Bytes(t.Context(), oids[i], rxPath(t, "a.md"))
		storetest.NoErr(t, err, "Bytes")
	}
	read(0)
	read(0)
	if src.blobReads.Load() != 1 {
		t.Fatalf("reads = %d, want 1 (cached)", src.blobReads.Load())
	}
	read(1) // 120 bytes > 100: the oldest (0) goes
	read(1)
	if src.blobReads.Load() != 2 {
		t.Fatalf("reads = %d, want 2", src.blobReads.Load())
	}
	read(0) // evicted: read again
	if src.blobReads.Load() != 3 {
		t.Fatalf("reads = %d, want 3 after eviction", src.blobReads.Load())
	}
	read(2) // bigger than the limit alone: served, not kept
	read(2)
	if src.blobReads.Load() != 5 {
		t.Fatalf("reads = %d, want 5 (an oversize content is not cached)", src.blobReads.Load())
	}
}

func TestExtractorEvictsUnderEntryLimit(t *testing.T) {
	src, oids := memBlobs(1, 2, 3)
	x := newExtractor(t, src, &fakeAdapter{version: 1}, &derive.ExtractorDeps{MaxEntries: 2})
	for _, i := range []int{0, 1, 2, 1, 0} {
		_, _, err := x.Bytes(t.Context(), oids[i], rxPath(t, "a.md"))
		storetest.NoErr(t, err, "Bytes")
	}
	// 0,1,2 read; 1 cached; 0 was evicted by 2: read again.
	if src.blobReads.Load() != 4 {
		t.Fatalf("reads = %d, want 4", src.blobReads.Load())
	}
}

func TestExtractorAdapterVersionIsAKey(t *testing.T) {
	src, oids := memBlobs(5)
	a := &fakeAdapter{version: 1}
	x := newExtractor(t, src, a, &derive.ExtractorDeps{})
	p := rxPath(t, "a.md")
	_, _, err := x.Output(t.Context(), oids[0], p)
	storetest.NoErr(t, err, "Output")
	a.version = 2
	_, _, err = x.Output(t.Context(), oids[0], p)
	storetest.NoErr(t, err, "Output")
	if a.calls.Load() != 2 || src.blobReads.Load() != 1 {
		t.Fatalf("extractions %d, reads %d, want 2 and 1", a.calls.Load(), src.blobReads.Load())
	}
}

func TestExtractorConcurrentSameContentReadsOnce(t *testing.T) {
	src, oids := memBlobs(5)
	a := &fakeAdapter{version: 1}
	x := newExtractor(t, src, a, &derive.ExtractorDeps{})
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if _, _, err := x.Output(t.Context(), oids[0], rxPath(t, "a.md")); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if src.blobReads.Load() != 1 || a.calls.Load() != 1 {
		t.Fatalf("reads %d, extractions %d, want 1 and 1", src.blobReads.Load(), a.calls.Load())
	}
}

func TestExtractorCancellation(t *testing.T) {
	src, oids := memBlobs(5)
	a := &fakeAdapter{version: 1}
	x := newExtractor(t, src, a, &derive.ExtractorDeps{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := x.Output(ctx, oids[0], rxPath(t, "a.md")); err == nil {
		t.Fatal("Output on a cancelled context succeeded")
	}
	if src.blobReads.Load() != 0 {
		t.Fatalf("read %d blobs on a cancelled context", src.blobReads.Load())
	}
	// Cancelled while the adapter runs: the error comes back and nothing is cached as an output.
	a2 := &fakeAdapter{version: 1, started: make(chan struct{})}
	x2 := newExtractor(t, src, a2, &derive.ExtractorDeps{})
	ctx2, cancel2 := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, _, err := x2.Output(ctx2, oids[0], rxPath(t, "a.md"))
		done <- err
	}()
	<-a2.started
	cancel2()
	if err := <-done; err == nil {
		t.Fatal("Output succeeded after the adapter was cancelled")
	}
}

func TestExtractorNeedsSourceAndWorktree(t *testing.T) {
	if _, err := derive.NewExtractor(&derive.ExtractorDeps{}); err == nil {
		t.Fatal("NewExtractor without a Source succeeded")
	}
	src, _ := memBlobs(1)
	x := newExtractor(t, src, &fakeAdapter{version: 1}, &derive.ExtractorDeps{})
	if _, _, err := x.Bytes(t.Context(), core.ContentOID{}, rxPath(t, "a.md")); err == nil {
		t.Fatal("an uncommitted read without a worktree succeeded")
	}
}
