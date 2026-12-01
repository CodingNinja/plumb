package storetest

import (
	"fmt"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// SearchFixture is one backend's search projection over one repository's index. Contents holds the data the
// projection refers to: the suite stores contents (with their sections) there before projecting them.
type SearchFixture struct {
	Search   store.SearchIndex
	Contents ContentFixture
	// Integrity, when set, fails t if the implementation's own full-text index is inconsistent.
	Integrity func(t *testing.T)
}

// RunSearchIndex runs the store.SearchIndex contract against fresh fixtures from open.
func RunSearchIndex(t *testing.T, open func(t *testing.T) SearchFixture) {
	cases := []struct {
		name string
		run  func(*testing.T, *SearchFixture)
	}{
		{"PhraseAndTermQueries", seTerms},
		{"WeightsRankTitleAndHeadingAboveBody", seWeights},
		{"PathPrefix", sePrefix},
		{"Kinds", seKinds},
		{"SnippetBounds", seSnippet},
		{"ReprojectReplaces", seReproject},
		{"ReextractForgetsOldText", seReextract},
		{"Projected", seProjected},
		{"RebuildEmpties", seRebuild},
		{"Limits", seLimits},
		{"OperatorsAreText", seOperators},
		{"UnknownContentAndSection", seUnknown},
		{"HitsCarryNaturalKeys", seKeys},
		{"PrefixWordsAndRanges", sePrefixWords},
		{"AnyWords", seAnyWords},
		{"NamesOncePerContent", seNames},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := open(t)
			c.run(t, &fx)
		})
	}
}

// seDoc stores content n with a preamble and one section per heading, and projects it at path with title.
func seDoc(t *testing.T, f *SearchFixture, n int, path, title string, sections ...[2]string) core.ContentOID {
	t.Helper()
	rec := ctRecord(t, n)
	rec.Links, rec.Symbols = nil, nil
	rec.Sections = []store.SectionRecord{{
		Ordinal: 0, ParentOrdinal: store.NoParent, Path: "", StartLine: 1, EndLine: 2, EndByte: 10, WordCount: 1, BodySHA256: "aa",
	}}
	texts := []store.SectionText{{Ordinal: 0, Body: "preamble"}}
	for i, s := range sections {
		rec.Sections = append(rec.Sections, store.SectionRecord{
			Ordinal: i + 1, ParentOrdinal: store.NoParent, Level: 1, Heading: s[0], Anchor: fmt.Sprintf("a%d", i+1),
			Path: s[0], StartLine: 10 * (i + 1), EndLine: 10*(i+1) + 5, StartByte: 100 * (i + 1), EndByte: 100*(i+1) + 50,
			WordCount: 3, BodySHA256: fmt.Sprintf("b%d", i),
		})
		texts = append(texts, store.SectionText{Ordinal: i + 1, Heading: s[0], Body: s[1]})
	}
	ctPut(t, &f.Contents, rec)
	NoErr(t, f.Search.ProjectContent(t.Context(), store.SectionTexts{OID: rec.OID, Path: path, Title: title, Sections: texts}),
		"ProjectContent")
	return rec.OID
}

func seSearch(t *testing.T, f *SearchFixture, q store.SearchQuery) []store.SearchHit {
	t.Helper()
	hits, err := f.Search.Search(t.Context(), q)
	NoErr(t, err, "Search")
	return hits
}

func seSections(hits []store.SearchHit) []store.SearchHit {
	var out []store.SearchHit
	for i := range hits {
		h := &hits[i]
		if h.Kind == store.SearchKindSection {
			out = append(out, *h)
		}
	}
	return out
}

func seTwo(t *testing.T, f *SearchFixture) (a, b core.ContentOID) {
	a = seDoc(t, f, 1, "docs/guide.md", "Guide", [2]string{"Install", "Run the installer and then restart the daemon."},
		[2]string{"Usage", "Start the daemon with plumb serve."})
	b = seDoc(t, f, 2, "notes/ideas.md", "Ideas", [2]string{"Daemon", "The restart policy of the daemon is open."})
	return a, b
}

func seTerms(t *testing.T, f *SearchFixture) {
	a, b := seTwo(t, f)
	secs := seSections(seSearch(t, f, store.SearchQuery{Text: "daemon restart"}))
	if len(secs) != 2 {
		t.Fatalf("both terms: want 2 section hits, got %d: %+v", len(secs), secs)
	}
	secs = seSections(seSearch(t, f, store.SearchQuery{Text: `"restart the daemon"`}))
	if len(secs) != 1 || secs[0].OID != a || secs[0].Ordinal != 1 {
		t.Fatalf("phrase: want (a, 1), got %+v", secs)
	}
	secs = seSections(seSearch(t, f, store.SearchQuery{Text: `"daemon restart"`}))
	if len(secs) != 0 {
		t.Fatalf("phrase in the wrong order must not match: %+v", secs)
	}
	secs = seSections(seSearch(t, f, store.SearchQuery{Text: "restarting"})) // stemmed
	if len(secs) != 2 {
		t.Fatalf("stemming: want 2, got %+v", secs)
	}
	if secs[0].Terms[0] != "restarting" {
		t.Fatalf("terms: %v", secs[0].Terms)
	}
	_ = b
	if hits := seSearch(t, f, store.SearchQuery{Text: "zebra"}); len(hits) != 0 {
		t.Fatalf("no match: %+v", hits)
	}
	if hits := seSearch(t, f, store.SearchQuery{Text: " ... ?!"}); len(hits) != 0 {
		t.Fatalf("punctuation only: %+v", hits)
	}
}

func seWeights(t *testing.T, f *SearchFixture) {
	body := seDoc(t, f, 1, "a/body.md", "Plain", [2]string{"Other", "the quokka lives in the body of this section only"})
	head := seDoc(t, f, 2, "a/head.md", "Plain", [2]string{"Quokka", "something unrelated about the section"})
	title := seDoc(t, f, 3, "a/title.md", "Quokka", [2]string{"Other", "something unrelated about the section"})
	secs := seSections(seSearch(t, f, store.SearchQuery{Text: "quokka", Kinds: []string{store.SearchKindSection}}))
	// The title is a column of every section row of its content, so each section of the title content hits.
	var order []core.ContentOID
	score := map[core.ContentOID]float64{}
	for i := range secs {
		h := &secs[i]
		if _, ok := score[h.OID]; !ok {
			order = append(order, h.OID)
			score[h.OID] = h.Score
		}
	}
	if len(order) != 3 || order[0] != title || order[1] != head || order[2] != body {
		t.Fatalf("order must be title, heading, body; got %v", order)
	}
	if !(score[title] > score[head] && score[head] > score[body]) {
		t.Fatalf("scores must fall: %v", score)
	}
}

func sePrefix(t *testing.T, f *SearchFixture) {
	a, b := seTwo(t, f)
	hits := seSearch(t, f, store.SearchQuery{Text: "daemon", PathPrefix: "notes/"})
	if len(hits) != 1 || hits[0].OID != b {
		t.Fatalf("prefix notes/: %+v", hits)
	}
	hits = seSearch(t, f, store.SearchQuery{Text: "guide", PathPrefix: "docs/"})
	if len(hits) == 0 || hits[0].OID != a {
		t.Fatalf("prefix docs/ for a doc hit: %+v", hits)
	}
	if hits = seSearch(t, f, store.SearchQuery{Text: "guide", PathPrefix: "notes/"}); len(hits) != 0 {
		t.Fatalf("prefix must filter doc hits: %+v", hits)
	}
}

func seKinds(t *testing.T, f *SearchFixture) {
	a, _ := seTwo(t, f)
	docs := seSearch(t, f, store.SearchQuery{Text: "guide", Kinds: []string{store.SearchKindDoc}})
	if len(docs) != 1 || docs[0].Kind != store.SearchKindDoc || docs[0].OID != a || docs[0].Path != "docs/guide.md" || docs[0].Title != "Guide" {
		t.Fatalf("doc hit: %+v", docs)
	}
	if got := seSearch(t, f, store.SearchQuery{Text: "guide", Kinds: []string{store.SearchKindSection}}); len(got) != 3 || got[0].Kind != store.SearchKindSection {
		t.Fatalf("section kind: the title is a column of each of the 3 section rows: %+v", got)
	}
	if docs = seSearch(t, f, store.SearchQuery{Text: "ideas.md", Kinds: []string{store.SearchKindDoc}}); len(docs) != 1 {
		t.Fatalf("path substring: %+v", docs)
	}
	if docs = seSearch(t, f, store.SearchQuery{Text: "deas", Kinds: []string{store.SearchKindDoc}}); len(docs) != 1 {
		t.Fatalf("title substring: %+v", docs)
	}
	all := seSearch(t, f, store.SearchQuery{Text: "guide"})
	kinds := map[string]bool{}
	for i := range all {
		kinds[all[i].Kind] = true
	}
	if len(kinds) != 2 {
		t.Fatalf("no kinds means both: %+v", all)
	}
	if _, err := f.Search.Search(t.Context(), store.SearchQuery{Text: "x", Kinds: []string{"nope"}}); err == nil {
		t.Fatal("an unknown kind must fail")
	}
}

func seSnippet(t *testing.T, f *SearchFixture) {
	long := strings.Repeat("filler words go here and there ", 80) + " needle " + strings.Repeat("more filler text follows ", 80)
	seDoc(t, f, 1, "x/long.md", "Long", [2]string{"Big", long})
	hits := seSections(seSearch(t, f, store.SearchQuery{Text: "needle"}))
	if len(hits) != 1 {
		t.Fatalf("hits: %+v", hits)
	}
	s := hits[0].Snippet
	if len([]rune(s)) > store.SearchSnippetMax || !strings.Contains(s, "needle") || strings.ContainsAny(s, "<>[]") {
		t.Fatalf("snippet %q (len %d)", s, len([]rune(s)))
	}
	if hits[0].Line != 10 || hits[0].Heading != "Big" || hits[0].Ordinal != 1 {
		t.Fatalf("section keys: %+v", hits[0])
	}
}

func seReproject(t *testing.T, f *SearchFixture) {
	a := seDoc(t, f, 1, "d/one.md", "One", [2]string{"Alpha", "wombat content here"})
	if hits := seSearch(t, f, store.SearchQuery{Text: "wombat"}); len(hits) != 1 {
		t.Fatalf("before: %+v", hits)
	}
	NoErr(t, f.Search.ProjectContent(t.Context(), store.SectionTexts{
		OID: a, Path: "d/renamed.md", Title: "Renamed",
		Sections: []store.SectionText{{Ordinal: 1, Heading: "Alpha", Body: "numbat content here"}},
	}), "reproject")
	if hits := seSearch(t, f, store.SearchQuery{Text: "wombat"}); len(hits) != 0 {
		t.Fatalf("old text must be gone: %+v", hits)
	}
	hits := seSearch(t, f, store.SearchQuery{Text: "numbat"})
	if len(hits) != 1 || hits[0].Path != "d/renamed.md" {
		t.Fatalf("new text: %+v", hits)
	}
	if docs := seSearch(t, f, store.SearchQuery{Text: "one.md", Kinds: []string{store.SearchKindDoc}}); len(docs) != 0 {
		t.Fatalf("old path must be gone: %+v", docs)
	}
	if docs := seSearch(t, f, store.SearchQuery{Text: "renamed", Kinds: []string{store.SearchKindDoc}}); len(docs) != 1 {
		t.Fatalf("new path: %+v", docs)
	}
}

// seReextract stores a content again (a re-extraction replaces its sections behind the projection's back) and
// projects the new text: searching must neither fail nor find the old text (decisions/search-fts-orphans.md).
func seReextract(t *testing.T, f *SearchFixture) {
	seDoc(t, f, 1, "d/one.md", "One", [2]string{"Alpha", "wombat content here"}, [2]string{"Beta", "wombat again"})
	seDoc(t, f, 1, "d/one.md", "One", [2]string{"Alpha", "numbat content here"})
	if hits := seSections(seSearch(t, f, store.SearchQuery{Text: "wombat"})); len(hits) != 0 {
		t.Fatalf("old text must be gone: %+v", hits)
	}
	if hits := seSections(seSearch(t, f, store.SearchQuery{Text: "numbat"})); len(hits) != 1 {
		t.Fatalf("new text: %+v", hits)
	}
	if f.Integrity != nil {
		f.Integrity(t)
	}
}

func seProjected(t *testing.T, f *SearchFixture) {
	a, b := seTwo(t, f)
	c := ctRecord(t, 3)
	ctPut(t, &f.Contents, c)
	got, err := f.Search.Projected(t.Context(), []core.ContentOID{a, b, c.OID, ctOID(t, 99)})
	NoErr(t, err, "Projected")
	if len(got) != 2 || !got[a] || !got[b] {
		t.Fatalf("projected: %v", got)
	}
	if got, err = f.Search.Projected(t.Context(), nil); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v %v", got, err)
	}
	many := make([]core.ContentOID, store.MaxLimit+1)
	for i := range many {
		many[i] = ctOID(t, 1000+i)
	}
	if _, err := f.Search.Projected(t.Context(), many); err == nil {
		t.Fatal("more than MaxLimit oids must fail")
	}
}

func seRebuild(t *testing.T, f *SearchFixture) {
	a, b := seTwo(t, f)
	NoErr(t, f.Search.Rebuild(t.Context()), "Rebuild")
	if hits := seSearch(t, f, store.SearchQuery{Text: "daemon"}); len(hits) != 0 {
		t.Fatalf("after Rebuild: %+v", hits)
	}
	if got, err := f.Search.Projected(t.Context(), []core.ContentOID{a, b}); err != nil || len(got) != 0 {
		t.Fatalf("Projected after Rebuild: %v %v", got, err)
	}
	NoErr(t, f.Search.Rebuild(t.Context()), "Rebuild twice")
	seTwo2 := store.SectionTexts{
		OID: a, Path: "docs/guide.md", Title: "Guide",
		Sections: []store.SectionText{{Ordinal: 1, Heading: "Install", Body: "daemon again"}},
	}
	NoErr(t, f.Search.ProjectContent(t.Context(), seTwo2), "project after Rebuild")
	if hits := seSections(seSearch(t, f, store.SearchQuery{Text: "daemon"})); len(hits) != 1 {
		t.Fatalf("after catch-up: %+v", hits)
	}
}

func seLimits(t *testing.T, f *SearchFixture) {
	for n := range 120 {
		seDoc(t, f, n+1, fmt.Sprintf("many/%03d.md", n), "Many", [2]string{"S", fmt.Sprintf("common word %d", n)})
	}
	sec := []string{store.SearchKindSection}
	if got := seSearch(t, f, store.SearchQuery{Text: "common", Kinds: sec}); len(got) != store.SearchDefaultLimit {
		t.Fatalf("default limit: %d", len(got))
	}
	if got := seSearch(t, f, store.SearchQuery{Text: "common", Kinds: sec, Limit: 5}); len(got) != 5 {
		t.Fatalf("limit 5: %d", len(got))
	}
	if got := seSearch(t, f, store.SearchQuery{Text: "common", Kinds: sec, Limit: 1000}); len(got) != store.SearchMaxLimit {
		t.Fatalf("max limit: %d", len(got))
	}
	if got := seSearch(t, f, store.SearchQuery{Text: "common", Limit: -3}); len(got) != store.SearchDefaultLimit {
		t.Fatalf("negative limit: %d", len(got))
	}
}

func seOperators(t *testing.T, f *SearchFixture) {
	seTwo(t, f)
	for _, text := range []string{`daemon OR zebra`, `daemon NOT restart`, `title:daemon`, `dae*`, `(daemon`, `daemon" `, `^daemon`, `NEAR(daemon restart)`, `"`, `-daemon`} {
		if _, err := f.Search.Search(t.Context(), store.SearchQuery{Text: text}); err != nil {
			t.Fatalf("%q must be plain text, got %v", text, err)
		}
	}
	if hits := seSections(seSearch(t, f, store.SearchQuery{Text: "daemon OR zebra"})); len(hits) != 0 {
		t.Fatalf("OR is a word, so every word must match: %+v", hits)
	}
	// As an operator NOT would drop the daemon section (it says restart); as a word, "not" is the start of the
	// section's path (notes/ideas.md), so the section is a hit.
	if hits := seSections(seSearch(t, f, store.SearchQuery{Text: "daemon NOT restart"})); len(hits) != 1 {
		t.Fatalf("NOT is a word: %+v", hits)
	}
}

func seUnknown(t *testing.T, f *SearchFixture) {
	a, _ := seTwo(t, f)
	err := f.Search.ProjectContent(t.Context(), store.SectionTexts{OID: ctOID(t, 77), Path: "p", Title: "t"})
	if !isNotFound(err) {
		t.Fatalf("unknown content: %v", err)
	}
	err = f.Search.ProjectContent(t.Context(), store.SectionTexts{
		OID: a, Path: "docs/guide.md", Title: "Guide",
		Sections: []store.SectionText{{Ordinal: 42, Body: "wombat"}},
	})
	if !isNotFound(err) {
		t.Fatalf("unknown section: %v", err)
	}
	if hits := seSearch(t, f, store.SearchQuery{Text: "daemon", Kinds: []string{store.SearchKindSection}}); len(hits) == 0 {
		t.Fatal("a rejected projection must leave the old rows")
	}
}

func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), store.ErrNotFound.Error())
}

func seKeys(t *testing.T, f *SearchFixture) {
	a, _ := seTwo(t, f)
	hits := seSections(seSearch(t, f, store.SearchQuery{Text: "usage"}))
	if len(hits) == 0 || hits[0].OID != a || hits[0].Ordinal != 2 || hits[0].Path != "docs/guide.md" || hits[0].Line != 20 {
		t.Fatalf("natural keys: %+v", hits)
	}
}

// sePrefixWords: a word matches the start of a word, and the snippet's ranges mark the typed part.
func sePrefixWords(t *testing.T, f *SearchFixture) {
	a, _ := seTwo(t, f)
	secs := seSections(seSearch(t, f, store.SearchQuery{Text: "instal"}))
	if len(secs) != 1 || secs[0].OID != a || secs[0].Ordinal != 1 {
		t.Fatalf("prefix: %+v", secs)
	}
	h := secs[0]
	if len(h.SnippetRanges) == 0 {
		t.Fatalf("no snippet ranges: %+v", h)
	}
	r := []rune(h.Snippet)
	for _, x := range h.SnippetRanges {
		if got := strings.ToLower(string(r[x.Start:x.End])); got != "instal" {
			t.Fatalf("range %v marks %q in %q", x, got, h.Snippet)
		}
	}
	if strings.ContainsAny(h.Snippet, "\x02\x03") {
		t.Fatalf("markers left in %q", h.Snippet)
	}
}

// seAnyWords: AnyWords finds sections with one of the words, those with more of them first.
func seAnyWords(t *testing.T, f *SearchFixture) {
	seTwo(t, f)
	if secs := seSections(seSearch(t, f, store.SearchQuery{Text: "daemon zebra"})); len(secs) != 0 {
		t.Fatalf("every word: %+v", secs)
	}
	secs := seSections(seSearch(t, f, store.SearchQuery{Text: "daemon zebra", AnyWords: true}))
	if len(secs) != 3 {
		t.Fatalf("any word: want the 3 daemon sections, got %+v", secs)
	}
}

// seNames: the names of projected contents, once per content; unprojected contents are absent.
func seNames(t *testing.T, f *SearchFixture) {
	a, b := seTwo(t, f)
	got, err := f.Search.Names(t.Context(), []core.ContentOID{a, b, a, ctOID(t, 99)})
	NoErr(t, err, "Names")
	if len(got) != 2 {
		t.Fatalf("names: %+v", got)
	}
	for _, n := range got {
		switch n.OID {
		case a:
			if n.Path != "docs/guide.md" || n.Title != "Guide" || len(n.Headings) != 2 || n.Headings[0].Heading != "Install" || n.Headings[1].Line != 20 {
				t.Fatalf("a: %+v", n)
			}
		case b:
			if n.Path != "notes/ideas.md" || len(n.Headings) != 1 || n.Headings[0].Ordinal != 1 {
				t.Fatalf("b: %+v", n)
			}
		default:
			t.Fatalf("unexpected %+v", n)
		}
	}
}
