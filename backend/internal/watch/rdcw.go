package watch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// FILE_ACTION_* values from winnt.h; rdcw_windows.go checks them against golang.org/x/sys/windows at compile time.
const (
	fileActionAdded      = 1
	fileActionRemoved    = 2
	fileActionModified   = 3
	fileActionRenamedOld = 4
	fileActionRenamedNew = 5
	fileNotifyInfoHeader = 12 // NextEntryOffset, Action, FileNameLength
)

var errRDCWShort = errors.New("watch: truncated FILE_NOTIFY_INFORMATION record")

// rdcwRecord is one FILE_NOTIFY_INFORMATION entry.
type rdcwRecord struct {
	action uint32
	name   string // relative to the watched root, with the OS separator
}

// parseRDCW decodes the FILE_NOTIFY_INFORMATION chain ReadDirectoryChangesW wrote into buf (little-endian, names in
// UTF-16 with backslashes).
func parseRDCW(buf []byte) ([]rdcwRecord, error) {
	var out []rdcwRecord
	for off := 0; ; {
		if len(buf)-off < fileNotifyInfoHeader {
			return out, fmt.Errorf("%w: %d header bytes at %d", errRDCWShort, len(buf)-off, off)
		}
		rec := buf[off:]
		next := binary.LittleEndian.Uint32(rec[0:4])
		action := binary.LittleEndian.Uint32(rec[4:8])
		n := binary.LittleEndian.Uint32(rec[8:12])
		if int(n) > len(rec)-fileNotifyInfoHeader || n%2 != 0 {
			return out, fmt.Errorf("%w: name of %d bytes at %d", errRDCWShort, n, off)
		}
		units := make([]uint16, n/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(rec[fileNotifyInfoHeader+2*i:])
		}
		name := strings.ReplaceAll(string(utf16.Decode(units)), `\`, string(filepath.Separator))
		out = append(out, rdcwRecord{action: action, name: name})
		if next == 0 {
			return out, nil
		}
		if uint64(next) < fileNotifyInfoHeader || uint64(off)+uint64(next) > uint64(len(buf)) {
			return out, fmt.Errorf("%w: next entry offset %d at %d", errRDCWShort, next, off)
		}
		off += int(next)
	}
}

// rdcwTranslator turns the records of one root into events. It keeps the rename counter across reads, because an
// old name can end one buffer and its new name start the next.
type rdcwTranslator struct {
	root       string
	exclusions []string
	renames    uint64
	oldPending bool
}

func (t *rdcwTranslator) translate(recs []rdcwRecord) []Event {
	evs := make([]Event, 0, len(recs))
	for _, r := range recs {
		p := filepath.Join(t.root, r.name)
		var e Event
		switch r.action {
		case fileActionAdded:
			e = Event{Path: p, Flags: ItemCreated}
		case fileActionRemoved:
			e = Event{Path: p, Flags: ItemRemoved}
		case fileActionModified:
			// RDCW also reports directories whose entries changed; the consumer filters by type.
			e = Event{Path: p, Flags: ItemModified}
		case fileActionRenamedOld:
			t.renames++
			t.oldPending = true
			e = Event{Path: p, Flags: ItemRenamed, RenameKey: t.renames}
		case fileActionRenamedNew:
			if !t.oldPending {
				t.renames++ // a new name without its old half: still a rename, with a key of its own
			}
			t.oldPending = false
			e = Event{Path: p, Flags: ItemRenamed, RenameKey: t.renames}
		default:
			continue // actions newer than this code
		}
		if r.action != fileActionRenamedOld && r.action != fileActionRenamedNew {
			t.oldPending = false
		}
		if excluded(p, t.exclusions) {
			continue
		}
		evs = append(evs, e)
	}
	return evs
}

// overflow is what a zero-byte completion or ERROR_NOTIFY_ENUM_DIR means: the buffer overflowed and the list of
// changes is lost.
func (t *rdcwTranslator) overflow() []Event {
	t.oldPending = false
	return []Event{{Path: t.root, Flags: KernelDropped | MustScanSubDirs}}
}
