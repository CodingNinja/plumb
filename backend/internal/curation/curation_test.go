package curation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func entry(kind, subject, answer string) Entry {
	return Entry{Kind: kind, Subject: subject, Answer: answer, Evidence: []string{"README.md: \"Weather is the forecast service\""},
		Who: "dana", When: "2026-11-29T01:00:00Z"}
}

func TestSaveLoadRemoveRoundTrip(t *testing.T) {
	root := t.TempDir()
	f := &File{Version: Version}
	for _, e := range []Entry{
		entry(KindSummary, "weather", "none"),
		entry(KindMembership, "docs/b.md", "weather"),
		entry(KindMembership, "docs/a.md", "weather"),
	} {
		if err := f.Set(e); err != nil {
			t.Fatal(err)
		}
	}
	ai := entry(KindDocKind, "docs/a.md", "guide")
	ai.AI = "claude"
	if err := f.Set(ai); err != nil {
		t.Fatal(err)
	}
	if err := f.Set(entry(KindSummary, "weather", "Forecasts for the app.")); err != nil { // replaces
		t.Fatal(err)
	}
	if err := Save(root, f); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".plumb", "curation.json"))
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 9 { // {, entries [, 4 entries, ], version, }
		t.Fatalf("want one line per entry, got:\n%s", raw)
	}
	if !strings.Contains(lines[3], "docs/a.md") || !strings.Contains(lines[4], "docs/b.md") {
		t.Fatalf("entries not in stable order:\n%s", raw)
	}
	again, _ := Encode(f)
	if string(again) != string(raw) {
		t.Fatal("encoding is not stable")
	}
	p, err := Load(root)
	if err != nil || p.Skipped != 0 || len(p.Entries) != 4 {
		t.Fatalf("load: %v skipped=%d n=%d", err, p.Skipped, len(p.Entries))
	}
	if e, ok := p.Lookup(Key{KindSummary, "weather"}); !ok || e.Answer != "Forecasts for the app." {
		t.Fatalf("lookup: %+v", e)
	}
	s1, _ := Stamp(root)
	// deleting an entry returns to Plumb's guess
	if !p.Remove(Key{KindSummary, "weather"}) {
		t.Fatal("not removed")
	}
	if err := Save(root, &p.File); err != nil {
		t.Fatal(err)
	}
	p, _ = Load(root)
	if _, ok := p.Lookup(Key{KindSummary, "weather"}); ok || len(p.Entries) != 3 {
		t.Fatal("entry still there")
	}
	if s2, _ := Stamp(root); s1 == "" || s1 == s2 {
		t.Fatal("stamp did not change")
	}
}

func TestParseSkipsBadAndKeepsLatestDuplicate(t *testing.T) {
	data := `{"version":1,"entries":[
	{"kind":"summary","subject":"w","answer":"old","who":"a","when":"2026-11-28T00:00:00Z"},
	{"kind":"summary","subject":"w","answer":"new","who":"a","when":"2026-11-29T00:00:00Z"},
	{"kind":"bogus","subject":"w","answer":"x","who":"a","when":"2026-11-29T00:00:00Z"}]}`
	p, err := Parse([]byte(data))
	if err != nil || p.Skipped != 1 || len(p.Entries) != 1 || p.Entries[0].Answer != "new" {
		t.Fatalf("%v %+v", err, p)
	}
	if _, err := Parse([]byte(`{"version":9,"entries":[]}`)); err == nil {
		t.Fatal("want version error")
	}
	if p, _ := Load(t.TempDir()); len(p.Entries) != 0 {
		t.Fatal("missing file should be empty")
	}
}
