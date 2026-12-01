package tripwires

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestWatchIDStableAndSeparated(t *testing.T) {
	a := WatchID("repo", "d1", KindPackage, "ioredis")
	if a != WatchID("repo", "d1", KindPackage, "ioredis") {
		t.Fatal("same inputs must give the same id")
	}
	if !strings.HasPrefix(a, "w_") || len(a) != 2+16 {
		t.Errorf("id shape %q", a)
	}
	for name, other := range map[string]string{
		"repo":     WatchID("repo2", "d1", KindPackage, "ioredis"),
		"decision": WatchID("repo", "d2", KindPackage, "ioredis"),
		"kind":     WatchID("repo", "d1", KindKeyword, "ioredis"),
		"pattern":  WatchID("repo", "d1", KindPackage, "redis"),
	} {
		if other == a {
			t.Errorf("changing the %s must change the id", name)
		}
	}
	// Field boundaries matter: moving a character between fields is a different watch.
	if WatchID("r", "ab", KindKeyword, "c") == WatchID("r", "a", KindKeyword, "bc") {
		t.Error("ids collide across field boundaries")
	}
}

func TestWatchTextPlainWords(t *testing.T) {
	for kind, want := range map[string]string{
		KindPackage:  "Plumb will tell you if ioredis starts being used here",
		KindImport:   "Plumb will tell you if something starts importing ioredis",
		KindPathGlob: "Plumb will tell you if a file that matches ioredis turns up",
		KindKeyword:  "Plumb will tell you if “ioredis” comes up in a document",
	} {
		if got := WatchText(kind, "ioredis"); got != want {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
}

func TestDeriveDedupesOrdersAndCaps(t *testing.T) {
	opts := []Option{
		{Title: "Use ioredis", Outcome: "rejected", SubjectTokens: `["ioredis","redis"]`},
		{Title: "again", Outcome: "deferred", SubjectTokens: `["ioredis","memcached"]`}, // ioredis repeats
		{Title: "chosen", Outcome: "chosen", SubjectTokens: `["kafka"]`},                // not rejected: none
	}
	got := Derive("repo", "d1", opts)
	var pats []string
	for i, w := range got {
		pats = append(pats, w.Kind+":"+w.Pattern)
		if w.Ordinal != i || w.DecisionKey != "d1" || w.ID != WatchID("repo", "d1", w.Kind, w.Pattern) ||
			w.Text != WatchText(w.Kind, w.Pattern) {
			t.Errorf("watch %d = %+v", i, w)
		}
	}
	want := []string{"package:ioredis", "package:redis", "package:memcached"}
	if !reflect.DeepEqual(pats, want) {
		t.Errorf("watches = %v, want %v", pats, want)
	}

	var many []Option
	for i := range 10 {
		many = append(many, Option{Outcome: "rejected", SubjectTokens: fmt.Sprintf(`["gadget%da","gadget%db","gadget%dc"]`, i, i, i)})
	}
	if got := Derive("repo", "d1", many); len(got) != MaxSuggestedPerDecision {
		t.Errorf("cap: %d watches, want %d", len(got), MaxSuggestedPerDecision)
	}
	if got := Derive("repo", "d1", nil); len(got) != 0 {
		t.Errorf("no options gave %d watches", len(got))
	}
}

func TestFromPhrase(t *testing.T) {
	cases := []struct {
		in, kind, pat string
		bad           bool
	}{
		{"ioredis", KindPackage, "ioredis", false},
		{"  IORedis  ", KindPackage, "ioredis", false},
		{"github.com/go-redis/redis", KindImport, "github.com/go-redis/redis", false},
		{"src/legacy/**", KindPathGlob, "src/legacy/**", false},
		{"legacy/", KindPathGlob, "legacy/", false},
		{"*.proto", KindPathGlob, "*.proto", false},
		{"Sticky   Sessions", KindKeyword, "sticky sessions", false},
		{"banana", KindKeyword, "banana", false},
		{"src/main.go", KindKeyword, "src/main.go", false}, // a file name is a phrase, not an import path
		{"a", "", "", true},
		{"   ", "", "", true},
		{strings.Repeat("x", MaxPatternLen+1), "", "", true},
	}
	for _, c := range cases {
		kind, pat, err := FromPhrase(c.in)
		if c.bad {
			if err != ErrPhrase {
				t.Errorf("%q: err = %v, want ErrPhrase", c.in, err)
			}
			continue
		}
		if err != nil || kind != c.kind || pat != c.pat {
			t.Errorf("%q: %s %q %v, want %s %q", c.in, kind, pat, err, c.kind, c.pat)
		}
	}
}

// Effective is the watches a person sees on a decision page: suggested ones first, switched off only by the person,
// then the person's own, oldest first.
func TestEffectiveRules(t *testing.T) {
	sug := Derive("repo", "d1", []Option{{Outcome: "rejected", SubjectTokens: `["ioredis","memcached"]`}})
	if len(sug) != 2 {
		t.Fatalf("setup: %d suggestions", len(sug))
	}
	ov := []Override{
		{ID: sug[0].ID, DecisionKey: "d1", Kind: sug[0].Kind, Pattern: sug[0].Pattern, Enabled: false, At: 5}, // switch off
		{ID: "w_b", DecisionKey: "d1", Kind: KindKeyword, Pattern: "later", Enabled: true, At: 20},
		{ID: "w_a", DecisionKey: "d1", Kind: KindKeyword, Pattern: "earlier", Enabled: false, At: 10},
		{ID: "w_c", DecisionKey: "d1", Kind: KindKeyword, Pattern: "tie", Enabled: true, At: 20},
	}
	got := Effective(sug, ov)
	type row struct {
		pat, source string
		on          bool
	}
	var rows []row
	for _, w := range got {
		rows = append(rows, row{w.Pattern, w.Source, w.On})
	}
	want := []row{
		{"ioredis", WatchSuggested, false}, // the person switched it off
		{"memcached", WatchSuggested, true},
		{"earlier", WatchPerson, false},
		{"later", WatchPerson, true},
		{"tie", WatchPerson, true}, // same time: by id
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v\nwant   %+v", rows, want)
	}
	if got[2].Text != WatchText(KindKeyword, "earlier") {
		t.Errorf("person watch text %q", got[2].Text)
	}

	// An override that switches a suggested watch back on, or no overrides at all, leaves everything on.
	ov[0].Enabled = true
	for _, w := range Effective(sug, ov[:1]) {
		if !w.On {
			t.Errorf("%s should be on", w.Pattern)
		}
	}
	if got := Effective(nil, nil); len(got) != 0 {
		t.Errorf("nothing in, %d out", len(got))
	}
}

// A person adding a phrase a suggestion already has meets it on one id: no duplicate row.
func TestEffectivePersonPhraseMeetsSuggestion(t *testing.T) {
	sug := Derive("repo", "d1", []Option{{Outcome: "rejected", SubjectTokens: `["ioredis"]`}})
	kind, pat, _ := FromPhrase("IORedis")
	id := WatchID("repo", "d1", kind, pat)
	if id != sug[0].ID {
		t.Fatalf("person phrase id %s differs from suggestion %s", id, sug[0].ID)
	}
	got := Effective(sug, []Override{{ID: id, DecisionKey: "d1", Kind: kind, Pattern: pat, Enabled: false}})
	if len(got) != 1 || got[0].Source != WatchSuggested || got[0].On {
		t.Errorf("got %+v", got)
	}
}

// Rule A (dw-02): a suggested watch does not count a hit in a document that discusses decisions; the person's own
// watch counts everywhere. The decision's own document never counts for either.
func TestCheckDiscussionAndExceptPath(t *testing.T) {
	texts := []Text{
		{Source: SourceDoc, Path: "docs/design.md", Body: "We looked at ioredis and said no", Discussion: true},
		{Source: SourceDoc, Path: "docs/setup.md", Body: "install ioredis first"},
		{Source: SourceDoc, Path: "docs/adr/0001.md", Body: "ioredis rejected"},
	}
	src := &Sources{Texts: texts}
	mk := func(id string, suggested bool, kind, pat string) Tripwire {
		return Tripwire{ID: id, DecisionKey: "d", Kind: kind, Pattern: pat, Enabled: true, Suggested: suggested, ExceptPath: "docs/adr/0001.md"}
	}
	paths := func(hits []Hit) []string {
		var p []string
		for _, h := range hits {
			p = append(p, h.Path)
		}
		return p
	}
	cases := []struct {
		name string
		tw   Tripwire
		want []string
	}{
		{"suggested word skips discussion", mk("a", true, KindPackage, "ioredis"), []string{"docs/setup.md"}},
		{"person word counts in discussion", mk("b", false, KindPackage, "ioredis"), []string{"docs/design.md", "docs/setup.md"}},
		{"suggested phrase skips discussion", mk("c", true, KindKeyword, "install ioredis"), []string{"docs/setup.md"}},
		{"person phrase counts in discussion", mk("d", false, KindKeyword, "said no"), []string{"docs/design.md"}},
		{"suggested phrase in discussion only", mk("e", true, KindKeyword, "said no"), nil},
	}
	for _, c := range cases {
		hits := Check([]Tripwire{c.tw}, src)
		if got := paths(hits); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: paths %v, want %v", c.name, got, c.want)
		}
		for _, h := range hits {
			if h.Suggested != c.tw.Suggested {
				t.Errorf("%s: hit.Suggested = %v", c.name, h.Suggested)
			}
		}
	}
	// The exception also holds for path globs.
	glob := mk("g", true, KindPathGlob, "docs/adr/*")
	if hits := Check([]Tripwire{glob}, &Sources{Paths: []string{"docs/adr/0001.md", "docs/adr/0002.md"}}); len(hits) != 1 || hits[0].Path != "docs/adr/0002.md" {
		t.Errorf("glob hits %+v", hits)
	}
}

// The word index must agree with the plain per-text search: same hits, same order, same cap, whatever the case.
func TestCheckWordIndexParity(t *testing.T) {
	var texts []Text
	for i := range 30 { // more than MaxHitsPerTripwire matching documents
		texts = append(texts, Text{Source: SourceDoc, Path: fmt.Sprintf("docs/%02d.md", 29-i), ContentOID: "o",
			Body: "intro\nUse IORedis here\n" + strings.Repeat("x ", i)})
	}
	texts = append(texts,
		Text{Source: SourceProposal, Body: "switch to ioredis"},
		Text{Source: SourceDoc, Path: "docs/near.md", Body: "ioredisx and myioredis and ioredis_2"}, // not whole words
		Text{Source: SourceDoc, Path: "docs/utf.md", Body: "İ ioredis"},
	)
	tw := []Tripwire{
		{ID: "w", DecisionKey: "d", Kind: KindKeyword, Pattern: "ioredis", Enabled: true},
		{ID: "p", DecisionKey: "d", Kind: KindKeyword, Pattern: "use ioredis", Enabled: true}, // phrase path
	}
	hits := Check(tw, &Sources{Texts: texts})
	var word, phrase []Hit
	for _, h := range hits {
		if h.TripwireID == "w" {
			word = append(word, h)
		} else {
			phrase = append(phrase, h)
		}
	}
	if len(word) != MaxHitsPerTripwire || len(phrase) != MaxHitsPerTripwire {
		t.Fatalf("hits per tripwire: word %d phrase %d, want %d", len(word), len(phrase), MaxHitsPerTripwire)
	}
	// Ordered by source then path, so the proposal sorts after docs and the first docs are docs/00...
	if word[0].Path != "docs/00.md" || word[0].Line != 2 || word[0].Excerpt != "Use IORedis here" {
		t.Errorf("first word hit %+v", word[0])
	}
	for i := range phrase {
		if phrase[i].Path != word[i].Path {
			t.Fatalf("hit %d: phrase %q vs word %q", i, phrase[i].Path, word[i].Path)
		}
	}
	for _, h := range word {
		if h.Path == "docs/near.md" {
			t.Errorf("matched inside a longer word: %+v", h)
		}
	}
}

func TestCheckTextOverLimitIgnoresTail(t *testing.T) {
	body := strings.Repeat("a ", MaxTextBytes/2) + " ioredis"
	hits := Check([]Tripwire{{ID: "w", DecisionKey: "d", Kind: KindPackage, Pattern: "ioredis", Enabled: true}},
		&Sources{Texts: []Text{{Source: SourceDoc, Path: "big.md", Body: body}}})
	if len(hits) != 0 {
		t.Errorf("a word past MaxTextBytes matched: %+v", hits)
	}
}

// The decisions engine stores subject_tokens as the adapter's kind/value objects. Suggest must read those, not
// quietly fall back to the option title.
func TestSuggestReadsKindValueSubjectTokens(t *testing.T) {
	got := Suggest(Option{DecisionKey: "d", Outcome: "rejected", Title: "Something unrelated",
		SubjectTokens: `[{"kind":"framework","value":"Redis"},{"kind":"path","value":"src/cache/"}]`})
	var pats []string
	for _, s := range got {
		pats = append(pats, s.Kind+":"+s.Pattern)
	}
	want := []string{"package:redis", "path_glob:src/cache/**"}
	if !reflect.DeepEqual(pats, want) {
		t.Errorf("suggestions %v, want %v", pats, want)
	}
}

// The evidence detail says who made the watch, so Today can keep suggested hits out and show a person's own.
func TestCandidatesDetailNamesTheWatchSource(t *testing.T) {
	hits := []Hit{
		{TripwireID: "a", DecisionKey: "adr:1", Kind: KindKeyword, Pattern: "binnacle", Source: SourceDoc, Path: "docs/x.md", Line: 3, Suggested: true},
		{TripwireID: "b", DecisionKey: "adr:1", Kind: KindKeyword, Pattern: "binnacle", Source: SourceDoc, Path: "docs/x.md", Line: 3},
	}
	cs, err := Candidates(asJudged(hits))
	if err != nil || len(cs) != 2 {
		t.Fatalf("candidates %v, err %v", len(cs), err)
	}
	want := map[string]bool{"a": true, "b": false}
	for _, c := range cs {
		id := strings.SplitN(c.EvidenceKey, "|", 2)[0]
		if got := SuggestedHit(c.Evidence[0].Detail); got != want[id] {
			t.Errorf("tripwire %s: SuggestedHit = %v, want %v (detail %s)", id, got, want[id], c.Evidence[0].Detail)
		}
	}
}

// Details written before the "watch" field existed, and anything that is not an object, read as a person's watch:
// an old finding must not vanish from Today.
func TestSuggestedHitReadsOldAndBrokenDetails(t *testing.T) {
	for detail, want := range map[string]bool{
		`{"decision":"adr:1","tripwire":"t","count":1}`: false,
		`{"watch":"suggested"}`:                         true,
		`{"watch":"person"}`:                            false,
		`{"watch":""}`:                                  false,
		`not json`:                                      false,
		``:                                              false,
		`[]`:                                            false,
	} {
		if got := SuggestedHit([]byte(detail)); got != want {
			t.Errorf("SuggestedHit(%q) = %v, want %v", detail, got, want)
		}
	}
}
