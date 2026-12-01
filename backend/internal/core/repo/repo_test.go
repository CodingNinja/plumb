package repo

import "testing"

func TestEnumsMatchSchemaValues(t *testing.T) {
	// The strings are the §9.2 CHECK values (plus the AM1 additions), so they are stored and compared as is.
	cases := []struct {
		name  string
		valid []string
		check func(string) bool
	}{
		{"ObjectFormat", []string{"sha1", "sha256"}, func(s string) bool { return ObjectFormat(s).Valid() }},
		{"VolumeKind", []string{"local", "network", "external", "icloud_drive", "cloud_files"}, func(s string) bool { return VolumeKind(s).Valid() }},
		{"WatchMode", []string{"fsevents", "inotify", "rdcw", "polling"}, func(s string) bool { return WatchMode(s).Valid() }},
		{"Availability", []string{"present", "not_checked_out", "dataless", "blob_unavailable", "offline_volume"}, func(s string) bool { return Availability(s).Valid() }},
		{"LocatorKind", []string{"bookmark", "bookmark_scoped", "file_id", "path_only"}, func(s string) bool { return LocatorKind(s).Valid() }},
	}
	for _, c := range cases {
		for _, s := range c.valid {
			if !c.check(s) {
				t.Errorf("%s(%q).Valid() = false", c.name, s)
			}
		}
		for _, s := range []string{"", "SHA1", "other"} {
			if c.check(s) {
				t.Errorf("%s(%q).Valid() = true", c.name, s)
			}
		}
	}
}

func TestChangeStatus(t *testing.T) {
	for i, cs := range []ChangeStatus{Added, Modified, Deleted, Renamed, Copied, TypeChanged} {
		if want := "AMDRCT"[i : i+1]; !cs.Valid() || cs.String() != want {
			t.Errorf("ChangeStatus %q: Valid %v, String %q", want, cs.Valid(), cs.String())
		}
	}
	for _, s := range []ChangeStatus{0, '.', 'U', '?'} {
		if s.Valid() {
			t.Errorf("ChangeStatus(%q).Valid() = true", rune(s))
		}
	}
}
