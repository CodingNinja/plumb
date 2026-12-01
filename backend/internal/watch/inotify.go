package watch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// inotify mask bits from <linux/inotify.h>. They are spelled out here so the translator builds and is tested on
// every OS; inotify_linux.go checks them against golang.org/x/sys/unix at compile time.
const (
	inModify     = 0x00000002
	inAttrib     = 0x00000004
	inCloseWrite = 0x00000008
	inMovedFrom  = 0x00000040
	inMovedTo    = 0x00000080
	inCreate     = 0x00000100
	inDelete     = 0x00000200
	inDeleteSelf = 0x00000400
	inMoveSelf   = 0x00000800
	inUnmount    = 0x00002000
	inQOverflow  = 0x00004000
	inIgnored    = 0x00008000
	inOnlyDir    = 0x01000000
	inDontFollow = 0x02000000
	inExclUnlink = 0x04000000
	inIsDir      = 0x40000000
)

// inotifyMask is what every directory watch asks for.
const inotifyMask = inModify | inAttrib | inCloseWrite | inMovedFrom | inMovedTo | inCreate | inDelete |
	inDeleteSelf | inMoveSelf | inOnlyDir | inDontFollow | inExclUnlink

// inotifyHeader is sizeof(struct inotify_event) without the name.
const inotifyHeader = 16

var errInotifyShort = errors.New("watch: truncated inotify record")

// inotifyRecord is one struct inotify_event.
type inotifyRecord struct {
	wd     int32
	mask   uint32
	cookie uint32
	name   string
}

// parseInotify decodes the records of one read(2) on an inotify fd (native byte order; every target is
// little-endian, but NativeEndian keeps that an assumption of the CPU, not of this code).
func parseInotify(buf []byte) ([]inotifyRecord, error) {
	var out []inotifyRecord
	for len(buf) > 0 {
		if len(buf) < inotifyHeader {
			return out, fmt.Errorf("%w: %d header bytes", errInotifyShort, len(buf))
		}
		n := binary.NativeEndian.Uint32(buf[12:16])
		if int(n) > len(buf)-inotifyHeader {
			return out, fmt.Errorf("%w: name of %d bytes, %d left", errInotifyShort, n, len(buf)-inotifyHeader)
		}
		r := inotifyRecord{
			wd:     int32(binary.NativeEndian.Uint32(buf[0:4])), //nolint:gosec // G115: the kernel's int wd, bit for bit
			mask:   binary.NativeEndian.Uint32(buf[4:8]),
			cookie: binary.NativeEndian.Uint32(buf[8:12]),
		}
		name := buf[inotifyHeader : inotifyHeader+int(n)]
		if i := strings.IndexByte(string(name), 0); i >= 0 {
			name = name[:i]
		}
		r.name = string(name)
		out = append(out, r)
		buf = buf[inotifyHeader+int(n):]
	}
	return out, nil
}

// inotifyTree maps watch descriptors to directories and turns records into Events. It does no system calls: the
// Linux backend passes it an add function and executes the watch removals it returns.
type inotifyTree struct {
	roots      []string
	rootWDs    map[int32]string
	dirs       map[int32]string
	exclusions []string
}

func newInotifyTree(roots, exclusions []string) *inotifyTree {
	return &inotifyTree{
		roots:      roots,
		rootWDs:    make(map[int32]string),
		dirs:       make(map[int32]string),
		exclusions: exclusions,
	}
}

// addFunc adds an inotify watch for one directory and returns its descriptor.
type addFunc func(dir string) (int32, error)

// watchTree adds watches for dir and every directory below it, skipping exclusions. A directory that cannot be
// watched (it vanished, or the watch limit is reached) becomes a MustScanSubDirs|UserDropped event.
func (t *inotifyTree) watchTree(dir string, root bool, add addFunc) []Event {
	var evs []Event
	walkErr := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			evs = append(evs, Event{Path: p, Flags: MustScanSubDirs | UserDropped})
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if excluded(p, t.exclusions) {
			return filepath.SkipDir
		}
		wd, err := add(p)
		if err != nil {
			if root && p == dir {
				evs = append(evs, Event{Path: p, Flags: RootChanged})
				return filepath.SkipDir
			}
			evs = append(evs, Event{Path: p, Flags: MustScanSubDirs | UserDropped})
			return filepath.SkipDir
		}
		t.dirs[wd] = p
		if root && p == dir {
			t.rootWDs[wd] = p
		}
		return nil
	})
	if walkErr != nil {
		flags := MustScanSubDirs | UserDropped
		if root {
			flags = RootChanged
		}
		evs = append(evs, Event{Path: dir, Flags: flags})
	}
	return evs
}

// forget drops every watch at or under dir and returns their descriptors for inotify_rm_watch.
func (t *inotifyTree) forget(dir string) []int32 {
	var wds []int32
	for wd, p := range t.dirs {
		if under(p, dir) {
			wds = append(wds, wd)
			delete(t.dirs, wd)
		}
	}
	slices.Sort(wds)
	return wds
}

// move rewrites the paths of watches under from to sit under to (a directory renamed inside the tree keeps its
// watches; inotify follows the inode).
func (t *inotifyTree) move(from, to string) {
	for wd, p := range t.dirs {
		if under(p, from) {
			t.dirs[wd] = to + p[len(from):]
		}
	}
}

// translate turns one read's records into events. New directories are watched through add; it returns the
// descriptors of directories that left the tree, for the caller to remove.
func (t *inotifyTree) translate(recs []inotifyRecord, add addFunc) (evs []Event, gone []int32) {
	movedDirs := map[uint32]string{}
	for _, r := range recs {
		if r.mask&inQOverflow != 0 {
			for _, root := range t.roots {
				evs = append(evs, Event{Path: root, Flags: KernelDropped | MustScanSubDirs})
			}
			continue
		}
		dir, ok := t.dirs[r.wd]
		if !ok {
			continue // a descriptor we already forgot
		}
		if r.mask&inIgnored != 0 {
			delete(t.dirs, r.wd)
			continue
		}
		if r.name == "" {
			evs = append(evs, t.selfEvent(r, dir)...)
			continue
		}
		p := filepath.Join(dir, r.name)
		if excluded(p, t.exclusions) {
			continue
		}
		e, more := t.itemEvent(r, p, movedDirs, add)
		evs = append(evs, e)
		evs = append(evs, more...)
	}
	// A directory moved out with no matching IN_MOVED_TO in this read has left the tree.
	for _, cookie := range slices.Sorted(maps.Keys(movedDirs)) {
		gone = append(gone, t.forget(movedDirs[cookie])...)
	}
	return evs, gone
}

// selfEvent handles events on a watched directory itself (no name).
func (t *inotifyTree) selfEvent(r inotifyRecord, dir string) []Event {
	_, isRoot := t.rootWDs[r.wd]
	switch {
	case r.mask&inUnmount != 0:
		return []Event{{Path: dir, Flags: Unmount | MustScanSubDirs | ItemIsDir}}
	case isRoot && r.mask&(inDeleteSelf|inMoveSelf) != 0:
		return []Event{{Path: dir, Flags: RootChanged | ItemIsDir}}
	default:
		// Other directories report their own deletion and moves through their parent's watch.
		return nil
	}
}

// itemEvent translates one named record; more holds events from watching a directory that entered the tree.
func (t *inotifyTree) itemEvent(r inotifyRecord, p string, movedDirs map[uint32]string, add addFunc) (
	e Event, more []Event,
) {
	isDir := r.mask&inIsDir != 0
	e = Event{Path: p, Flags: ItemIsFile}
	if isDir {
		e.Flags = ItemIsDir
	}
	if r.mask&inCreate != 0 {
		e.Flags |= ItemCreated
		if isDir {
			// Entries made before the new watch was in place produce no events: reconcile the new subtree.
			e.Flags |= MustScanSubDirs
			more = t.watchTree(p, false, add)
		}
	}
	if r.mask&inDelete != 0 {
		e.Flags |= ItemRemoved
	}
	if r.mask&(inModify|inCloseWrite) != 0 {
		e.Flags |= ItemModified
	}
	if r.mask&inAttrib != 0 {
		e.Flags |= ItemInodeMetaMod
	}
	if r.mask&(inMovedFrom|inMovedTo) != 0 {
		e.Flags |= ItemRenamed
		e.RenameKey = uint64(r.cookie)
	}
	if isDir && r.mask&inMovedFrom != 0 {
		movedDirs[r.cookie] = p
	}
	if isDir && r.mask&inMovedTo != 0 {
		if from, ok := movedDirs[r.cookie]; ok {
			delete(movedDirs, r.cookie)
			t.move(from, p)
		} else {
			// Moved in from outside the tree: watch it and reconcile it.
			e.Flags |= MustScanSubDirs
			more = t.watchTree(p, false, add)
		}
	}
	return e, more
}
