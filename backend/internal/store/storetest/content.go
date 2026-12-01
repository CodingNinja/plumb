package storetest

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// ContentFixture is one backend's content store over one repository's index.
type ContentFixture struct {
	Writer store.ContentWriter
	Reader store.ContentReader
	// Index is the index store of the same repository and database: the suite creates snapshots through it, and
	// reads the shared change feed.
	Index IndexFixture
}

// RunContentStore runs the store.ContentWriter and store.ContentReader contract against fresh fixtures from open.
func RunContentStore(t *testing.T, open func(t *testing.T) ContentFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *ContentFixture)
	}{
		{"RoundTrip", ctRoundTrip},
		{"ReextractReplacesChildren", ctReextract},
		{"NeedsExtraction", ctNeedsExtraction},
		{"LinksPagedWithTies", ctLinksPaged},
		{"LinksTargeting", ctLinksTargeting},
		{"SymbolsNamed", ctSymbolsNamed},
		{"FactsReplacePerSnapshot", ctFacts},
		{"DropUnreferenced", ctDropUnreferenced},
		{"Signals", ctSignals},
		{"SetGenerated", ctSetGenerated},
		{"ReputKeepsGeneratedReason", ctReputGenerated},
		{"OneFeedRowPerContent", ctFeedRows},
		{"RolledBackUnitLeavesNoFeedRow", ctRollback},
		{"InvalidInput", ctInvalid},
		{"NoRowIDsInExportedTypes", ctNoRowIDs},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			c.run(t, &fx)
		})
	}
}

func ctOID(t testing.TB, n int) core.ContentOID { return idxBlob(t, n) }

// ctRecord returns content n with every field set, 3 sections, 4 links and 2 symbols.
func ctRecord(t testing.TB, n int) store.ContentRecord {
	t.Helper()
	mh := make([]uint32, store.MinHashValues)
	for i := range mh {
		mh[i] = uint32((uint64(n*1000+i) * 2654435761) & 0xffffffff) //nolint:gosec // G115: masked to 32 bits.
	}
	yes := true
	return store.ContentRecord{
		OID: ctOID(t, n), AdapterID: "markdown", AdapterVersion: 2, ByteSize: 900 + n, LineCount: 40, WordCount: 160,
		Title: fmt.Sprintf("Title %d", n), TitleSource: "h1", FirstParagraph: "First.", Frontmatter: `{"a":1}`,
		FrontmatterError: "bad", NormalizedSHA256: fmt.Sprintf("%064x", n), MinHash: mh, SimHash: 0xF0F0_1234_ABCD_9876,
		TasksTotal: 3, TasksChecked: 1, HasMermaid: true, HasMath: true,
		StructureFeatures: []store.ContentFeature{{Name: "headings", Value: 3}, {Name: "lists", Value: 0.5}},
		HedgeDensity:      0.25, SourceEncoding: "utf-16le", LineEndings: "crlf", Language: "en-GB", GeneratedReason: "marker",
		IsLFSPointer: true, ParseStatus: "partial_timeout", ParseMS: 12.5, ParsedAt: Epoch.Add(time.Duration(n) * time.Second),
		Sections: []store.SectionRecord{
			{Ordinal: 0, ParentOrdinal: store.NoParent, Level: 0, Path: "", StartLine: 1, EndLine: 3, EndByte: 30, WordCount: 5, BodySHA256: "aa"},
			{
				Ordinal: 1, ParentOrdinal: store.NoParent, Level: 1, Heading: "Intro", Anchor: "intro", Path: "Intro", StartLine: 4,
				EndLine: 20, StartByte: 31, EndByte: 400, WordCount: 80, BodySHA256: "bb", SimHash: 1<<63 | 5,
			},
			{
				Ordinal: 2, ParentOrdinal: 1, Level: 2, Heading: "Deep", Anchor: "deep", Path: "Intro › Deep", StartLine: 21,
				EndLine: 40, StartByte: 401, EndByte: 900, WordCount: 75, BodySHA256: "cc", SimHash: 0x0001_0002_0003_0004,
			},
		},
		Links: []store.LinkRecord{
			ctLink(0, "inline", "docs/a.md"), ctLink(1, "path_mention", "docs/b.md"),
			{SectionOrdinal: store.NoParent, Kind: "inline", Raw: "https://x.example", IsExternal: true, Line: 9, Col: 2, StartByte: 5, EndByte: 25},
			{
				SectionOrdinal: 2, Kind: "reference", Raw: "[x]: docs/a.md#top", TargetPath: "docs/a.md", TargetAnchor: "top",
				ContextSupersedes: true, Line: 30, Col: 1, StartByte: 500, EndByte: 520,
			},
		},
		Symbols: []store.SymbolRecord{
			{
				Name: "Run", QualifiedName: "pkg.Run", Kind: "function", Container: "pkg", StartLine: 3, EndLine: 9,
				Signature: "func Run()", SignatureHash: "s1", BodyHash: "b1", DocComment: "Runs.", Exported: &yes,
			},
			{Name: "run", QualifiedName: "pkg.run", Kind: "function", StartLine: 10, EndLine: 12},
		},
		SourceParse: &store.SourceParseRecord{Language: "go", Extractor: "ts:go@3", SymbolCount: 2, ParseMS: 3.5, ParsedAt: Epoch.Add(time.Hour)},
	}
}

func ctLink(n int, kind, target string) store.LinkRecord {
	return store.LinkRecord{
		SectionOrdinal: n % 3, Kind: kind, Raw: fmt.Sprintf("[l%d](%s)", n, target), TargetPath: target,
		Line: n + 1, Col: 3, StartByte: n * 10, EndByte: n*10 + 8,
	}
}

func ctPut(t *testing.T, f *ContentFixture, recs ...store.ContentRecord) {
	t.Helper()
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		for i := range recs {
			if err := tx.PutContent(&recs[i]); err != nil {
				return err
			}
		}
		return nil
	}), "PutContent")
}

func ctAll[T any](t *testing.T, limit int, list func(store.Page) ([]T, store.Cursor, error)) []T {
	return idxAll(t, limit, list)
}

func ctRoundTrip(t *testing.T, f *ContentFixture) {
	want := ctRecord(t, 1)
	ctPut(t, f, want)
	got, err := f.Reader.Content(t.Context(), want.OID)
	NoErr(t, err, "Content")
	sections, links, symbols := want.Sections, want.Links, want.Symbols
	want.Sections, want.Links, want.Symbols = nil, nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Content = %+v\nwant   %+v", got, want)
	}
	gs := ctAll(t, 2, func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
		return f.Reader.Sections(t.Context(), want.OID, p)
	})
	if !reflect.DeepEqual(gs, sections) {
		t.Fatalf("Sections = %+v\nwant %+v", gs, sections)
	}
	gl := ctAll(t, 3, func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return f.Reader.Links(t.Context(), want.OID, p)
	})
	for i := range links {
		links[i].Key = store.LinkKey{ContentOID: want.OID, Ordinal: i}
	}
	if !reflect.DeepEqual(gl, links) {
		t.Fatalf("Links = %+v\nwant %+v", gl, links)
	}
	gy := ctAll(t, 1, func(p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
		return f.Reader.Symbols(t.Context(), want.OID, p)
	})
	for i := range symbols {
		symbols[i].ContentOID = want.OID
	}
	if !reflect.DeepEqual(gy, symbols) {
		t.Fatalf("Symbols = %+v\nwant %+v", gy, symbols)
	}
	_, err = f.Reader.Content(t.Context(), ctOID(t, 99))
	IsErr(t, err, store.ErrNotFound, "Content of an unknown oid")
	_, _, err = f.Reader.Links(t.Context(), ctOID(t, 99), store.Page{})
	IsErr(t, err, store.ErrNotFound, "Links of an unknown oid")
}

func ctReextract(t *testing.T, f *ContentFixture) {
	old := ctRecord(t, 1)
	ctPut(t, f, old)
	next := ctRecord(t, 1)
	next.AdapterVersion, next.GeneratedReason = 3, ""
	next.Sections, next.Links, next.Symbols, next.SourceParse = next.Sections[:1], next.Links[:1], nil, nil
	next.MinHash, next.SimHash = nil, 0
	ctPut(t, f, next)
	ctPut(t, f, next) // idempotent

	got, err := f.Reader.Content(t.Context(), next.OID)
	NoErr(t, err, "Content")
	if got.AdapterVersion != 3 || got.SourceParse != nil || got.MinHash != nil || got.SimHash != 0 {
		t.Fatalf("re-extracted content = %+v", got)
	}
	if got.GeneratedReason != "marker" {
		t.Fatalf("generated reason = %q, want the stored one kept", got.GeneratedReason)
	}
	s, _, err := f.Reader.Sections(t.Context(), next.OID, store.Page{})
	NoErr(t, err, "Sections")
	l, _, err := f.Reader.Links(t.Context(), next.OID, store.Page{})
	NoErr(t, err, "Links")
	y, _, err := f.Reader.Symbols(t.Context(), next.OID, store.Page{})
	NoErr(t, err, "Symbols")
	if len(s) != 1 || len(l) != 1 || len(y) != 0 {
		t.Fatalf("children after re-extraction: %d sections, %d links, %d symbols; want 1, 1, 0", len(s), len(l), len(y))
	}
	byName, _, err := f.Reader.SymbolsNamed(t.Context(), "Run", store.Page{})
	NoErr(t, err, "SymbolsNamed")
	byPath, _, err := f.Reader.LinksTargeting(t.Context(), "docs/b.md", store.Page{})
	NoErr(t, err, "LinksTargeting")
	if len(byName) != 0 || len(byPath) != 0 {
		t.Fatalf("stale rows after re-extraction: %d symbols, %d links", len(byName), len(byPath))
	}
}

func ctNeedsExtraction(t *testing.T, f *ContentFixture) {
	a, b := ctRecord(t, 1), ctRecord(t, 2)
	a.AdapterVersion, b.AdapterVersion = 2, 1
	other := ctRecord(t, 3)
	other.AdapterID = "source"
	ctPut(t, f, a, b, other)
	unknown := ctOID(t, 9)
	all := []core.ContentOID{unknown, a.OID, b.OID, other.OID, unknown}
	cases := []struct {
		adapter store.AdapterVersion
		want    []core.ContentOID
	}{
		{store.AdapterVersion{ID: "markdown", Version: 2}, []core.ContentOID{unknown, b.OID, other.OID}},
		{store.AdapterVersion{ID: "markdown", Version: 1}, []core.ContentOID{unknown, other.OID}},
		{store.AdapterVersion{ID: "markdown", Version: 3}, []core.ContentOID{unknown, a.OID, b.OID, other.OID}},
		{store.AdapterVersion{ID: "source", Version: 2}, []core.ContentOID{unknown, a.OID, b.OID}},
	}
	for _, c := range cases {
		got, err := f.Reader.NeedsExtraction(t.Context(), all, c.adapter)
		NoErr(t, err, "NeedsExtraction")
		if !slices.Equal(got, c.want) {
			t.Errorf("NeedsExtraction(%+v) = %v, want %v", c.adapter, got, c.want)
		}
	}
}

func ctLinksPaged(t *testing.T, f *ContentFixture) {
	rec := ctRecord(t, 1)
	rec.Links = nil
	for i := range 2500 {
		rec.Links = append(rec.Links, ctLink(i, "inline", fmt.Sprintf("docs/t%d.md", i%2))) // many links share a target
	}
	ctPut(t, f, rec)
	got := ctAll(t, 700, func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return f.Reader.Links(t.Context(), rec.OID, p)
	})
	if len(got) != 2500 {
		t.Fatalf("Links returned %d, want 2500", len(got))
	}
	for i := range got {
		if got[i].Key.Ordinal != i || got[i].Raw != rec.Links[i].Raw || got[i].Key.ContentOID != rec.OID {
			t.Fatalf("link %d = %+v", i, got[i])
		}
	}
	tied := ctAll(t, 400, func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return f.Reader.LinksTargeting(t.Context(), "docs/t1.md", p)
	})
	if len(tied) != 1250 {
		t.Fatalf("LinksTargeting returned %d, want 1250", len(tied))
	}
	for i := range tied {
		if tied[i].Key.Ordinal != 2*i+1 {
			t.Fatalf("tied link %d has ordinal %d, want %d", i, tied[i].Key.Ordinal, 2*i+1)
		}
	}
	_, _, err := f.Reader.Links(t.Context(), rec.OID, store.Page{Cursor: "bogus"})
	IsErr(t, err, store.ErrInvalidCursor, "Links with a bad cursor")
	_, c, err := f.Reader.Links(t.Context(), rec.OID, store.Page{Limit: 5})
	NoErr(t, err, "Links")
	_, _, err = f.Reader.Sections(t.Context(), rec.OID, store.Page{Cursor: c})
	IsErr(t, err, store.ErrInvalidCursor, "a links cursor given to Sections")
}

func ctLinksTargeting(t *testing.T, f *ContentFixture) {
	a, b := ctRecord(t, 1), ctRecord(t, 2)
	ctPut(t, f, a, b)
	got := ctAll(t, 3, func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return f.Reader.LinksTargeting(t.Context(), "docs/a.md", p)
	})
	// Each content has two links to docs/a.md: ordinals 0 and 3.
	var keys []store.LinkKey
	for i := range got {
		keys = append(keys, got[i].Key)
	}
	want := []store.LinkKey{{ContentOID: a.OID, Ordinal: 0}, {ContentOID: a.OID, Ordinal: 3}, {ContentOID: b.OID, Ordinal: 0}, {ContentOID: b.OID, Ordinal: 3}}
	if a.OID.Compare(b.OID) > 0 {
		want = []store.LinkKey{want[2], want[3], want[0], want[1]}
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("LinksTargeting keys = %v, want %v", keys, want)
	}
	none, _, err := f.Reader.LinksTargeting(t.Context(), "docs/none.md", store.Page{})
	NoErr(t, err, "LinksTargeting")
	if len(none) != 0 {
		t.Fatalf("LinksTargeting of an unlinked path returned %d", len(none))
	}
}

func ctSymbolsNamed(t *testing.T, f *ContentFixture) {
	var recs []store.ContentRecord
	for i := 1; i <= 3; i++ {
		r := ctRecord(t, i)
		r.Symbols = append(r.Symbols, store.SymbolRecord{Name: "Run", QualifiedName: fmt.Sprintf("other%d.Run", i), Kind: "method", StartLine: 20, EndLine: 22})
		r.SourceParse.SymbolCount = 3
		recs = append(recs, r)
	}
	ctPut(t, f, recs...)
	got := ctAll(t, 2, func(p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
		return f.Reader.SymbolsNamed(t.Context(), "Run", p)
	})
	if len(got) != 6 {
		t.Fatalf("SymbolsNamed returned %d, want 6", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].ContentOID.Compare(got[i].ContentOID) > 0 {
			t.Fatalf("SymbolsNamed out of order at %d: %v then %v", i, got[i-1], got[i])
		}
	}
	if got[0].QualifiedName != "pkg.Run" || got[1].QualifiedName != "other1.Run" {
		t.Fatalf("symbols of one content are not in the adapter's order: %v, %v", got[0].QualifiedName, got[1].QualifiedName)
	}
}

func ctFacts(t *testing.T, f *ContentFixture) {
	def, branch, _, _ := idxSnapshotSetup(t, f.Index)
	for _, s := range []*store.Snapshot{&def, &branch} {
		idxUpdate(t, f.Index, "UpsertSnapshot", func(tx store.IndexTx) error { return tx.UpsertSnapshot(*s) })
	}
	facts := func(vals ...string) []store.FactRecord {
		var out []store.FactRecord
		for i, v := range vals {
			out = append(out, store.FactRecord{Key: fmt.Sprintf("k%d", i), Value: v, SourcePath: "package.json", SourceLine: i, RuleID: "r@1"})
		}
		return out
	}
	set := func(k store.SnapshotKey, fs []store.FactRecord) error {
		return f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.ReplaceFacts(k, fs) })
	}
	NoErr(t, set(def.Key, facts("a", "b", "c")), "ReplaceFacts main")
	NoErr(t, set(branch.Key, facts("x")), "ReplaceFacts feature")
	NoErr(t, set(def.Key, facts("a2", "b2")), "ReplaceFacts main again")
	read := func(k store.SnapshotKey) []store.FactRecord {
		return ctAll(t, 1, func(p store.Page) ([]store.FactRecord, store.Cursor, error) { return f.Reader.Facts(t.Context(), k, p) })
	}
	if got := read(def.Key); !reflect.DeepEqual(got, facts("a2", "b2")) {
		t.Fatalf("main facts = %+v", got)
	}
	if got := read(branch.Key); !reflect.DeepEqual(got, facts("x")) {
		t.Fatalf("feature facts = %+v", got)
	}
	NoErr(t, set(def.Key, nil), "ReplaceFacts empty")
	if got := read(def.Key); len(got) != 0 {
		t.Fatalf("main facts after clearing = %+v", got)
	}
	err := set(store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, facts("z"))
	IsErr(t, err, store.ErrNotFound, "ReplaceFacts of an unknown snapshot")
	_, _, err = f.Reader.Facts(t.Context(), store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}, store.Page{})
	IsErr(t, err, store.ErrNotFound, "Facts of an unknown snapshot")

	rows := ctFeedRows2(t, f)
	if !idxHas(rows, "facts", "branch:refs/heads/main", "primary", store.OpUpsert) { // the default snapshot is view primary
		t.Error("no facts upsert for the default snapshot in the feed")
	}
	if !idxHas(rows, "facts", "branch:refs/heads/feature", "branch:refs/heads/feature", store.OpUpsert) {
		t.Error("no facts upsert for the feature snapshot in the feed")
	}
	if !idxHas(rows, "facts", "branch:refs/heads/main", "primary", store.OpDelete) {
		t.Error("clearing the facts left no delete feed row")
	}
}

func ctFeed(t *testing.T, f *ContentFixture) func() []store.Change { return idxFeed(t, f.Index) }

// ctFeedRows2 returns every feed row from the start.
func ctFeedRows2(t *testing.T, f *ContentFixture) []store.Change {
	t.Helper()
	var out []store.Change
	var cur store.Cursor
	for {
		got, next, err := f.Index.Feed.Since(t.Context(), store.Page{Cursor: cur, Limit: store.MaxLimit})
		NoErr(t, err, "Since")
		out = append(out, got...)
		if len(got) < store.MaxLimit {
			return out
		}
		cur = next
	}
}

func ctDropUnreferenced(t *testing.T, f *ContentFixture) {
	def, branch, _, _ := idxSnapshotSetup(t, f.Index)
	idxUpdate(t, f.Index, "snapshots", func(tx store.IndexTx) error {
		return errors.Join(tx.UpsertSnapshot(def), tx.UpsertSnapshot(branch))
	})
	recs := []store.ContentRecord{ctRecord(t, 1), ctRecord(t, 2), ctRecord(t, 3), ctRecord(t, 4), ctRecord(t, 5)}
	ctPut(t, f, recs...)
	file := func(n int) store.SnapshotFile {
		return store.SnapshotFile{
			Path: idxPath(t, fmt.Sprintf("docs/%d.md", n)), Content: ctOID(t, n), Status: store.FileClean,
			Kind: store.FileKnowledge, Availability: repo.Present,
		}
	}
	// 1 is in the default snapshot, 2 only in the branch, 3 is kept by name; 4 and 5 are referenced by nothing.
	idxUpdate(t, f.Index, "files", func(tx store.IndexTx) error {
		return errors.Join(tx.PutSnapshotFiles(def.Key, slices.Values([]store.SnapshotFile{file(1)})),
			tx.PutSnapshotFiles(branch.Key, slices.Values([]store.SnapshotFile{file(2)})))
	})
	feed := ctFeed(t, f)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.DropUnreferenced([]core.ContentOID{ctOID(t, 3), ctOID(t, 3)})
	}), "DropUnreferenced")
	for _, n := range []int{1, 2, 3} {
		_, err := f.Reader.Content(t.Context(), ctOID(t, n))
		NoErr(t, err, fmt.Sprintf("content %d kept", n))
	}
	for _, n := range []int{4, 5} {
		_, err := f.Reader.Content(t.Context(), ctOID(t, n))
		IsErr(t, err, store.ErrNotFound, fmt.Sprintf("content %d dropped", n))
		_, _, err = f.Reader.Links(t.Context(), ctOID(t, n), store.Page{})
		IsErr(t, err, store.ErrNotFound, fmt.Sprintf("links of dropped content %d", n))
	}
	var deleted []string
	rows := feed()
	for i := range rows {
		if rows[i].EntityKind == "content" && rows[i].Op == store.OpDelete {
			deleted = append(deleted, rows[i].EntityID)
		}
	}
	if want := []string{ctOID(t, 4).String(), ctOID(t, 5).String()}; !slices.Equal(deleted, want) {
		t.Fatalf("feed deletes %v, want %v", deleted, want)
	}
	need, err := f.Reader.NeedsExtraction(t.Context(), []core.ContentOID{ctOID(t, 1), ctOID(t, 4)},
		store.AdapterVersion{ID: recs[0].AdapterID, Version: recs[0].AdapterVersion})
	NoErr(t, err, "NeedsExtraction")
	if !slices.Equal(need, []core.ContentOID{ctOID(t, 4)}) {
		t.Fatalf("NeedsExtraction after the drop = %v, want only the dropped content", need)
	}
	// Nothing left to drop: a second call writes no feed row.
	feed = ctFeed(t, f)
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.DropUnreferenced([]core.ContentOID{ctOID(t, 3)})
	}), "DropUnreferenced again")
	if rows := feed(); len(rows) != 0 {
		t.Fatalf("a drop with nothing to drop wrote %d feed rows", len(rows))
	}
	err = f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.DropUnreferenced([]core.ContentOID{{}}) })
	if err == nil {
		t.Fatal("DropUnreferenced accepted a zero oid")
	}
}

func ctSignals(t *testing.T, f *ContentFixture) {
	a := ctRecord(t, 1)
	ctPut(t, f, a)
	got, err := f.Reader.Signals(t.Context(), []core.ContentOID{a.OID, ctOID(t, 9)})
	NoErr(t, err, "Signals")
	want := map[core.ContentOID]store.ContentSignals{a.OID: {NormalizedSHA256: a.NormalizedSHA256, MinHash: a.MinHash, Title: a.Title, TitleSource: "h1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Signals = %+v, want %+v", got, want)
	}
	if p := store.AnchorPrefix(got[a.OID].MinHash); !slices.Equal(p, a.MinHash[:16]) {
		t.Fatalf("AnchorPrefix = %v", p)
	}
}

func ctSetGenerated(t *testing.T, f *ContentFixture) {
	a := ctRecord(t, 1)
	a.GeneratedReason = ""
	ctPut(t, f, a)
	set := func(reason string) error {
		return f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.SetGenerated(a.OID, reason) })
	}
	NoErr(t, set("linguist-generated"), "SetGenerated")
	got, err := f.Reader.Content(t.Context(), a.OID)
	NoErr(t, err, "Content")
	if got.GeneratedReason != "linguist-generated" {
		t.Fatalf("generated = %q", got.GeneratedReason)
	}
	NoErr(t, set(""), "SetGenerated clear")
	if got, _ = f.Reader.Content(t.Context(), a.OID); got.GeneratedReason != "" {
		t.Fatalf("generated after clear = %q", got.GeneratedReason)
	}
	IsErr(t, f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.SetGenerated(ctOID(t, 9), "x") }),
		store.ErrNotFound, "SetGenerated of an unknown content")
}

func ctFeedRows(t *testing.T, f *ContentFixture) {
	mark := ctFeed(t, f)
	a, b := ctRecord(t, 1), ctRecord(t, 2)
	ctPut(t, f, a, b)
	rows := mark()
	if len(rows) != 2 {
		t.Fatalf("2 contents with %d sections, %d links each wrote %d feed rows, want 2", len(a.Sections), len(a.Links), len(rows))
	}
	for i := range rows {
		r := &rows[i]
		if r.EntityKind != "content" || r.ViewID != "primary" || r.Op != store.OpUpsert || r.ContentHash == "" || r.RepoID != f.Index.RepoID.String() {
			t.Fatalf("feed row = %+v", r)
		}
	}
	if !idxHas(rows, "content", a.OID.String(), "primary", store.OpUpsert) || !idxHas(rows, "content", b.OID.String(), "primary", store.OpUpsert) {
		t.Fatal("feed rows are not keyed by content oid")
	}
	hashA := rows[0].ContentHash
	a.AdapterVersion = 3
	ctPut(t, f, a)
	if got := mark(); len(got) != 3 || got[2].ContentHash == hashA {
		t.Fatalf("an adapter version bump must write one row with a new content hash: %+v", got)
	}
}

func ctRollback(t *testing.T, f *ContentFixture) {
	mark := ctFeed(t, f)
	a := ctRecord(t, 1)
	// The second step fails when applied, in the same unit as the first.
	err := f.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		return errors.Join(tx.PutContent(&a), tx.SetGenerated(ctOID(t, 9), "x"))
	})
	IsErr(t, err, store.ErrNotFound, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a rolled-back unit left %d feed rows", len(rows))
	}
	if _, err := f.Reader.Content(t.Context(), a.OID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a rolled-back unit left the content: %v", err)
	}
	// A function that fails writes nothing.
	boom := errors.New("boom")
	err = f.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		NoErr(t, tx.PutContent(&a), "PutContent")
		return boom
	})
	IsErr(t, err, boom, "Update")
	if rows := mark(); len(rows) != 0 {
		t.Fatalf("a failed function left %d feed rows", len(rows))
	}
}

func ctInvalid(t *testing.T, f *ContentFixture) {
	bad := map[string]func(*store.ContentRecord){
		"no oid":            func(c *store.ContentRecord) { c.OID = core.ContentOID{} },
		"no adapter":        func(c *store.ContentRecord) { c.AdapterID = "" },
		"version 0":         func(c *store.ContentRecord) { c.AdapterVersion = 0 },
		"no sha":            func(c *store.ContentRecord) { c.NormalizedSHA256 = "" },
		"no parse time":     func(c *store.ContentRecord) { c.ParsedAt = time.Time{} },
		"short minhash":     func(c *store.ContentRecord) { c.MinHash = c.MinHash[:100] },
		"title source":      func(c *store.ContentRecord) { c.TitleSource = "guess" },
		"line endings":      func(c *store.ContentRecord) { c.LineEndings = "nl" },
		"parse status":      func(c *store.ContentRecord) { c.ParseStatus = "ok" },
		"link kind":         func(c *store.ContentRecord) { c.Links[0].Kind = "hyperlink" },
		"duplicate section": func(c *store.ContentRecord) { c.Sections[1].Ordinal = 0 },
		"symbols no parse":  func(c *store.ContentRecord) { c.SourceParse = nil },
	}
	for _, name := range slices.Sorted(maps.Keys(bad)) {
		mutate := bad[name]
		c := ctRecord(t, 1)
		mutate(&c)
		err := f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.PutContent(&c) })
		if err == nil {
			t.Errorf("%s: PutContent accepted it", name)
		}
	}
	err := f.Writer.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.ReplaceFacts(store.SnapshotKey{Kind: store.SnapshotFolder}, []store.FactRecord{{Key: "k", SourcePath: "p"}})
	})
	if err == nil {
		t.Error("ReplaceFacts accepted a fact without a rule id")
	}
}

// ctNoRowIDs fails if an exported type of the content API has a field that looks like a database row id (S8).
func ctNoRowIDs(t *testing.T, _ *ContentFixture) {
	for _, v := range []any{
		store.ContentRecord{},
		store.SectionRecord{},
		store.LinkRecord{},
		store.LinkKey{},
		store.SourceParseRecord{},
		store.SymbolRecord{},
		store.FactRecord{},
		store.ContentSignals{},
		store.ContentFeature{},
	} {
		ty := reflect.TypeOf(v)
		for fld := range ty.Fields() {
			switch name := fld.Name; name {
			case "ID", "Id", "RowID", "Rowid", "ContentID", "SectionID", "LinkID", "SnapshotID", "SymbolID":
				t.Errorf("%s has the row id field %s", ty.Name(), name)
			}
			if fld.Type.Kind() == reflect.Pointer && fld.Type.Elem().Kind() == reflect.Struct && fld.Name != "SourceParse" {
				t.Errorf("%s.%s points to a struct", ty.Name(), fld.Name)
			}
		}
	}
}

// ctReputGenerated pins the decision that a re-put never clears a generated mark: only SetGenerated does.
func ctReputGenerated(t *testing.T, f *ContentFixture) {
	a := ctRecord(t, 1)
	a.GeneratedReason = "marker"
	ctPut(t, f, a)
	a.GeneratedReason = ""
	ctPut(t, f, a)
	got, err := f.Reader.Content(t.Context(), a.OID)
	NoErr(t, err, "Content")
	if got.GeneratedReason != "marker" {
		t.Fatalf("generated reason after a re-put without one = %q, want it kept", got.GeneratedReason)
	}
	NoErr(t, f.Writer.Update(t.Context(), func(tx store.ContentTx) error { return tx.SetGenerated(a.OID, "") }), "clear")
	if got, _ = f.Reader.Content(t.Context(), a.OID); got.GeneratedReason != "" {
		t.Fatalf("generated reason after SetGenerated clear = %q", got.GeneratedReason)
	}
}
