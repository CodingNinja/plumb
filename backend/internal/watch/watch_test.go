package watch

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalize(t *testing.T) {
	abs := filepath.FromSlash("/r")
	got, err := normalize(Options{Roots: []string{abs + string(filepath.Separator)}})
	if err != nil || got.Roots[0] != abs || got.Latency != DefaultLatency {
		t.Fatalf("got %+v %v", got, err)
	}
	if got, _ := normalize(Options{Roots: []string{abs}, Latency: time.Second}); got.Latency != time.Second {
		t.Fatalf("latency %v", got.Latency)
	}
	many := make([]string, MaxExclusions+1)
	for i := range many {
		many[i] = abs
	}
	for name, o := range map[string]Options{
		"no roots":         {},
		"relative root":    {Roots: []string{"r"}},
		"relative excl":    {Roots: []string{abs}, Exclusions: []string{"x"}},
		"too many excl":    {Roots: []string{abs}, Exclusions: many},
		"negative latency": {Roots: []string{abs}, Latency: -1},
	} {
		if _, err := normalize(o); !errors.Is(err, ErrBadOptions) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestUnderAndExcluded(t *testing.T) {
	j := filepath.FromSlash
	cases := []struct {
		p, dir string
		want   bool
	}{
		{"/r/a", "/r", true},
		{"/r", "/r", true},
		{"/rx", "/r", false},
		{"/r/a/b", "/r/a", true},
		{"/a", "/", true},
		{"/q", "/r", false},
	}
	for _, c := range cases {
		if got := under(j(c.p), j(c.dir)); got != c.want {
			t.Errorf("under(%s, %s) = %v", c.p, c.dir, got)
		}
	}
	if !excluded(j("/r/n/x"), []string{j("/r/m"), j("/r/n")}) || excluded(j("/r/nn"), []string{j("/r/n")}) {
		t.Fatal("excluded")
	}
}

func TestFlagsString(t *testing.T) {
	if s := (ItemCreated | ItemIsFile | ReplayUnavailable).String(); s != "Created|IsFile|ReplayUnavailable" {
		t.Fatal(s)
	}
	if Flags(0).String() != "0" || Flags(0x00800000).String() != "0" {
		t.Fatal("unknown bits")
	}
	if !NeedsReconcile.Has(MustScanSubDirs|RootChanged) || NeedsReconcile.Any(ItemCreated) {
		t.Fatal("NeedsReconcile")
	}
	// Every defined flag has a name.
	for f := Flags(1); f != 0; f <<= 1 {
		if knownFlags&f != 0 && strings.Contains(f.String(), "0") {
			t.Errorf("flag %#x has no name", uint32(f))
		}
	}
}

func TestFSEventsTranslation(t *testing.T) {
	e := fseventsEvent("/r/a", uint32(ItemRenamed|ItemIsFile)|0x01000000|uint32(ReplayUnavailable), 7, 42)
	if e != (Event{Path: "/r/a", Flags: ItemRenamed | ItemIsFile, ID: 7, FileID: 42, RenameKey: 42}) {
		t.Fatalf("got %+v", e)
	}
	if e := fseventsEvent("/r/a", uint32(ItemModified), 8, 42); e.RenameKey != 0 {
		t.Fatalf("non-rename got a rename key: %+v", e)
	}
}

func TestReplayable(t *testing.T) {
	vols := []string{"U1", "U2"}
	for name, c := range map[string]struct {
		since *Resume
		vols  []string
		want  bool
	}{
		"nil":            {nil, vols, false},
		"zero id":        {&Resume{Volumes: vols}, vols, false},
		"same":           {&Resume{EventID: 5, Volumes: vols}, vols, true},
		"other volume":   {&Resume{EventID: 5, Volumes: []string{"U1", "U3"}}, vols, false},
		"roots changed":  {&Resume{EventID: 5, Volumes: []string{"U1"}}, vols, false},
		"no volume uuid": {&Resume{EventID: 5, Volumes: []string{""}}, []string{""}, false},
	} {
		if got := replayable(c.since, c.vols); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestTypeFlags(t *testing.T) {
	for m, want := range map[fs.FileMode]Flags{0o644: ItemIsFile, fs.ModeDir: ItemIsDir, fs.ModeSymlink: ItemIsSymlink} {
		if got := typeFlags(m); got != want {
			t.Errorf("%v: %v", m, got)
		}
	}
}

func TestUnavailableBackend(t *testing.T) {
	u := unavailableBackend{name: "x", reason: "because"}
	if _, err := u.Watch(t.Context(), Options{}); !errors.Is(err, ErrUnavailable) || u.Name() != "x" {
		t.Fatal(err)
	}
	if u.Capabilities() != (Capabilities{}) {
		t.Fatal("caps")
	}
}

func TestReplayUnavailableMarksEveryRoot(t *testing.T) {
	got := replayUnavailable([]string{"/a", "/b"})
	if len(got) != 2 || got[1] != (Event{Path: "/b", Flags: ReplayUnavailable | MustScanSubDirs}) {
		t.Fatalf("got %v", got)
	}
}
