package watch

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf16"
)

// rdcwBytes encodes FILE_NOTIFY_INFORMATION records with DWORD-aligned NextEntryOffset, as the kernel writes them.
func rdcwBytes(recs ...rdcwRecord) []byte {
	var buf []byte
	for i, r := range recs {
		units := utf16.Encode([]rune(r.name))
		size := fileNotifyInfoHeader + 2*len(units)
		size = (size + 3) &^ 3
		rec := make([]byte, size)
		if i < len(recs)-1 {
			binary.LittleEndian.PutUint32(rec[0:], uint32(size)) //nolint:gosec // G115: small test sizes
		}
		binary.LittleEndian.PutUint32(rec[4:], r.action)
		binary.LittleEndian.PutUint32(rec[8:], uint32(2*len(units))) //nolint:gosec // G115: small test sizes
		for j, u := range units {
			binary.LittleEndian.PutUint16(rec[fileNotifyInfoHeader+2*j:], u)
		}
		buf = append(buf, rec...)
	}
	return buf
}

func TestParseRDCWRecordedBuffer(t *testing.T) {
	// FILE_ACTION_RENAMED_OLD_NAME "d\a" then FILE_ACTION_RENAMED_NEW_NAME "d\b", as ReadDirectoryChangesW writes them.
	raw := []byte{
		0x14, 0, 0, 0, 0x04, 0, 0, 0, 0x06, 0, 0, 0, 'd', 0, '\\', 0, 'a', 0, 0, 0,
		0x00, 0, 0, 0, 0x05, 0, 0, 0, 0x06, 0, 0, 0, 'd', 0, '\\', 0, 'b', 0, 0, 0,
	}
	got, err := parseRDCW(raw)
	if err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	want := []rdcwRecord{{fileActionRenamedOld, "d" + sep + "a"}, {fileActionRenamedNew, "d" + sep + "b"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
	if !slices.Equal(raw, rdcwBytes(rdcwRecord{4, `d\a`}, rdcwRecord{5, `d\b`})) {
		t.Fatal("test encoder disagrees with the recorded layout")
	}
}

func TestParseRDCWUnicodeAndErrors(t *testing.T) {
	got, err := parseRDCW(rdcwBytes(rdcwRecord{fileActionAdded, "notes/ünï 📝.md"}))
	if err != nil || got[0].name != filepath.FromSlash("notes/ünï 📝.md") {
		t.Fatalf("got %+v %v", got, err)
	}
	good := rdcwBytes(rdcwRecord{1, "a"}, rdcwRecord{2, "b"})
	badNext := slices.Clone(good)
	binary.LittleEndian.PutUint32(badNext[0:], 4)
	pastEnd := slices.Clone(good)
	binary.LittleEndian.PutUint32(pastEnd[0:], 400)
	oddName := slices.Clone(good[:16])
	binary.LittleEndian.PutUint32(oddName[0:], 0)
	binary.LittleEndian.PutUint32(oddName[8:], 3)
	for name, buf := range map[string][]byte{
		"short header": good[:8], "short name": good[:13], "tiny next": badNext, "next past end": pastEnd,
		"odd name": oddName,
	} {
		if _, err := parseRDCW(buf); !errors.Is(err, errRDCWShort) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestRDCWTranslate(t *testing.T) {
	root := filepath.FromSlash("/repo")
	tr := &rdcwTranslator{root: root, exclusions: []string{filepath.Join(root, "node_modules")}}
	j := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	recs, err := parseRDCW(rdcwBytes(
		rdcwRecord{fileActionAdded, `docs\a.md`},
		rdcwRecord{fileActionModified, `docs\a.md`},
		rdcwRecord{fileActionModified, `node_modules\x.js`},
		rdcwRecord{fileActionRenamedOld, `docs\a.md`},
		rdcwRecord{fileActionRenamedNew, `docs\b.md`},
		rdcwRecord{fileActionRemoved, `docs\b.md`},
		rdcwRecord{99, `future`},
		rdcwRecord{fileActionRenamedOld, `c.md`},
	))
	if err != nil {
		t.Fatal(err)
	}
	evs := tr.translate(recs)
	// The new name arrives in the next buffer.
	recs2, _ := parseRDCW(rdcwBytes(rdcwRecord{fileActionRenamedNew, `d.md`}, rdcwRecord{fileActionRenamedNew, `e.md`}))
	evs = append(evs, tr.translate(recs2)...)
	want := []Event{
		{Path: j("docs/a.md"), Flags: ItemCreated},
		{Path: j("docs/a.md"), Flags: ItemModified},
		{Path: j("docs/a.md"), Flags: ItemRenamed, RenameKey: 1},
		{Path: j("docs/b.md"), Flags: ItemRenamed, RenameKey: 1},
		{Path: j("docs/b.md"), Flags: ItemRemoved},
		{Path: j("c.md"), Flags: ItemRenamed, RenameKey: 2},
		{Path: j("d.md"), Flags: ItemRenamed, RenameKey: 2},
		{Path: j("e.md"), Flags: ItemRenamed, RenameKey: 3},
	}
	if !slices.Equal(evs, want) {
		t.Fatalf("got  %v\nwant %v", evs, want)
	}
	if got := tr.overflow(); !slices.Equal(got, []Event{{Path: root, Flags: KernelDropped | MustScanSubDirs}}) {
		t.Fatalf("overflow %v", got)
	}
}
