package watch

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// inotifyBytes encodes records the way the kernel lays out struct inotify_event: the name NUL-padded to a multiple
// of 16 bytes (what glibc and the kernel produce on every supported target).
func inotifyBytes(recs ...inotifyRecord) []byte {
	var buf []byte
	for _, r := range recs {
		n := 0
		if r.name != "" {
			n = (len(r.name) + 16) / 16 * 16
		}
		h := make([]byte, inotifyHeader+n)
		binary.NativeEndian.PutUint32(h[0:], uint32(r.wd)) //nolint:gosec // G115: test encoding of the kernel's int
		binary.NativeEndian.PutUint32(h[4:], r.mask)
		binary.NativeEndian.PutUint32(h[8:], r.cookie)
		binary.NativeEndian.PutUint32(h[12:], uint32(n))
		copy(h[inotifyHeader:], r.name)
		buf = append(buf, h...)
	}
	return buf
}

func TestParseInotifyRecordedBuffer(t *testing.T) {
	// One IN_CREATE for "a.md" in wd 1 followed by an IN_Q_OVERFLOW, as read(2) returns them on x86-64/arm64.
	raw := []byte{
		0x01, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00,
		'a', '.', 'm', 'd', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		0xff, 0xff, 0xff, 0xff, 0x00, 0x40, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	if binary.NativeEndian.Uint16([]byte{1, 0}) != 1 {
		t.Skip("recorded buffer is little-endian")
	}
	got, err := parseInotify(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := []inotifyRecord{{wd: 1, mask: inCreate, name: "a.md"}, {wd: -1, mask: inQOverflow}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
	if !slices.Equal(raw, inotifyBytes(want...)) {
		t.Fatal("test encoder disagrees with the recorded layout")
	}
}

func TestParseInotifyTruncated(t *testing.T) {
	full := inotifyBytes(inotifyRecord{wd: 1, mask: inCreate, name: "a.md"})
	for _, cut := range []int{5, inotifyHeader + 3} {
		if _, err := parseInotify(full[:cut]); !errors.Is(err, errInotifyShort) {
			t.Fatalf("cut %d: err %v", cut, err)
		}
	}
}

// fakeTree is a tree over a real temp dir with a fake inotify_add_watch handing out wds from 1.
type fakeTree struct {
	*inotifyTree
	root  string
	next  int32
	added []string
	fail  map[string]bool
}

func newFakeTree(t *testing.T, dirs ...string) *fakeTree {
	t.Helper()
	root := t.TempDir()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ft := &fakeTree{root: root, fail: map[string]bool{}}
	ft.inotifyTree = newInotifyTree([]string{root}, []string{filepath.Join(root, "node_modules")})
	if evs := ft.watchTree(root, true, ft.add); len(evs) != 0 {
		t.Fatalf("initial watch: %v", evs)
	}
	return ft
}

func (f *fakeTree) add(dir string) (int32, error) {
	if f.fail[dir] {
		return 0, errors.New("ENOSPC")
	}
	f.next++
	f.added = append(f.added, dir)
	return f.next, nil
}

func (f *fakeTree) wd(t *testing.T, rel string) int32 {
	t.Helper()
	want := filepath.Join(f.root, rel)
	for wd, p := range f.dirs {
		if p == want {
			return wd
		}
	}
	t.Fatalf("no watch for %s in %v", rel, f.dirs)
	return 0
}

func (f *fakeTree) run(t *testing.T, recs ...inotifyRecord) ([]Event, []int32) {
	t.Helper()
	parsed, err := parseInotify(inotifyBytes(recs...))
	if err != nil {
		t.Fatal(err)
	}
	return f.translate(parsed, f.add)
}

func TestInotifyInitialWatchSkipsExclusions(t *testing.T) {
	ft := newFakeTree(t, "docs/adr", "node_modules/x")
	var rel []string
	for _, p := range ft.added {
		r, _ := filepath.Rel(ft.root, p)
		rel = append(rel, r)
	}
	slices.Sort(rel)
	if !slices.Equal(rel, []string{".", "docs", "docs/adr"}) {
		t.Fatalf("watched %v", rel)
	}
	if len(ft.rootWDs) != 1 {
		t.Fatalf("root wds %v", ft.rootWDs)
	}
}

func TestInotifyFileLifecycle(t *testing.T) {
	ft := newFakeTree(t, "docs")
	docs := ft.wd(t, "docs")
	p := filepath.Join(ft.root, "docs", "a.md")
	evs, gone := ft.run(t,
		inotifyRecord{wd: docs, mask: inCreate, name: "a.md"},
		inotifyRecord{wd: docs, mask: inModify, name: "a.md"},
		inotifyRecord{wd: docs, mask: inCloseWrite, name: "a.md"},
		inotifyRecord{wd: docs, mask: inAttrib, name: "a.md"},
		inotifyRecord{wd: docs, mask: inDelete, name: "a.md"},
	)
	want := []Event{
		{Path: p, Flags: ItemCreated | ItemIsFile},
		{Path: p, Flags: ItemModified | ItemIsFile},
		{Path: p, Flags: ItemModified | ItemIsFile},
		{Path: p, Flags: ItemInodeMetaMod | ItemIsFile},
		{Path: p, Flags: ItemRemoved | ItemIsFile},
	}
	if !slices.Equal(evs, want) || len(gone) != 0 {
		t.Fatalf("got %v gone %v", evs, gone)
	}
}

func TestInotifyFileRenamePairsByCookie(t *testing.T) {
	ft := newFakeTree(t, "docs")
	docs := ft.wd(t, "docs")
	root := ft.wd(t, ".")
	evs, _ := ft.run(t,
		inotifyRecord{wd: docs, mask: inMovedFrom, cookie: 9, name: "old.md"},
		inotifyRecord{wd: root, mask: inMovedTo, cookie: 9, name: "new.md"},
	)
	want := []Event{
		{Path: filepath.Join(ft.root, "docs", "old.md"), Flags: ItemRenamed | ItemIsFile, RenameKey: 9},
		{Path: filepath.Join(ft.root, "new.md"), Flags: ItemRenamed | ItemIsFile, RenameKey: 9},
	}
	if !slices.Equal(evs, want) {
		t.Fatalf("got %v", evs)
	}
}

func TestInotifyNewDirectoryIsWatchedAndRescanned(t *testing.T) {
	ft := newFakeTree(t)
	root := ft.wd(t, ".")
	// The kernel reports the mkdir; by the time we read it, mkdir -p made a child too.
	if err := os.MkdirAll(filepath.Join(ft.root, "new", "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	evs, _ := ft.run(t, inotifyRecord{wd: root, mask: inCreate | inIsDir, name: "new"})
	want := []Event{{Path: filepath.Join(ft.root, "new"), Flags: ItemCreated | ItemIsDir | MustScanSubDirs}}
	if !slices.Equal(evs, want) {
		t.Fatalf("got %v", evs)
	}
	ft.wd(t, "new")
	ft.wd(t, "new/child")
}

func TestInotifyWatchFailureBecomesRescan(t *testing.T) {
	ft := newFakeTree(t)
	root := ft.wd(t, ".")
	newDir := filepath.Join(ft.root, "big")
	if err := os.Mkdir(newDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ft.fail[newDir] = true
	evs, _ := ft.run(t, inotifyRecord{wd: root, mask: inCreate | inIsDir, name: "big"})
	if len(evs) != 2 || evs[1] != (Event{Path: newDir, Flags: MustScanSubDirs | UserDropped}) {
		t.Fatalf("got %v", evs)
	}
}

func TestInotifyDirectoryRenameInsideTreeKeepsWatches(t *testing.T) {
	ft := newFakeTree(t, "a/b")
	root := ft.wd(t, ".")
	b := ft.wd(t, "a/b")
	evs, gone := ft.run(t,
		inotifyRecord{wd: root, mask: inMovedFrom | inIsDir, cookie: 3, name: "a"},
		inotifyRecord{wd: root, mask: inMovedTo | inIsDir, cookie: 3, name: "z"},
		inotifyRecord{wd: b, mask: inCreate, name: "x.md"},
	)
	if len(gone) != 0 {
		t.Fatalf("watches dropped: %v", gone)
	}
	if got := evs[2].Path; got != filepath.Join(ft.root, "z", "b", "x.md") {
		t.Fatalf("event after the move has path %s", got)
	}
	if evs[0].RenameKey != 3 || evs[1].RenameKey != 3 || evs[1].Flags.Any(MustScanSubDirs) {
		t.Fatalf("got %v", evs)
	}
}

func TestInotifyDirectoryMovedOutForgetsWatches(t *testing.T) {
	ft := newFakeTree(t, "a/b", "keep")
	root := ft.wd(t, ".")
	a, b := ft.wd(t, "a"), ft.wd(t, "a/b")
	_, gone := ft.run(t, inotifyRecord{wd: root, mask: inMovedFrom | inIsDir, cookie: 4, name: "a"})
	slices.Sort(gone)
	if !slices.Equal(gone, []int32{a, b}) {
		t.Fatalf("gone %v, want %v", gone, []int32{a, b})
	}
	ft.wd(t, "keep")
	// Later events on a forgotten wd are ignored.
	if evs, _ := ft.run(t, inotifyRecord{wd: b, mask: inCreate, name: "late.md"}); len(evs) != 0 {
		t.Fatalf("got %v", evs)
	}
}

func TestInotifyDirectoryMovedInIsWatched(t *testing.T) {
	ft := newFakeTree(t)
	root := ft.wd(t, ".")
	if err := os.MkdirAll(filepath.Join(ft.root, "in", "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	evs, _ := ft.run(t, inotifyRecord{wd: root, mask: inMovedTo | inIsDir, cookie: 5, name: "in"})
	if len(evs) != 1 || !evs[0].Flags.Has(ItemRenamed|ItemIsDir|MustScanSubDirs) {
		t.Fatalf("got %v", evs)
	}
	ft.wd(t, "in/deep")
}

func TestInotifyOverflowIgnoredRootAndExclusions(t *testing.T) {
	ft := newFakeTree(t, "docs", "node_modules")
	root, docs := ft.wd(t, "."), ft.wd(t, "docs")
	evs, _ := ft.run(t,
		inotifyRecord{wd: -1, mask: inQOverflow},
		inotifyRecord{wd: root, mask: inCreate, name: "node_modules"},
		inotifyRecord{wd: docs, mask: inDeleteSelf},
		inotifyRecord{wd: docs, mask: inIgnored},
		inotifyRecord{wd: docs, mask: inCreate, name: "after.md"},
		inotifyRecord{wd: 99, mask: inCreate, name: "unknown.md"},
		inotifyRecord{wd: root, mask: inMoveSelf},
		inotifyRecord{wd: root, mask: inUnmount},
	)
	want := []Event{
		{Path: ft.root, Flags: KernelDropped | MustScanSubDirs},
		{Path: ft.root, Flags: RootChanged | ItemIsDir},
		{Path: ft.root, Flags: Unmount | MustScanSubDirs | ItemIsDir},
	}
	if !slices.Equal(evs, want) {
		t.Fatalf("got  %v\nwant %v", evs, want)
	}
}

func TestInotifyMissingRoot(t *testing.T) {
	tree := newInotifyTree([]string{"/no/such/root"}, nil)
	evs := tree.watchTree("/no/such/root", true, func(string) (int32, error) { return 1, nil })
	if len(evs) != 1 || evs[0].Flags != RootChanged {
		t.Fatalf("got %v", evs)
	}
}

func TestInotifyMask(t *testing.T) {
	// Directories only, never through symlinks, no events for unlinked-but-open files, and no IN_ACCESS/IN_OPEN noise.
	for _, bit := range []uint32{
		inOnlyDir, inDontFollow, inExclUnlink, inCreate, inDelete, inMovedFrom, inMovedTo,
		inCloseWrite, inModify, inAttrib, inDeleteSelf, inMoveSelf,
	} {
		if inotifyMask&bit == 0 {
			t.Errorf("mask lacks %#x", bit)
		}
	}
	if inotifyMask&(0x1|0x20|0x10) != 0 { // IN_ACCESS, IN_OPEN, IN_CLOSE_NOWRITE
		t.Error("mask asks for read-only noise")
	}
}

func TestInotifyRootWatchFailureReportsRootChanged(t *testing.T) {
	root := t.TempDir()
	ft := &fakeTree{root: root, fail: map[string]bool{root: true}}
	ft.inotifyTree = newInotifyTree([]string{root}, nil)
	evs := ft.watchTree(root, true, ft.add)
	if len(evs) != 1 || evs[0].Path != root || evs[0].Flags != RootChanged {
		t.Fatalf("got %v, want a single RootChanged for the root", evs)
	}
	if len(ft.rootWDs) != 0 {
		t.Fatalf("root wds %v", ft.rootWDs)
	}
}
