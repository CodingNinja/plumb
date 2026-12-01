package storetest

import (
	"errors"
	"fmt"
	"iter"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// OverlayFixture is one backend's overlay and link resolution stores over one repository's index.
type OverlayFixture struct {
	Writer     store.OverlayWriter
	Reader     store.OverlayReader
	Links      store.LinkResolutionWriter
	LinkReader store.LinkResolutionReader
	// Content is the content store of the same repository and database (links resolve against its rows), with the
	// index store the suite creates snapshots through and the shared change feed.
	Content ContentFixture
}

// RunOverlayStore runs the store.OverlayWriter, OverlayReader, LinkResolutionWriter and LinkResolutionReader
// contract against fresh fixtures from open.
func RunOverlayStore(t *testing.T, open func(t *testing.T) OverlayFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *OverlayFixture)
	}{
		{"EffectiveViewEqualsAppliedOverlay", ovEffective},
		{"EffectiveFile", ovEffectiveFile},
		{"DepthTwoRefused", ovDepth},
		{"SortedStreamingWithEarlyBreak", ovStreaming},
		{"OverlayRowsPaged", ovRows},
		{"SnapshotsByKind", ovByKind},
		{"EvictionCascades", ovEviction},
		{"EvictionRefusedWhileOverlaid", ovInUse},
		{"TouchSnapshot", ovTouch},
		{"ResolutionsRoundTripAndReplace", ovResolutions},
		{"ResolutionsPaged", ovResolutionsPaged},
		{"InboundSources", ovInbound},
		{"ResolutionFeedRows", ovResolutionFeed},
		{"RolledBackUnitLeavesNoFeedRow", ovRollback},
		{"InvalidInput", ovInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			c.run(t, &fx)
		})
	}
}

func (f *OverlayFixture) idx() IndexFixture { return f.Content.Index }

// ovSetup stores the default snapshot, a branch overlay and a worktree overlay of it, and returns them.
func ovSetup(t *testing.T, f *OverlayFixture) (def, branch, wt store.Snapshot) {
	t.Helper()
	def, branch, wt, _ = idxSnapshotSetup(t, f.idx())
	idxUpdate(t, f.idx(), "UpsertSnapshot", func(tx store.IndexTx) error {
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch), tx.UpsertSnapshot(wt))
	})
	return def, branch, wt
}

func ovFile(t testing.TB, path string, n int, status store.FileStatus) store.SnapshotFile {
	size := int64(100 + n)
	f := store.SnapshotFile{
		Path: idxPath(t, path), Status: status, Kind: store.FileKnowledge, Language: "markdown", Adapter: "md",
		Size: &size, Availability: repo.Present,
	}
	if status != store.FileTombstone {
		f.Content = idxBlob(t, n)
	}
	return f
}

func ovPut(t *testing.T, f *OverlayFixture, key store.SnapshotKey, files ...store.SnapshotFile) {
	t.Helper()
	idxUpdate(t, f.idx(), "PutSnapshotFiles", func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(key, slices.Values(files))
	})
}

func ovEffectiveOf(t *testing.T, f *OverlayFixture, key store.SnapshotKey) []store.SnapshotFile {
	t.Helper()
	var out []store.SnapshotFile
	for file, err := range f.Reader.EffectiveFiles(t.Context(), key) {
		NoErr(t, err, "EffectiveFiles")
		out = append(out, file)
	}
	return out
}

func ovPaths(files []store.SnapshotFile) []string {
	out := make([]string, len(files))
	for i := range files {
		out[i] = files[i].Path.String()
	}
	return out
}

// ovApply is the model of an overlay: the base's files with the overlay's rows applied and tombstones removed.
func ovApply(base, overlay []store.SnapshotFile) []store.SnapshotFile {
	m := map[string]store.SnapshotFile{}
	for i := range base {
		m[base[i].Path.String()] = base[i]
	}
	for i := range overlay {
		if overlay[i].Status == store.FileTombstone {
			delete(m, overlay[i].Path.String())
			continue
		}
		m[overlay[i].Path.String()] = overlay[i]
	}
	keys := slices.Sorted(maps.Keys(m))
	out := make([]store.SnapshotFile, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

func ovBaseFiles(t testing.TB) []store.SnapshotFile {
	return []store.SnapshotFile{
		ovFile(t, "docs/e.md", 5, store.FileClean), ovFile(t, "docs/a.md", 1, store.FileClean),
		ovFile(t, "README.md", 9, store.FileClean), ovFile(t, "docs/b.md", 2, store.FileClean),
		ovFile(t, "docs/c.md", 3, store.FileClean), ovFile(t, "src/main.go", 4, store.FileClean),
	}
}

func ovOverlayFiles(t testing.TB) []store.SnapshotFile {
	return []store.SnapshotFile{
		ovFile(t, "docs/b.md", 22, store.FileModified), ovFile(t, "docs/c.md", 0, store.FileTombstone),
		ovFile(t, "docs/f.md", 6, store.FileUntracked), ovFile(t, "never/in/base.md", 0, store.FileTombstone),
		ovFile(t, "AAA.md", 7, store.FileUntracked),
	}
}

func ovEffective(t *testing.T, f *OverlayFixture) {
	def, branch, wt := ovSetup(t, f)
	base, over := ovBaseFiles(t), ovOverlayFiles(t)
	ovPut(t, f, def.Key, base...)
	ovPut(t, f, branch.Key, over...)
	want := ovApply(base, over)
	if got := ovEffectiveOf(t, f, branch.Key); !reflect.DeepEqual(got, want) {
		t.Fatalf("overlay view = %v\nwant %v", ovPaths(got), ovPaths(want))
	}
	if got := ovPaths(ovEffectiveOf(t, f, branch.Key)); slices.Contains(got, "docs/c.md") || slices.Contains(got, "never/in/base.md") {
		t.Fatalf("a tombstoned path is visible: %v", got)
	}
	// A full snapshot streams its own rows, sorted.
	wantBase := slices.Clone(base)
	slices.SortFunc(wantBase, func(a, b store.SnapshotFile) int { return a.Path.Compare(b.Path) })
	if got := ovEffectiveOf(t, f, def.Key); !reflect.DeepEqual(got, wantBase) {
		t.Fatalf("full view = %v", ovPaths(got))
	}
	// An overlay with no rows of its own shows its base.
	if got := ovEffectiveOf(t, f, wt.Key); !reflect.DeepEqual(got, wantBase) {
		t.Fatalf("empty overlay view = %v", ovPaths(got))
	}
	// The view follows the rows: delete the modification and the tombstone and the base shows through.
	idxUpdate(t, f.idx(), "DeleteSnapshotFiles", func(tx store.IndexTx) error {
		return tx.DeleteSnapshotFiles(branch.Key, slices.Values([]core.RepoPath{idxPath(t, "docs/b.md"), idxPath(t, "docs/c.md")}))
	})
	want = ovApply(base, []store.SnapshotFile{ovFile(t, "docs/f.md", 6, store.FileUntracked), ovFile(t, "AAA.md", 7, store.FileUntracked)})
	if got := ovEffectiveOf(t, f, branch.Key); !reflect.DeepEqual(got, want) {
		t.Fatalf("view after deleting overlay rows = %v", ovPaths(got))
	}
	for _, err := range f.Reader.EffectiveFiles(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}) {
		IsErr(t, err, store.ErrNotFound, "EffectiveFiles of an unknown snapshot")
	}
}

func ovEffectiveFile(t *testing.T, f *OverlayFixture) {
	def, branch, _ := ovSetup(t, f)
	base, over := ovBaseFiles(t), ovOverlayFiles(t)
	ovPut(t, f, def.Key, base...)
	ovPut(t, f, branch.Key, over...)
	get := func(key store.SnapshotKey, p string) (store.SnapshotFile, error) {
		return f.Reader.EffectiveFile(t.Context(), key, idxPath(t, p))
	}
	cases := []struct {
		path string
		want store.SnapshotFile
	}{
		{"docs/b.md", over[0]}, {"docs/f.md", over[2]}, {"docs/a.md", base[1]}, {"src/main.go", base[5]},
	}
	for i := range cases {
		p, want := cases[i].path, cases[i].want
		got, err := get(branch.Key, p)
		NoErr(t, err, "EffectiveFile "+p)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("EffectiveFile(%s) = %+v, want %+v", p, got, want)
		}
	}
	for _, p := range []string{"docs/c.md", "never/in/base.md", "no/such.md"} {
		_, err := get(branch.Key, p)
		IsErr(t, err, store.ErrNotFound, "EffectiveFile of "+p)
	}
	if got, err := get(def.Key, "docs/c.md"); err != nil || got.Content != base[4].Content {
		t.Fatalf("the base still has docs/c.md: %+v, %v", got, err)
	}
	_, err := get(store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, "docs/a.md")
	IsErr(t, err, store.ErrNotFound, "EffectiveFile of an unknown snapshot")
}

func ovDepth(t *testing.T, f *OverlayFixture) {
	_, branch, _ := ovSetup(t, f)
	deep := store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotCommit, Name: IdxOID(t, 1).String()}, Tip: IdxOID(t, 1),
		Base: &branch.Key, State: store.SnapshotReady,
	}
	idxUpdate(t, f.idx(), "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(deep) })
	n := 0
	for _, err := range f.Reader.EffectiveFiles(t.Context(), deep.Key) {
		n++
		IsErr(t, err, store.ErrOverlayDepth, "EffectiveFiles at depth 2")
	}
	if n != 1 {
		t.Fatalf("EffectiveFiles at depth 2 yielded %d items, want one error", n)
	}
	_, err := f.Reader.EffectiveFile(t.Context(), deep.Key, idxPath(t, "a.md"))
	IsErr(t, err, store.ErrOverlayDepth, "EffectiveFile at depth 2")
	for _, err := range f.Reader.EffectiveFiles(t.Context(), branch.Key) {
		NoErr(t, err, "depth 1 is fine")
	}
}

func ovStreaming(t *testing.T, f *OverlayFixture) {
	def, branch, _ := ovSetup(t, f)
	var base, over []store.SnapshotFile
	for i := range 1200 {
		base = append(base, ovFile(t, fmt.Sprintf("docs/d%02d/f%04d.md", i%17, i), i, store.FileClean))
	}
	for i := 0; i < 1200; i += 4 {
		status := store.FileModified
		if i%8 == 0 {
			status = store.FileTombstone
		}
		over = append(over, ovFile(t, base[i].Path.String(), 5000+i, status))
	}
	for i := range 100 {
		over = append(over, ovFile(t, fmt.Sprintf("docs/new/n%03d.md", i), 6000+i, store.FileUntracked))
	}
	ovPut(t, f, def.Key, base...)
	ovPut(t, f, branch.Key, over...)
	got := ovEffectiveOf(t, f, branch.Key)
	want := ovApply(base, over)
	if len(got) != len(want) || !reflect.DeepEqual(got, want) {
		t.Fatalf("streamed %d files, want %d, or they differ", len(got), len(want))
	}
	if !slices.IsSortedFunc(got, func(a, b store.SnapshotFile) int { return a.Path.Compare(b.Path) }) {
		t.Fatal("the stream is not sorted by path")
	}
	// Breaking out early stops the stream and frees the read: do it more often than a pool has connections.
	for range 50 {
		next, stop := iter.Pull2(f.Reader.EffectiveFiles(t.Context(), branch.Key))
		for i := range 3 {
			file, err, ok := next()
			if !ok || err != nil || file.Path != want[i].Path {
				t.Fatalf("item %d = %v, %v, %v", i, file.Path, err, ok)
			}
		}
		stop()
	}
	for file, err := range f.Reader.EffectiveFiles(t.Context(), branch.Key) {
		NoErr(t, err, "EffectiveFiles")
		if file.Path == want[2].Path {
			break
		}
	}
	if again := ovEffectiveOf(t, f, branch.Key); len(again) != len(want) {
		t.Fatalf("a stream after early breaks has %d files", len(again))
	}
}

func ovRows(t *testing.T, f *OverlayFixture) {
	def, branch, wt := ovSetup(t, f)
	base, over := ovBaseFiles(t), ovOverlayFiles(t)
	ovPut(t, f, def.Key, base...)
	ovPut(t, f, branch.Key, over...)
	list := func(key store.SnapshotKey, limit int) []store.SnapshotFile {
		return idxAll(t, limit, func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
			return f.Reader.OverlayRows(t.Context(), key, p)
		})
	}
	want := slices.Clone(over)
	slices.SortFunc(want, func(a, b store.SnapshotFile) int { return a.Path.Compare(b.Path) })
	for _, limit := range []int{1, 2, 100} {
		if got := list(branch.Key, limit); !reflect.DeepEqual(got, want) {
			t.Fatalf("OverlayRows(limit %d) = %v, want %v", limit, ovPaths(got), ovPaths(want))
		}
	}
	tombs := 0
	for _, r := range list(branch.Key, 2) {
		if r.Status == store.FileTombstone {
			tombs++
		}
	}
	if tombs != 2 {
		t.Fatalf("OverlayRows has %d tombstones, want 2", tombs)
	}
	if got := list(wt.Key, 5); len(got) != 0 {
		t.Fatalf("an empty overlay has rows: %v", ovPaths(got))
	}
	if got := list(def.Key, 4); len(got) != len(base) {
		t.Fatalf("a full snapshot lists %d rows, want %d", len(got), len(base))
	}
	_, _, err := f.Reader.OverlayRows(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "OverlayRows of an unknown snapshot")
	_, _, err = f.Reader.OverlayRows(t.Context(), branch.Key, store.Page{Cursor: "bogus"})
	IsErr(t, err, store.ErrInvalidCursor, "OverlayRows with a bad cursor")
	_, c, err := f.Reader.OverlayRows(t.Context(), branch.Key, store.Page{Limit: 1})
	NoErr(t, err, "OverlayRows")
	_, _, err = f.Reader.SnapshotsByKind(t.Context(), store.SnapshotBranch, store.Page{Cursor: c})
	IsErr(t, err, store.ErrInvalidCursor, "an overlay cursor given to SnapshotsByKind")
}

func ovByKind(t *testing.T, f *OverlayFixture) {
	def, branch, wt := ovSetup(t, f)
	other := store.Snapshot{
		Key: store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/aaa"}, Tip: IdxOID(t, 1), Base: &def.Key,
		State: store.SnapshotReady, LastUsedAt: Epoch.Add(3 * time.Minute),
	}
	idxUpdate(t, f.idx(), "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(other) })
	kind := func(k store.SnapshotKind, limit int) []store.Snapshot {
		return idxAll(t, limit, func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
			return f.Reader.SnapshotsByKind(t.Context(), k, p)
		})
	}
	var names []string
	for _, limit := range []int{1, 10} {
		names = nil
		list := kind(store.SnapshotBranch, limit)
		for i := range list {
			names = append(names, list[i].Key.Name)
		}
		if want := []string{"refs/heads/aaa", "refs/heads/feature", "refs/heads/main"}; !slices.Equal(names, want) {
			t.Fatalf("branches (limit %d) = %v, want %v", limit, names, want)
		}
	}
	got := kind(store.SnapshotBranch, 10)
	if got[1].Key != branch.Key || got[1].Base == nil || *got[1].Base != def.Key || !got[2].Default {
		t.Fatalf("SnapshotsByKind rows = %+v", got)
	}
	if ws := kind(store.SnapshotWorktree, 10); len(ws) != 1 || ws[0].Key != wt.Key {
		t.Fatalf("worktrees = %+v", ws)
	}
	if cs := kind(store.SnapshotCommit, 10); len(cs) != 0 {
		t.Fatalf("commits = %+v", cs)
	}
	_, _, err := f.Reader.SnapshotsByKind(t.Context(), "tag", store.Page{})
	if err == nil {
		t.Fatal("an unknown kind was accepted")
	}
}

// ovContents stores contents 1..n (ctRecord: 4 links each) and returns them.
func ovContents(t *testing.T, f *OverlayFixture, n int) []store.ContentRecord {
	t.Helper()
	var recs []store.ContentRecord
	for i := 1; i <= n; i++ {
		recs = append(recs, ctRecord(t, i))
	}
	ctPut(t, &f.Content, recs...)
	return recs
}

func ovRes(oid core.ContentOID, ordinal int, status store.LinkStatus) store.LinkResolution {
	return store.LinkResolution{Link: store.LinkKey{ContentOID: oid, Ordinal: ordinal}, Status: status}
}

func ovReplace(t *testing.T, f *OverlayFixture, key store.SnapshotKey, oid core.ContentOID, res ...store.LinkResolution) {
	t.Helper()
	NoErr(t, f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error {
		return tx.ReplaceResolutions(key, oid, res)
	}), "ReplaceResolutions")
}

func ovAllRes(t *testing.T, f *OverlayFixture, key store.SnapshotKey, limit int) []store.LinkResolution {
	return idxAll(t, limit, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return f.LinkReader.Resolutions(t.Context(), key, p)
	})
}

func ovEviction(t *testing.T, f *OverlayFixture) {
	def, branch, wt := ovSetup(t, f)
	recs := ovContents(t, f, 2)
	ovPut(t, f, def.Key, ovBaseFiles(t)...)
	ovPut(t, f, branch.Key, ovOverlayFiles(t)...)
	ovReplace(t, f, branch.Key, recs[0].OID, ovRes(recs[0].OID, 0, store.LinkOK), ovRes(recs[0].OID, 3, store.LinkMissingAnchor))
	ovReplace(t, f, def.Key, recs[0].OID, ovRes(recs[0].OID, 0, store.LinkOK))
	NoErr(t, f.Content.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.ReplaceFacts(branch.Key, []store.FactRecord{{Key: "k", Value: "v", SourcePath: "package.json", RuleID: "r@1"}})
	}), "ReplaceFacts")
	mark := idxFeed(t, f.idx())
	del := func(key store.SnapshotKey) error {
		return f.Writer.Update(t.Context(), func(tx store.OverlayTx) error { return tx.DeleteSnapshot(key) })
	}
	NoErr(t, del(branch.Key), "DeleteSnapshot")
	rows := mark()
	idxWantFeed(t, f.idx(), rows, "snapshot", "branch:refs/heads/feature", "branch:refs/heads/feature", store.OpDelete)
	idxWantFeed(t, f.idx(), rows, "facts", "branch:refs/heads/feature", "branch:refs/heads/feature", store.OpDelete)
	snaps := idxAll(t, 10, func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return f.Content.Index.Reader.Snapshots(t.Context(), p)
	})
	if len(snaps) != 2 {
		t.Fatalf("%d snapshots after eviction, want 2", len(snaps))
	}
	_, _, err := f.Reader.OverlayRows(t.Context(), branch.Key, store.Page{})
	IsErr(t, err, store.ErrNotFound, "OverlayRows after eviction")
	_, _, err = f.LinkReader.Resolutions(t.Context(), branch.Key, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Resolutions after eviction")
	IsErr(t, del(branch.Key), store.ErrNotFound, "DeleteSnapshot twice")
	// The default snapshot and its overlay-free siblings are untouched.
	if got := ovAllRes(t, f, def.Key, 10); len(got) != 1 {
		t.Fatalf("the default snapshot's resolutions = %+v", got)
	}
	if got := ovEffectiveOf(t, f, wt.Key); len(got) != len(ovBaseFiles(t)) {
		t.Fatalf("the worktree overlay shows %d files", len(got))
	}
	// A snapshot created again under the same key starts empty: nothing the cascade should have removed is left.
	idxUpdate(t, f.idx(), "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(branch) })
	if got := ovAllRes(t, f, branch.Key, 10); len(got) != 0 {
		t.Fatalf("a re-created snapshot has resolutions: %+v", got)
	}
	rowsAgain := idxAll(t, 10, func(p store.Page) ([]store.SnapshotFile, store.Cursor, error) {
		return f.Reader.OverlayRows(t.Context(), branch.Key, p)
	})
	if len(rowsAgain) != 0 {
		t.Fatalf("a re-created snapshot has files: %v", ovPaths(rowsAgain))
	}
	facts := idxAll(t, 10, func(p store.Page) ([]store.FactRecord, store.Cursor, error) {
		return f.Content.Reader.Facts(t.Context(), branch.Key, p)
	})
	if len(facts) != 0 {
		t.Fatalf("a re-created snapshot has facts: %+v", facts)
	}
}

func ovInUse(t *testing.T, f *OverlayFixture) {
	def, branch, _ := ovSetup(t, f)
	del := func(key store.SnapshotKey) error {
		return f.Writer.Update(t.Context(), func(tx store.OverlayTx) error { return tx.DeleteSnapshot(key) })
	}
	mark := idxFeed(t, f.idx())
	IsErr(t, del(def.Key), store.ErrSnapshotInUse, "DeleteSnapshot of a base")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a refused eviction left %d feed rows", len(rows))
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.OverlayTx) error {
		return errors.Join(tx.DeleteSnapshot(branch.Key), tx.DeleteSnapshot(store.SnapshotKey{Kind: store.SnapshotWorktree, Name: "/work/wt"}))
	}), "DeleteSnapshot of the overlays")
	NoErr(t, del(def.Key), "DeleteSnapshot of the base once nothing overlays it")
	rows := mark()
	idxWantFeed(t, f.idx(), rows, "snapshot", "branch:refs/heads/main", "primary", store.OpDelete) // the default is view primary
}

func ovTouch(t *testing.T, f *OverlayFixture) {
	_, branch, _ := ovSetup(t, f)
	mark := idxFeed(t, f.idx())
	at := Epoch.Add(5 * time.Hour)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.OverlayTx) error { return tx.TouchSnapshot(branch.Key, at) }), "TouchSnapshot")
	got := idxAll(t, 10, func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return f.Reader.SnapshotsByKind(t.Context(), store.SnapshotBranch, p)
	})
	if i := slices.IndexFunc(got, func(s store.Snapshot) bool { return s.Key == branch.Key }); i < 0 || !got[i].LastUsedAt.Equal(at) {
		t.Fatalf("LastUsedAt after TouchSnapshot = %+v", got)
	}
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("TouchSnapshot wrote %d feed rows, want none", len(rows))
	}
	err := f.Writer.Update(t.Context(), func(tx store.OverlayTx) error {
		return tx.TouchSnapshot(store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, at)
	})
	IsErr(t, err, store.ErrNotFound, "TouchSnapshot of an unknown snapshot")
}

func ovResolutions(t *testing.T, f *OverlayFixture) {
	def, branch, _ := ovSetup(t, f)
	recs := ovContents(t, f, 2)
	a, b := recs[0].OID, recs[1].OID
	doc, err := core.ParseDocUID("d_" + "abcdefghijklmnopqrst")
	NoErr(t, err, "DocUID")
	full := []store.LinkResolution{
		{
			Link: store.LinkKey{ContentOID: a, Ordinal: 0}, Status: store.LinkOK, TargetDoc: doc,
			TargetFile: idxPath(t, "docs/a.md"),
		},
		{Link: store.LinkKey{ContentOID: a, Ordinal: 1}, Status: store.LinkAmbiguous, Candidates: []string{"x/b.md", "y/b.md"}},
		{Link: store.LinkKey{ContentOID: a, Ordinal: 2}, Status: store.LinkExternalUnchecked},
		{
			Link: store.LinkKey{ContentOID: a, Ordinal: 3}, Status: store.LinkMissingFile, RenamedTo: idxPath(t, "docs/new.md"),
			TargetSymbolKey: "go:pkg.Run",
		},
	}
	ovReplace(t, f, branch.Key, a, full[3], full[1], full[0], full[2]) // any order
	ovReplace(t, f, branch.Key, b, ovRes(b, 1, store.LinkCaseMismatch))
	ovReplace(t, f, def.Key, a, ovRes(a, 0, store.LinkOKNotCheckedOut))
	forA := idxAll(t, 3, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return f.LinkReader.ResolutionsFor(t.Context(), branch.Key, a, p)
	})
	if !reflect.DeepEqual(forA, full) {
		t.Fatalf("ResolutionsFor = %+v\nwant %+v", forA, full)
	}
	if all := ovAllRes(t, f, branch.Key, 2); len(all) != 5 {
		t.Fatalf("Resolutions has %d rows, want 5", len(all))
	}
	// Replace: fewer rows, all cleared of the old ones; other contents and snapshots are untouched.
	ovReplace(t, f, branch.Key, a, ovRes(a, 2, store.LinkExternalOK))
	got := idxAll(t, 10, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return f.LinkReader.ResolutionsFor(t.Context(), branch.Key, a, p)
	})
	if want := []store.LinkResolution{ovRes(a, 2, store.LinkExternalOK)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after replace: %+v, want %+v", got, want)
	}
	if all := ovAllRes(t, f, branch.Key, 10); len(all) != 2 {
		t.Fatalf("Resolutions after replace has %d rows, want 2", len(all))
	}
	if all := ovAllRes(t, f, def.Key, 10); len(all) != 1 || all[0].Status != store.LinkOKNotCheckedOut {
		t.Fatalf("the default snapshot's resolutions = %+v", all)
	}
	NoErr(t, f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error { return tx.DeleteResolutions(branch.Key, a) }), "DeleteResolutions")
	NoErr(t, f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error { return tx.DeleteResolutions(branch.Key, a) }), "DeleteResolutions again")
	if all := ovAllRes(t, f, branch.Key, 10); len(all) != 1 || all[0].Link.ContentOID != b {
		t.Fatalf("Resolutions after delete = %+v", all)
	}
	ovReplace(t, f, branch.Key, b) // an empty set clears
	if all := ovAllRes(t, f, branch.Key, 10); len(all) != 0 {
		t.Fatalf("Resolutions after an empty replace = %+v", all)
	}
	// Re-extracting a content drops its links, and their resolutions with them.
	ovReplace(t, f, def.Key, a, ovRes(a, 0, store.LinkOK))
	ctPut(t, &f.Content, recs[0])
	if all := ovAllRes(t, f, def.Key, 10); len(all) != 0 {
		t.Fatalf("resolutions of a re-extracted content survived: %+v", all)
	}
	_, _, err = f.LinkReader.ResolutionsFor(t.Context(), branch.Key, ctOID(t, 99), store.Page{})
	IsErr(t, err, store.ErrNotFound, "ResolutionsFor of an unknown content")
	_, _, err = f.LinkReader.Resolutions(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Resolutions of an unknown snapshot")
}

func ovResolutionsPaged(t *testing.T, f *OverlayFixture) {
	_, branch, _ := ovSetup(t, f)
	var recs []store.ContentRecord
	for i := 1; i <= 3; i++ {
		r := ctRecord(t, i)
		r.Links = nil
		for j := range 700 {
			r.Links = append(r.Links, ctLink(j, "inline", fmt.Sprintf("docs/t%d.md", j%3)))
		}
		recs = append(recs, r)
	}
	ctPut(t, &f.Content, recs...)
	var want []store.LinkKey
	for i := range recs {
		var res []store.LinkResolution
		for j := range 700 {
			if j%2 == 0 {
				res = append(res, ovRes(recs[i].OID, j, store.LinkOK))
				want = append(want, store.LinkKey{ContentOID: recs[i].OID, Ordinal: j})
			}
		}
		ovReplace(t, f, branch.Key, recs[i].OID, res...)
	}
	slices.SortStableFunc(want, func(a, b store.LinkKey) int {
		if c := a.ContentOID.Compare(b.ContentOID); c != 0 {
			return c
		}
		return a.Ordinal - b.Ordinal
	})
	for _, limit := range []int{97, 1000} {
		got := ovAllRes(t, f, branch.Key, limit)
		keys := make([]store.LinkKey, len(got))
		for i := range got {
			keys[i] = got[i].Link
		}
		if !slices.Equal(keys, want) {
			t.Fatalf("Resolutions(limit %d) returned %d rows in a different order than %d expected", limit, len(keys), len(want))
		}
	}
	oneContent := idxAll(t, 100, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return f.LinkReader.ResolutionsFor(t.Context(), branch.Key, recs[1].OID, p)
	})
	if len(oneContent) != 350 || oneContent[1].Link.Ordinal != 2 {
		t.Fatalf("ResolutionsFor returned %d rows", len(oneContent))
	}
	_, _, err := f.LinkReader.Resolutions(t.Context(), branch.Key, store.Page{Cursor: "bogus"})
	IsErr(t, err, store.ErrInvalidCursor, "Resolutions with a bad cursor")
	_, c, err := f.LinkReader.Resolutions(t.Context(), branch.Key, store.Page{Limit: 5})
	NoErr(t, err, "Resolutions")
	_, _, err = f.LinkReader.ResolutionsFor(t.Context(), branch.Key, recs[0].OID, store.Page{Cursor: c})
	IsErr(t, err, store.ErrInvalidCursor, "a Resolutions cursor given to ResolutionsFor")
	_, _, err = f.LinkReader.InboundSources(t.Context(), branch.Key, "docs/t0.md", store.Page{Cursor: c})
	IsErr(t, err, store.ErrInvalidCursor, "a Resolutions cursor given to InboundSources")
}

func ovInbound(t *testing.T, f *OverlayFixture) {
	def, branch, _ := ovSetup(t, f)
	recs := ovContents(t, f, 3) // links 0 and 3 are written as docs/a.md and link 1 as docs/b.md, in each
	a, b, c := recs[0].OID, recs[1].OID, recs[2].OID
	res := func(oid core.ContentOID, ordinal int, status store.LinkStatus, target string) store.LinkResolution {
		r := ovRes(oid, ordinal, status)
		r.TargetFile = idxPath(t, target)
		return r
	}
	// In the branch: a resolved a link to docs/a.md and b one to docs/b.md; c resolved nothing to either. A stored
	// link's target is as written (relative to wherever its content sits), so only resolutions count: b's links
	// written as docs/a.md do not make b inbound to docs/a.md here.
	ovReplace(t, f, branch.Key, a, res(a, 0, store.LinkOK, "docs/a.md"))
	ovReplace(t, f, branch.Key, b, res(b, 1, store.LinkOK, "docs/b.md"))
	// A link that resolved to a missing file names the path it looked for: inbound to that path.
	ovReplace(t, f, def.Key, c, res(c, 1, store.LinkMissingFile, "docs/b.md"))
	inbound := func(key store.SnapshotKey, p string, limit int) []core.ContentOID {
		return idxAll(t, limit, func(pg store.Page) ([]core.ContentOID, store.Cursor, error) {
			return f.LinkReader.InboundSources(t.Context(), key, p, pg)
		})
	}
	for _, limit := range []int{1, 10} {
		if got := inbound(branch.Key, "docs/a.md", limit); !slices.Equal(got, []core.ContentOID{a}) {
			t.Fatalf("InboundSources(docs/a.md, limit %d) = %v, want [%v]", limit, got, a)
		}
		if got := inbound(branch.Key, "docs/b.md", limit); !slices.Equal(got, []core.ContentOID{b}) {
			t.Fatalf("InboundSources(docs/b.md, limit %d) = %v, want [%v]", limit, got, b)
		}
	}
	if got := inbound(branch.Key, "docs/none.md", 10); len(got) != 0 {
		t.Fatalf("InboundSources(docs/none.md) = %v", got)
	}
	// c has resolutions only in the default snapshot: it is inbound there, and not in the branch.
	if got := inbound(def.Key, "docs/b.md", 10); !slices.Equal(got, []core.ContentOID{c}) {
		t.Fatalf("InboundSources in the default snapshot = %v, want [%v]", got, c)
	}
	// The match ignores ASCII case: a case_mismatch resolution names the existing file (docs/Sub/X.md) and is found
	// from the path the link wrote (docs/sub/x.md) when that file appears.
	ovReplace(t, f, branch.Key, c, res(c, 2, store.LinkCaseMismatch, "docs/Sub/X.md"))
	if got := inbound(branch.Key, "docs/sub/x.md", 10); !slices.Equal(got, []core.ContentOID{c}) {
		t.Fatalf("InboundSources ignoring case = %v, want [%v]", got, c)
	}
	_, _, err := f.LinkReader.InboundSources(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, "a.md", store.Page{})
	IsErr(t, err, store.ErrNotFound, "InboundSources of an unknown snapshot")
}

func ovResolutionFeed(t *testing.T, f *OverlayFixture) {
	def, branch, _ := ovSetup(t, f)
	recs := ovContents(t, f, 2)
	a, b := recs[0].OID, recs[1].OID
	mark := idxFeed(t, f.idx())
	ovReplace(t, f, branch.Key, a, ovRes(a, 0, store.LinkOK))
	ovReplace(t, f, def.Key, a, ovRes(a, 0, store.LinkOK), ovRes(a, 1, store.LinkMissingFile))
	rows := mark()
	if len(rows) != 2 {
		t.Fatalf("2 replaces wrote %d feed rows, want 2: %+v", len(rows), rows)
	}
	idxWantFeed(t, f.idx(), rows, "link_resolutions", a.String(), "branch:refs/heads/feature", store.OpUpsert)
	idxWantFeed(t, f.idx(), rows, "link_resolutions", a.String(), "primary", store.OpUpsert)
	if rows[0].ContentHash == "" || rows[0].ContentHash == rows[1].ContentHash {
		t.Fatalf("content hashes %q, %q", rows[0].ContentHash, rows[1].ContentHash)
	}
	mark = idxFeed(t, f.idx())
	NoErr(t, f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error {
		return errors.Join(tx.DeleteResolutions(branch.Key, a), tx.ReplaceResolutions(branch.Key, b, nil))
	}), "delete")
	rows = mark()
	idxWantFeed(t, f.idx(), rows, "link_resolutions", a.String(), "branch:refs/heads/feature", store.OpDelete)
	idxWantFeed(t, f.idx(), rows, "link_resolutions", b.String(), "branch:refs/heads/feature", store.OpDelete)
}

func ovRollback(t *testing.T, f *OverlayFixture) {
	_, branch, _ := ovSetup(t, f)
	recs := ovContents(t, f, 1)
	a := recs[0].OID
	mark := idxFeed(t, f.idx())
	unknown := ctOID(t, 99)
	// The second step fails when applied, in the same unit as the first.
	err := f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error {
		return errors.Join(tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, 0, store.LinkOK)}),
			tx.ReplaceResolutions(branch.Key, unknown, []store.LinkResolution{ovRes(unknown, 0, store.LinkOK)}))
	})
	IsErr(t, err, store.ErrNotFound, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a rolled-back unit left %d feed rows", len(rows))
	}
	if all := ovAllRes(t, f, branch.Key, 10); len(all) != 0 {
		t.Fatalf("a rolled-back unit left resolutions: %+v", all)
	}
	// An ordinal beyond the content's links fails the unit.
	err = f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error {
		return tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, 0, store.LinkOK), ovRes(a, 4, store.LinkOK)})
	})
	if err == nil {
		t.Fatal("a resolution of a link the content does not have was accepted")
	}
	if rows := mark(); len(rows) != 0 || len(ovAllRes(t, f, branch.Key, 10)) != 0 {
		t.Fatalf("a failed unit left feed rows or resolutions: %+v", rows)
	}
	// A function that fails writes nothing.
	boom := errors.New("boom")
	err = f.Links.Update(t.Context(), func(tx store.LinkResolutionTx) error {
		NoErr(t, tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, 0, store.LinkOK)}), "ReplaceResolutions")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a failed function left %d feed rows", len(rows))
	}
	// An eviction that fails writes nothing either.
	err = f.Writer.Update(t.Context(), func(tx store.OverlayTx) error {
		return errors.Join(tx.DeleteSnapshot(branch.Key), tx.DeleteSnapshot(store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}))
	})
	IsErr(t, err, store.ErrNotFound, "DeleteSnapshot")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a rolled-back eviction left %d feed rows", len(rows))
	}
	if _, _, err := f.Reader.OverlayRows(t.Context(), branch.Key, store.Page{}); err != nil {
		t.Fatalf("a rolled-back eviction removed the snapshot: %v", err)
	}
}

func ovInvalid(t *testing.T, f *OverlayFixture) {
	_, branch, _ := ovSetup(t, f)
	recs := ovContents(t, f, 2)
	a, b := recs[0].OID, recs[1].OID
	link := func(fn func(tx store.LinkResolutionTx) error) error {
		return f.Links.Update(t.Context(), fn)
	}
	cases := map[string]error{
		"unknown status": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, 0, "dead")})
		}),
		"empty status": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, 0, "")})
		}),
		"other content": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(b, 0, store.LinkOK)})
		}),
		"negative ordinal": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, -1, store.LinkOK)})
		}),
		"duplicate ordinal": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(branch.Key, a, []store.LinkResolution{ovRes(a, 1, store.LinkOK), ovRes(a, 1, store.LinkOK)})
		}),
		"no content": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(branch.Key, core.ContentOID{}, nil)
		}),
		"bad kind": link(func(tx store.LinkResolutionTx) error {
			return tx.ReplaceResolutions(store.SnapshotKey{Kind: "tag", Name: "x"}, a, nil)
		}),
		"branch without a name": link(func(tx store.LinkResolutionTx) error {
			return tx.DeleteResolutions(store.SnapshotKey{Kind: store.SnapshotBranch}, a)
		}),
		"touch without a time": f.Writer.Update(t.Context(), func(tx store.OverlayTx) error { return tx.TouchSnapshot(branch.Key, time.Time{}) }),
		"delete a bad kind": f.Writer.Update(t.Context(), func(tx store.OverlayTx) error {
			return tx.DeleteSnapshot(store.SnapshotKey{Kind: "tag", Name: "x"})
		}),
	}
	for name, err := range cases {
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if all := ovAllRes(t, f, branch.Key, 10); len(all) != 0 {
		t.Fatalf("invalid writes stored %+v", all)
	}
}
