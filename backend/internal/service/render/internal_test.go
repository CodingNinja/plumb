package render

import (
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

func key(n string) cacheKey { return cacheKey{oid: n, renderer: "md-1", view: "primary"} }

func TestCacheEvictsLeastRecentlyUsedByEntriesAndBytes(t *testing.T) {
	c := newCache(2, 100)
	c.put(new(key("a")), &built{bytes: 10})
	c.put(new(key("b")), &built{bytes: 10})
	if _, ok := c.get(new(key("a"))); !ok { // a is now the most recent
		t.Fatal("a missing")
	}
	c.put(new(key("c")), &built{bytes: 10})
	if _, ok := c.get(new(key("b"))); ok {
		t.Fatal("b should have been evicted (least recently used)")
	}
	if _, ok := c.get(new(key("a"))); !ok || c.len() != 2 {
		t.Fatalf("a missing or %d entries", c.len())
	}
	c.put(new(key("big")), &built{bytes: 101})
	if _, ok := c.get(new(key("big"))); ok || c.len() != 2 {
		t.Fatal("a tree over the byte bound must not be kept")
	}
	c.put(new(key("d")), &built{bytes: 95})
	if c.len() != 1 || c.bytes != 95 {
		t.Fatalf("byte bound: %d entries, %d bytes", c.len(), c.bytes)
	}
	c.put(new(key("d")), &built{bytes: 20}) // replacing releases the old size
	if c.len() != 1 || c.bytes != 20 {
		t.Fatalf("replace: %d entries, %d bytes", c.len(), c.bytes)
	}
	k2 := key("d")
	k2.generation = 7
	if _, ok := c.get(&k2); ok {
		t.Fatal("another generation of the view must be another entry")
	}
}

func TestOfflineAvailabilityIsNeverRead(t *testing.T) {
	for a, want := range map[repo.Availability]bool{
		repo.Present: true, repo.NotCheckedOut: true, repo.Dataless: false, repo.BlobUnavailable: false, repo.OfflineVolume: false,
	} {
		if got := readable(a); got != want {
			t.Errorf("readable(%s) = %v, want %v", a, got, want)
		}
	}
}

func TestResolutionMapping(t *testing.T) {
	ext := &doc.Link{IsExternal: true, Destination: "https://example.com/x"}
	rel := &doc.Link{Destination: "./a.md#h", TargetAnchor: "h"}
	cases := []struct {
		name string
		l    *doc.Link
		in   store.LinkResolution
		want gen.LinkStatus
	}{
		{"external ok", ext, store.LinkResolution{Status: store.LinkExternalOK}, gen.LinkStatusExternalUnchecked},
		{"missing", rel, store.LinkResolution{Status: store.LinkMissingFile}, gen.LinkStatusMissingFile},
		{"anchor", rel, store.LinkResolution{Status: store.LinkMissingAnchor}, gen.LinkStatusMissingAnchor},
		{"ok", rel, store.LinkResolution{Status: store.LinkOK}, gen.LinkStatusOk},
	}
	for _, c := range cases {
		got := resolutionOf(c.l, &c.in)
		if got.Status != c.want {
			t.Errorf("%s: %s, want %s", c.name, got.Status, c.want)
		}
		if err := got.Validate(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if got := resolutionOf(ext, &store.LinkResolution{Status: store.LinkExternalBroken}); got.URL != ext.Destination {
		t.Errorf("external URL = %q", got.URL)
	}
	if got := unchecked(rel); got.Status != gen.LinkStatusExternalUnchecked || got.URL != "" {
		t.Errorf("unchecked relative link: %+v", got)
	}
}

func TestLineIndex(t *testing.T) {
	for _, c := range []struct {
		in    string
		lines []string
	}{
		{"", nil},
		{"\n", []string{""}},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},
		{"a\r\nb\n\nc", []string{"a", "b", "", "c"}},
		{"\xef\xbb\xbfx\ny", []string{"x", "y"}},
	} {
		data := []byte(c.in)
		x := indexLines(data)
		if len(x) != len(c.lines) {
			t.Errorf("%q: %d lines, want %d", c.in, len(x), len(c.lines))
			continue
		}
		for i, w := range c.lines {
			if got := x.text(data, i); got != w {
				t.Errorf("%q line %d = %q, want %q", c.in, i+1, got, w)
			}
		}
	}
}

func TestPeekWindow(t *testing.T) {
	sym := &store.SymbolRecord{StartLine: 10, EndLine: 1000}
	if f, l, err := peekWindow(&gen.CodePeekParams{}, sym, 2000); err != nil || f != 10 || l != 409 {
		t.Errorf("symbol window %d-%d, %v; want 10-409 (capped at 400 lines)", f, l, err)
	}
	if f, l, err := peekWindow(&gen.CodePeekParams{}, nil, 5); err != nil || f != 1 || l != 5 {
		t.Errorf("default window %d-%d, %v", f, l, err)
	}
	if _, _, err := peekWindow(&gen.CodePeekParams{LineRange: &gen.LineRange{Start: 6, End: 7}}, nil, 5); err == nil {
		t.Error("a window past the end must fail")
	}
	if _, _, err := peekWindow(&gen.CodePeekParams{LineRange: &gen.LineRange{Start: 3, End: 2}}, nil, 5); err == nil {
		t.Error("an empty window must fail")
	}
}
