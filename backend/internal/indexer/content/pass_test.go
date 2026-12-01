package content

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/reposource"
	"plumb.app/backend/internal/indexer/gitingest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/m2env"
)

// spySource records what the pass reads.
type spySource struct {
	repo.Source
	mu    sync.Mutex
	blobs []core.ContentOID
	files []string
}

func (s *spySource) ReadBlob(ctx context.Context, oid core.ContentOID) (repo.Blob, repo.Availability, error) {
	s.mu.Lock()
	s.blobs = append(s.blobs, oid)
	s.mu.Unlock()
	return s.Source.ReadBlob(ctx, oid)
}

func (s *spySource) ReadFile(ctx context.Context, wt string, p core.RepoPath) ([]byte, repo.Availability, error) {
	s.mu.Lock()
	s.files = append(s.files, p.String())
	s.mu.Unlock()
	return s.Source.ReadFile(ctx, wt, p)
}

func (s *spySource) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blobs, s.files = nil, nil
}

type env struct {
	t        *testing.T
	root     string
	r        *m2env.Repo
	spy      *spySource
	contents *recindex.Contents
	overlays *recindex.Overlays
	sel      *fakeSelector
	clock    *storetest.Clock
	pass     *Pass
}

func newEnv(t *testing.T, root string, open func(g *m2env.Git, db *infra.DB, id repo.RepoID) *m2env.Repo) *env {
	t.Helper()
	g := m2env.NewGit(t)
	db := m2env.NewIndexDB(t)
	id := m2env.NewID()
	e := &env{t: t, root: root, clock: storetest.NewClock(storetest.Epoch)}
	e.r = open(g, db, id)
	var err error
	e.contents, err = recindex.NewContents(db, id.String())
	storetest.NoErr(t, err, "NewContents")
	e.overlays, err = recindex.NewOverlays(db, id.String())
	storetest.NoErr(t, err, "NewOverlays")
	e.spy = &spySource{Source: e.r.Source}
	e.sel = &fakeSelector{main: newFake("fake-md", false), manifest: newFake("fake-manifest", true), none: map[string]bool{}}
	e.pass = e.newPass(0)
	return e
}

func (e *env) newPass(workers int) *Pass {
	e.t.Helper()
	p, err := New(&Deps{
		Source: e.spy, Index: e.r.Reader, Overlays: e.overlays, Content: e.contents, Selector: e.sel,
		Clock: e.clock, Workers: workers,
	})
	storetest.NoErr(e.t, err, "New")
	return p
}

func telltale(t *testing.T) *env {
	t.Helper()
	root := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	e := newEnv(t, root, func(g *m2env.Git, db *infra.DB, id repo.RepoID) *m2env.Repo { return g.Open(t, root, db, id) })
	storetest.NoErr(t, e.r.Ingester.Ingest(t.Context()), "Ingest")
	return e
}

func (e *env) defaultKey() store.SnapshotKey {
	e.t.Helper()
	snaps, _, err := e.r.Reader.Snapshots(e.t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(e.t, err, "Snapshots")
	for i := range snaps {
		if snaps[i].Default {
			return snaps[i].Key
		}
	}
	e.t.Fatal("no default snapshot")
	return store.SnapshotKey{}
}

func (e *env) files(key store.SnapshotKey) []store.SnapshotFile {
	e.t.Helper()
	var out []store.SnapshotFile
	for f, err := range e.overlays.EffectiveFiles(e.t.Context(), key) {
		storetest.NoErr(e.t, err, "EffectiveFiles")
		out = append(out, f)
	}
	return out
}

func (e *env) ingest(key store.SnapshotKey) Result {
	e.t.Helper()
	res, err := e.pass.Ingest(e.t.Context(), key)
	storetest.NoErr(e.t, err, "Ingest")
	return res
}

func (e *env) facts(key store.SnapshotKey) []store.FactRecord {
	e.t.Helper()
	fs, _, err := e.contents.Facts(e.t.Context(), key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(e.t, err, "Facts")
	return fs
}

func uniqueOIDs(files []store.SnapshotFile, keep func(*store.SnapshotFile) bool) map[core.ContentOID]bool {
	m := map[core.ContentOID]bool{}
	for i := range files {
		f := &files[i]
		if !f.Content.IsZero() && keep(f) {
			m[f.Content] = true
		}
	}
	return m
}

func isManifest(f *store.SnapshotFile) bool {
	p := f.Path.String()
	return p == "Makefile" || p == "Package.swift" || p == ".nvmrc"
}

func TestEveryFileGetsOneContentsRow(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	files := e.files(key)
	res := e.ingest(key)
	all := uniqueOIDs(files, func(*store.SnapshotFile) bool { return true })
	if res.Files != len(files) || res.Extracted != len(all) || res.SourceOnly != 0 || res.Unavailable != 0 {
		t.Fatalf("result %+v, want %d files and %d extracted", res, len(files), len(all))
	}
	for oid := range all {
		c, err := e.contents.Content(t.Context(), oid)
		storetest.NoErr(t, err, "Content "+oid.String())
		if c.AdapterID != "fake-md" && c.AdapterID != "fake-manifest" {
			t.Fatalf("content %s adapter %q", oid, c.AdapterID)
		}
		if c.AdapterVersion != 1 || !c.ParsedAt.Equal(storetest.Epoch) || c.ParseStatus != "complete" && c.ParseStatus != "" {
			t.Fatalf("content %s = %+v", oid, c)
		}
	}
	// A readme's children are mapped: sections, links in output order, no symbols.
	var readme store.SnapshotFile
	for _, f := range files {
		if f.Path.String() == "README.md" {
			readme = f
		}
	}
	secs, _, err := e.contents.Sections(t.Context(), readme.Content, store.Page{Limit: 10})
	storetest.NoErr(t, err, "Sections")
	if len(secs) != 2 || secs[1].ParentOrdinal != 0 || secs[0].ParentOrdinal != store.NoParent || secs[1].Heading != "B" {
		t.Fatalf("sections %+v", secs)
	}
	links, _, err := e.contents.Links(t.Context(), readme.Content, store.Page{Limit: 10})
	storetest.NoErr(t, err, "Links")
	if len(links) != 3 || links[0].TargetPath != "x.md" || links[1].TargetPath != "y.md" || links[2].Key.Ordinal != 2 ||
		links[1].SectionOrdinal != store.NoParent || !links[2].IsExternal {
		t.Fatalf("links %+v", links)
	}
	// Facts land per snapshot: one per manifest path, the duplicate key dropped.
	fs := e.facts(key)
	var manifests int
	for i := range files {
		if isManifest(&files[i]) {
			manifests++
		}
	}
	if len(fs) != manifests || res.Facts != manifests {
		t.Fatalf("%d facts (result %d), want %d: %+v", len(fs), res.Facts, manifests, fs)
	}
	for _, f := range fs {
		if f.Key != "kind" || f.Value != f.SourcePath || f.RuleID != "fake" || f.SourceLine != 1 {
			t.Fatalf("fact %+v", f)
		}
	}
}

func TestSecondRunExtractsNothing(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	files := e.files(key)
	e.ingest(key)
	before := e.sel.main.calls.Load()
	e.spy.reset()
	factsBefore := e.facts(key)
	res := e.ingest(key)
	if res.Extracted != 0 || e.sel.main.calls.Load() != before {
		t.Fatalf("second run %+v, main adapter called %d times more", res, e.sel.main.calls.Load()-before)
	}
	manifests := uniqueOIDs(files, isManifest)
	if res.FactsOnly != len(manifests) {
		t.Fatalf("facts-only %d, want about %d", res.FactsOnly, len(manifests))
	}
	// Only manifests were read again, to rebuild their facts; nothing else.
	for _, oid := range e.spy.blobs {
		ok := false
		for i := range files {
			if files[i].Content == oid && isManifest(&files[i]) {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("second run read blob %s, which is not a manifest", oid)
		}
	}
	if !slices.Equal(factsBefore, e.facts(key)) {
		t.Fatal("facts changed on a rerun")
	}
}

func TestVersionBumpReextractsOnlyThatAdapter(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	files := e.files(key)
	e.ingest(key)
	e.sel.main.version.Store(2)
	e.sel.manifest.calls.Store(0)
	res := e.ingest(key)
	want := uniqueOIDs(files, func(f *store.SnapshotFile) bool { return !isManifest(f) })
	if res.Extracted != len(want) {
		t.Fatalf("extracted %d, want %d (the main adapter's contents)", res.Extracted, len(want))
	}
	for oid := range want {
		c, err := e.contents.Content(t.Context(), oid)
		storetest.NoErr(t, err, "Content")
		if c.AdapterVersion != 2 {
			t.Fatalf("content %s still at version %d", oid, c.AdapterVersion)
		}
	}
	// The manifest adapter's contents were not written again: its versions are untouched.
	for i := range files {
		if isManifest(&files[i]) {
			c, _ := e.contents.Content(t.Context(), files[i].Content)
			if c.AdapterVersion != 1 {
				t.Fatalf("manifest content re-extracted at version %d", c.AdapterVersion)
			}
		}
	}
}

func TestUntrackedFileOIDIsGitHashObject(t *testing.T) {
	e := telltale(t)
	text := "# Fresh note\n\nnot committed yet\n"
	storetest.NoErr(t, os.WriteFile(filepath.Join(e.r.Root, "fresh-note.md"), []byte(text), 0o600), "write")
	def := e.defaultKey()
	key := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: e.r.Root}
	size := int64(len(text))
	storetest.NoErr(t, e.r.Writer.Update(t.Context(), func(tx store.IndexTx) error {
		err := tx.UpsertSnapshot(store.Snapshot{
			Key: key, Base: &def, IncludesUncommitted: true, State: store.SnapshotReady, Generation: 1,
			IndexedAt: storetest.Epoch,
		})
		if err != nil {
			return err
		}
		return tx.PutSnapshotFiles(key, slices.Values([]store.SnapshotFile{{
			Path: mustPath(t, "fresh-note.md"), Status: store.FileUntracked, Kind: store.FileKnowledge, Size: &size,
			Availability: repo.Present,
		}}))
	}), "overlay")
	var row *store.SnapshotFile
	files := e.files(key)
	for i := range files {
		if files[i].Path.String() == "fresh-note.md" {
			row = &files[i]
		}
	}
	if row == nil || row.Status != store.FileUntracked || !row.Content.IsZero() {
		t.Fatalf("fresh-note.md row %+v", row)
	}
	e.ingest(key)
	want := strings.TrimSpace(testsupport.ScratchGitRun(t, e.r.Root, "hash-object", "fresh-note.md").Stdout)
	var got *store.ContentRecord
	e.sel.main.mu.Lock()
	for _, in := range e.sel.main.inputs {
		if in.Path.String() == "fresh-note.md" {
			if in.ContentOID.String() != want {
				t.Fatalf("input oid %s, git hash-object %s", in.ContentOID, want)
			}
			oid, err := core.ParseContentOID(want)
			storetest.NoErr(t, err, "ParseContentOID")
			c, err := e.contents.Content(t.Context(), oid)
			storetest.NoErr(t, err, "Content")
			got = &c
		}
	}
	e.sel.main.mu.Unlock()
	if got == nil || got.Title != "# Fresh note" {
		t.Fatalf("no content for the untracked file: %+v", got)
	}
}

func TestPartialCloneSkipsUnavailableBlobs(t *testing.T) {
	root := testsupport.Sandbox(t, "edge", "partialClone", "partialClone-origin")
	clone := filepath.Join(root, "partialClone")
	accessLog := testsupport.InstallLoggingPromisor(t, clone, filepath.Join(root, "partialClone-origin"))
	e := newEnv(t, clone, func(g *m2env.Git, db *infra.DB, id repo.RepoID) *m2env.Repo { return g.Open(t, clone, db, id) })
	storetest.NoErr(t, e.r.Ingester.Ingest(t.Context()), "Ingest")
	lines := strings.Fields(testsupport.ScratchGitRun(t, clone, "rev-list", "--max-parents=0", "--all").Stdout)
	first, err := core.ParseObjectID(lines[len(lines)-1])
	storetest.NoErr(t, err, "ParseObjectID")
	storetest.NoErr(t, e.r.Ingester.SnapshotAtCommit(t.Context(), first), "SnapshotAtCommit")
	key := store.SnapshotKey{Kind: store.SnapshotCommit, Name: first.String()}
	files := e.files(key)
	unavailable := map[core.ContentOID]bool{}
	for _, f := range files {
		if f.Availability == repo.BlobUnavailable {
			unavailable[f.Content] = true
		}
	}
	if len(unavailable) == 0 {
		t.Fatal("fixture has no blob_unavailable rows")
	}
	res := e.ingest(key)
	if res.Unavailable == 0 {
		t.Fatalf("result %+v: unavailable rows were not counted", res)
	}
	for _, oid := range e.spy.blobs {
		if unavailable[oid] {
			t.Fatalf("blob %s is unavailable and was read", oid)
		}
	}
	for oid := range unavailable {
		if _, err := e.contents.Content(t.Context(), oid); err == nil {
			t.Fatalf("unavailable blob %s has a contents row", oid)
		}
	}
	// A direct request for a blob that was never fetched is not an error, and gives nothing.
	for oid := range unavailable {
		if _, ok, err := e.pass.Signals(t.Context(), oid); err != nil || ok {
			t.Fatalf("signals of an unfetched blob = %v, %v", ok, err)
		}
		break
	}
	if data, err := os.ReadFile(accessLog); err == nil && len(data) != 0 { //nolint:gosec // G304: the sandbox log.
		t.Fatalf("promisor was contacted:\n%s", data)
	}
}

type placeholderVolumes struct{ name string }

func (v placeholderVolumes) IsPlaceholder(p string) (bool, error) {
	return filepath.Base(p) == v.name, nil
}
func (placeholderVolumes) Availability(string) repo.Availability { return repo.Present }

func TestDatalessFileIsNeverOpened(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits")
	}
	root := filepath.Join(testsupport.Sandbox(t, "small", "telltale"), "telltale")
	e := newEnv(t, root, func(g *m2env.Git, db *infra.DB, id repo.RepoID) *m2env.Repo {
		real, err := filepath.EvalSymlinks(root)
		storetest.NoErr(t, err, "EvalSymlinks")
		src, err := reposource.Open(t.Context(), reposource.Deps{
			Runner: g.Pool.ForRepo(), Executable: g.Exe, Root: real, Volumes: placeholderVolumes{name: "README.md"},
		})
		storetest.NoErr(t, err, "reposource.Open")
		x, err := recindex.New(db, id)
		storetest.NoErr(t, err, "recindex.New")
		ing := gitingest.New(id, src, x, gitingest.Deps{
			VolumeKind: repo.VolumeICloudDrive, WatchMode: repo.WatchFSEvents, Clock: storetest.NewClock(storetest.Epoch), Reader: x,
		})
		return &m2env.Repo{Root: real, Source: src, Ingester: ing, Reader: x, Writer: x, ID: id}
	})
	storetest.NoErr(t, e.r.Ingester.Ingest(t.Context()), "Ingest")
	readme := filepath.Join(e.r.Root, "README.md")
	storetest.NoErr(t, os.Chmod(readme, 0), "chmod")
	t.Cleanup(func() { _ = os.Chmod(readme, 0o600) })
	if f, err := os.Open(readme); err == nil { //nolint:gosec // G304: the sandbox file.
		_ = f.Close()
		t.Skip("running as a user who can read mode 000 files")
	}
	key := e.defaultKey()
	var row store.SnapshotFile
	for _, f := range e.files(key) {
		if f.Path.String() == "README.md" {
			row = f
		}
	}
	if row.Availability != repo.Dataless {
		t.Fatalf("README.md availability %q, want dataless", row.Availability)
	}
	res := e.ingest(key)
	if res.Unavailable < 1 {
		t.Fatalf("result %+v", res)
	}
	if slices.Contains(e.spy.files, "README.md") || slices.Contains(e.spy.blobs, row.Content) {
		t.Fatalf("the dataless file was read: files %v", e.spy.files)
	}
	for _, in := range e.sel.main.inputs {
		if in.Path.String() == "README.md" {
			t.Fatal("the adapter saw the dataless file")
		}
	}
}

func TestAdapterFailureIsCountedNotFatal(t *testing.T) {
	e := telltale(t)
	e.sel.main.failOn = "README.md"
	e.sel.main.panicOn = "SETUP.md"
	key := e.defaultKey()
	files := e.files(key)
	res := e.ingest(key)
	failing := func(p string) bool { return strings.HasSuffix(p, "README.md") || strings.HasSuffix(p, "SETUP.md") }
	want := len(uniqueOIDs(files, func(f *store.SnapshotFile) bool { return failing(f.Path.String()) }))
	if want < 2 || res.SourceOnly != want || e.pass.AdapterErrors() != int64(want) {
		t.Fatalf("result %+v, adapter errors %d, want %d", res, e.pass.AdapterErrors(), want)
	}
	for _, f := range files {
		if p := f.Path.String(); failing(p) {
			c, err := e.contents.Content(t.Context(), f.Content)
			storetest.NoErr(t, err, "Content")
			if c.ParseStatus != "source_only" || c.ByteSize == 0 || len(c.NormalizedSHA256) != 64 {
				t.Fatalf("%s = %+v", p, c)
			}
		}
	}
	// A failed content is not extracted again until the adapter's version changes.
	if res := e.ingest(key); res.Extracted != 0 {
		t.Fatalf("rerun %+v", res)
	}
}

func TestNoAdapterIsSkipped(t *testing.T) {
	e := telltale(t)
	e.sel.none[".c"] = true
	key := e.defaultKey()
	res := e.ingest(key)
	if res.NoAdapter == 0 {
		t.Fatalf("result %+v", res)
	}
}

func TestEnsureContentsAndSignals(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	var readme store.SnapshotFile
	for _, f := range e.files(key) {
		if f.Path.String() == "README.md" {
			readme = f
		}
	}
	// No ingest yet: the blob is a historical one, extracted on demand.
	sig, ok, err := e.pass.Signals(t.Context(), readme.Content)
	storetest.NoErr(t, err, "Signals")
	if !ok || sig.H1 == "" {
		t.Fatalf("signals %+v ok=%v", sig, ok)
	}
	c, err := e.contents.Content(t.Context(), readme.Content)
	storetest.NoErr(t, err, "Content")
	if c.AdapterID != "fake-md" {
		t.Fatalf("on-demand content %+v", c)
	}
	calls := e.sel.main.calls.Load()
	if _, _, err := e.pass.Signals(t.Context(), readme.Content); err != nil || e.sel.main.calls.Load() != calls {
		t.Fatalf("a stored blob was extracted again (err %v)", err)
	}
	all, err := e.pass.Lookup(t.Context(), []core.ContentOID{readme.Content, {}})
	storetest.NoErr(t, err, "Lookup")
	if len(all) != 1 {
		t.Fatalf("lookup %v", all)
	}
	// A later snapshot run finds it current and does not extract it again.
	res := e.ingest(key)
	if res.Extracted == 0 {
		t.Fatalf("result %+v", res)
	}
	total := uniqueOIDs(e.files(key), func(*store.SnapshotFile) bool { return true })
	if res.Extracted != len(total)-1 {
		t.Fatalf("extracted %d, want %d (all but the on-demand blob)", res.Extracted, len(total)-1)
	}
}

func TestDeterministicOrderAndBoundedPool(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	e.pass = e.newPass(4)
	e.ingest(key)
	e.sel.main.mu.Lock()
	n := len(e.sel.main.order)
	e.sel.main.mu.Unlock()
	if n == 0 {
		t.Fatal("nothing extracted")
	}
	// The written rows do not depend on scheduling: a fresh index at 1 worker has the same contents.
	f2 := telltale(t)
	f2.pass = f2.newPass(1)
	f2.ingest(f2.defaultKey())
	for oid := range uniqueOIDs(e.files(key), func(*store.SnapshotFile) bool { return true }) {
		a, err := e.contents.Content(t.Context(), oid)
		storetest.NoErr(t, err, "Content")
		b, err := f2.contents.Content(t.Context(), oid)
		storetest.NoErr(t, err, "Content")
		if a.Title != b.Title || a.ByteSize != b.ByteSize {
			t.Fatalf("content %s differs: %+v vs %+v", oid, a, b)
		}
	}
	if w := defaultWorkers(); w < 1 || w > 8 {
		t.Fatalf("default workers %d", w)
	}
}

func TestCancellationStopsThePool(t *testing.T) {
	e := telltale(t)
	e.sel.main.blockFor = make(chan struct{})
	e.sel.main.started = make(chan struct{}, 1)
	e.pass = e.newPass(3)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	key := e.defaultKey()
	go func() {
		_, err := e.pass.Ingest(ctx, key)
		done <- err
	}()
	select {
	case <-e.sel.main.started:
	case <-time.After(30 * time.Second):
		t.Fatal("no extraction started")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a cancelled ingest returned no error")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("ingest did not stop after cancellation")
	}
	if got := e.sel.main.calls.Load(); got > 3 {
		t.Fatalf("%d extractions started with 3 workers", got)
	}
	// Nothing was half written.
	files := e.files(e.defaultKey())
	for _, f := range files {
		if _, err := e.contents.Content(context.Background(), f.Content); err == nil && f.Path.String() != "" {
			t.Fatalf("content of %s written by a cancelled run", f.Path)
		}
	}
}

func TestRunPoolOrderAndNoLeak(t *testing.T) {
	in := make([]int, 200)
	for i := range in {
		in[i] = i
	}
	out, err := runPool(t.Context(), 5, in, func(_ context.Context, _ int, v int) int { return v * 2 })
	storetest.NoErr(t, err, "runPool")
	for i, v := range out {
		if v != i*2 {
			t.Fatalf("out[%d] = %d", i, v)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	var started int
	var mu sync.Mutex
	_, err = runPool(ctx, 2, in, func(ctx context.Context, _ int, _ int) int {
		mu.Lock()
		started++
		first := started == 1
		mu.Unlock()
		if first {
			cancel()
		}
		<-ctx.Done()
		return 0
	})
	if err == nil {
		t.Fatal("cancelled pool returned no error")
	}
	mu.Lock()
	defer mu.Unlock()
	if started > 4 {
		t.Fatalf("%d elements started after cancellation", started)
	}
}

func TestParseTimeoutWritesPartialTimeout(t *testing.T) {
	e := telltale(t)
	e.sel.main.slowOn = "README.md"
	p, err := New(&Deps{
		Source: e.spy, Index: e.r.Reader, Overlays: e.overlays, Content: e.contents, Selector: e.sel,
		Clock: e.clock, ParseTimeout: 20 * time.Millisecond,
	})
	storetest.NoErr(t, err, "New")
	key := e.defaultKey()
	files := e.files(key)
	res, err := p.Ingest(t.Context(), key)
	storetest.NoErr(t, err, "Ingest")
	want := len(uniqueOIDs(files, func(f *store.SnapshotFile) bool { return strings.HasSuffix(f.Path.String(), "README.md") }))
	if want == 0 || res.Timeouts != want || res.SourceOnly != 0 || p.AdapterErrors() != 0 {
		t.Fatalf("result %+v, want %d timeouts", res, want)
	}
	for _, f := range files {
		if strings.HasSuffix(f.Path.String(), "README.md") {
			c, err := e.contents.Content(t.Context(), f.Content)
			storetest.NoErr(t, err, "Content")
			if c.ParseStatus != "partial_timeout" {
				t.Fatalf("%s = %+v", f.Path, c)
			}
		}
	}
}

func TestHugeCommittedFileIsNotRead(t *testing.T) {
	e := telltale(t)
	key := e.defaultKey()
	var f store.SnapshotFile
	for _, c := range e.files(key) {
		if c.Status == store.FileClean && !c.Content.IsZero() {
			f = c
			break
		}
	}
	huge := int64(HugeBytes + 1)
	f.Size = &huge
	e.spy.reset()
	var res Result
	ri, err := e.pass.info(t.Context(), &key)
	storetest.NoErr(t, err, "info")
	seen := map[core.ContentOID]bool{}
	_, err = e.pass.batch(t.Context(), ri, []store.SnapshotFile{f}, seen, &res)
	storetest.NoErr(t, err, "batch")
	if res.Huge != 1 || res.Extracted != 1 || res.SourceOnly != 1 || len(e.spy.blobs) != 0 {
		t.Fatalf("result %+v, blobs read %d", res, len(e.spy.blobs))
	}
	c, err := e.contents.Content(t.Context(), f.Content)
	storetest.NoErr(t, err, "Content")
	if c.ParseStatus != "source_only" || c.ByteSize != HugeBytes+1 || e.sel.main.calls.Load() != 0 {
		t.Fatalf("content %+v, adapter calls %d", c, e.sel.main.calls.Load())
	}
}
