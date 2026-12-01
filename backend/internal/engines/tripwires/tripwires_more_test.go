package tripwires

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/engine"
)

func TestSuggestMaxThreeAndOrder(t *testing.T) {
	got := Suggest(Option{DecisionKey: "d", Outcome: "rejected",
		SubjectTokens: `["binnacle","internal/cache","redis","ioredis","src/old/**","lantern"]`})
	if len(got) != MaxSuggestions {
		t.Fatalf("got %+v", got)
	}
	want := []string{KindPackage, KindPackage, KindImport}
	for i, w := range want {
		if got[i].Kind != w {
			t.Fatalf("kind %d: %+v", i, got)
		}
	}
}

func TestSuggestKinds(t *testing.T) {
	cases := []struct {
		tok, kind, pat string
	}{
		{"github.com/foo/bar", KindImport, "github.com/foo/bar"},
		{"src/legacy/", KindPathGlob, "src/legacy/**"},
		{"src/**/*.go", KindPathGlob, "src/**/*.go"},
		{"Binnacle", KindKeyword, "binnacle"},
		{"RedIS", KindPackage, "redis"},
	}
	for _, c := range cases {
		got := Suggest(Option{DecisionKey: "d", Outcome: "deferred", SubjectTokens: `["` + c.tok + `"]`})
		if len(got) != 1 || got[0].Kind != c.kind || got[0].Pattern != c.pat {
			t.Errorf("%q: %+v", c.tok, got)
		}
	}
}

func TestSuggestFiltersAndFallback(t *testing.T) {
	got := Suggest(Option{DecisionKey: "d", Outcome: "rejected", SubjectTokens: `["tiny","service","caching","*","binnacle","BINNACLE"]`})
	if len(got) != 1 || got[0].Pattern != "binnacle" {
		t.Fatalf("got %+v", got)
	}
	for _, tok := range []string{"", "{not json", "null"} {
		got = Suggest(Option{DecisionKey: "d", Outcome: "rejected", Title: "Use Lanternfish (v2)", SubjectTokens: tok})
		if len(got) != 1 || got[0].Pattern != "lanternfish" {
			t.Errorf("tokens %q: %+v", tok, got)
		}
	}
	long := strings.Repeat("a", MaxPatternLen+1)
	if got := Suggest(Option{Outcome: "rejected", SubjectTokens: `["` + long + `"]`}); len(got) != 0 {
		t.Fatalf("long %+v", got)
	}
	for _, o := range []string{"", "accepted", "chosen", "Rejected"} {
		if Suggest(Option{Outcome: o, SubjectTokens: `["ioredis"]`}) != nil {
			t.Errorf("outcome %q", o)
		}
	}
}

func TestSuggestDeterministicObjectTokens(t *testing.T) {
	o := Option{DecisionKey: "d", Outcome: "rejected", SubjectTokens: `{"b":["zebrafish"],"a":["aardvark"]}`}
	first := Suggest(o)
	if len(first) != 2 || first[0].Pattern != "aardvark" {
		t.Fatalf("got %+v", first)
	}
	for i := 0; i < 20; i++ {
		if !reflect.DeepEqual(first, Suggest(o)) {
			t.Fatal("not deterministic")
		}
	}
}

func TestCheckDisabledAndInvalidIgnored(t *testing.T) {
	src := &Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", Body: "ioredis"}}}
	tws := []Tripwire{
		{ID: "off", DecisionKey: "d", Kind: KindPackage, Pattern: "ioredis"},
		{ID: "nopat", DecisionKey: "d", Kind: KindPackage, Enabled: true},
		{ID: "nokey", Kind: KindPackage, Pattern: "ioredis", Enabled: true},
		{ID: "long", DecisionKey: "d", Kind: KindKeyword, Pattern: strings.Repeat("x", MaxPatternLen+1), Enabled: true},
	}
	if hits := Check(tws, src); len(hits) != 0 {
		t.Fatalf("hits %+v", hits)
	}
	if hits := Check(nil, src); len(hits) != 0 {
		t.Fatal("nil tripwires")
	}
	if hits := Check([]Tripwire{{ID: "t", DecisionKey: "d", Kind: KindPackage, Pattern: "x", Enabled: true}}, &Sources{}); len(hits) != 0 {
		t.Fatal("empty sources")
	}
}

func TestCheckWholeWordAndCase(t *testing.T) {
	tw := []Tripwire{{ID: "t", DecisionKey: "d", Kind: KindKeyword, Pattern: "redis", Enabled: true}}
	for body, want := range map[string]bool{
		"use Redis here": true, "ioredis": false, "redis_pool": false, "redis-cluster": true, "(REDIS)": true, "redisx": false,
	} {
		hits := Check(tw, &Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", Body: body}}})
		if (len(hits) == 1) != want {
			t.Errorf("%q: %+v", body, hits)
		}
	}
}

func TestCheckLineAndExcerpt(t *testing.T) {
	tw := []Tripwire{{ID: "t", DecisionKey: "d", Kind: KindKeyword, Pattern: "binnacle", Enabled: true}}
	hits := Check(tw, &Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", ContentOID: "oid1", Body: "a\nb\n  we want Binnacle now  \nc"}}})
	if len(hits) != 1 || hits[0].Line != 3 || hits[0].Excerpt != "we want Binnacle now" || hits[0].ContentOID != "oid1" {
		t.Fatalf("%+v", hits)
	}
	long := "binnacle " + strings.Repeat("y", 2000)
	hits = Check(tw, &Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", Body: long}}})
	if len(hits) != 1 || len([]rune(hits[0].Excerpt)) > engine.MaxExcerpt {
		t.Fatalf("hits %+v", hits)
	}
}

func TestCheckTextBoundedBytes(t *testing.T) {
	tw := []Tripwire{{ID: "t", DecisionKey: "d", Kind: KindKeyword, Pattern: "needle", Enabled: true}}
	body := strings.Repeat("x ", MaxTextBytes) + " needle"
	if hits := Check(tw, &Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", Body: body}}}); len(hits) != 0 {
		t.Fatalf("beyond the cap matched: %+v", hits)
	}
}

func TestCheckDependencyAndImportKinds(t *testing.T) {
	deps := []Dependency{{"npm", "ioredis", "package.json", 3}, {"go", "github.com/foo/bar/v2", "go.mod", 5}, {"npm", "redis-mock", "package.json", 4}}
	imps := []ImportLine{
		{"a.go", 1, `import "github.com/foo/bar/sub"`},
		{"b.py", 2, "from ioredis import x"},
		{"c.ts", 3, `const r = require('ioredis')`},
		{"d.ts", 4, `import "github.com/foo/barista"`},
	}
	src := &Sources{Dependencies: deps, Imports: imps}
	count := func(kind, pat string) []Hit {
		return Check([]Tripwire{{ID: "t", DecisionKey: "d", Kind: kind, Pattern: pat, Enabled: true}}, src)
	}
	if h := count(KindPackage, "ioredis"); len(h) != 3 {
		t.Fatalf("package ioredis %+v", h)
	}
	if h := count(KindImport, "github.com/foo/bar"); len(h) != 2 {
		t.Fatalf("import %+v", h)
	}
	if h := count(KindKeyword, "redis"); len(h) != 1 || h[0].Path != "package.json" || h[0].Line != 4 {
		t.Fatalf("keyword %+v", h)
	}
	if h := count(KindPackage, "IOREDIS"); len(h) != 3 {
		t.Fatalf("case %+v", h)
	}
}

func TestCheckPathGlob(t *testing.T) {
	paths := []string{"src/legacy/a.go", "src/legacy/x/b.go", "src/new/c.go", "a/b/main.go", "main.go", "README.md"}
	cases := map[string]int{
		"src/legacy/**": 2, "src/legacy/": 2, "src/legacy/*": 1, "*.go": 5, "src/**/*.go": 3, "**/main.go": 2,
		"src/leg?cy/*.go": 1, "./src/new/*": 1, "nomatch/**": 0,
	}
	for g, want := range cases {
		hits := Check([]Tripwire{{ID: "t", DecisionKey: "d", Kind: KindPathGlob, Pattern: g, Enabled: true}}, &Sources{Paths: paths})
		if len(hits) != want {
			t.Errorf("%q: got %d want %d: %+v", g, len(hits), want, hits)
		}
	}
	hits := Check([]Tripwire{{ID: "t", DecisionKey: "d", Kind: KindPathGlob, Pattern: "*.md", Enabled: true}},
		&Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", Body: "*.md"}}})
	if len(hits) != 0 {
		t.Fatalf("%+v", hits)
	}
}

func TestCheckCapAndOrder(t *testing.T) {
	var texts []Text
	for i := 99; i >= 0; i-- {
		texts = append(texts, Text{Source: SourceDoc, Path: fmt.Sprintf("d/%03d.md", i), Body: "binnacle"})
	}
	tws := []Tripwire{
		{ID: "b", DecisionKey: "d2", Kind: KindKeyword, Pattern: "binnacle", Enabled: true},
		{ID: "a", DecisionKey: "d1", Kind: KindKeyword, Pattern: "binnacle", Enabled: true},
	}
	hits := Check(tws, &Sources{Texts: texts})
	if len(hits) != 2*MaxHitsPerTripwire {
		t.Fatalf("len %d", len(hits))
	}
	if hits[0].TripwireID != "a" || hits[0].Path != "d/000.md" || hits[MaxHitsPerTripwire].TripwireID != "b" {
		t.Fatalf("order %+v", hits[0])
	}
	again := Check([]Tripwire{tws[1], tws[0]}, &Sources{Texts: texts})
	if !reflect.DeepEqual(hits, again) {
		t.Fatal("input order changed the result")
	}
}

func TestCandidatesGroupingAndProposal(t *testing.T) {
	tw := []Tripwire{{ID: "t1", DecisionKey: "adr:0007", Kind: KindKeyword, Pattern: "binnacle", Enabled: true}}
	hits := Check(tw, &Sources{Texts: []Text{
		{Source: SourceDoc, Path: "a.md", ContentOID: "o", Body: "binnacle\nbinnacle"},
		{Source: SourceDoc, Path: "b.md", Body: "binnacle"},
		{Source: SourceProposal, Body: "binnacle"},
	}})
	if len(hits) != 3 {
		t.Fatalf("hits %+v", hits)
	}
	cs, err := Candidates(asJudged(hits))
	if err != nil || len(cs) != 2 {
		t.Fatalf("cands %d %v", len(cs), err)
	}
	rs, err := engine.NewRuleSet(Rules())
	if err != nil {
		t.Fatal(err)
	}
	for i := range cs {
		c := &cs[i]
		if c.Rule != RuleTripwireHit || c.Severity != engine.Info || c.Subject.Kind != engine.NodeDecision || c.Subject.ID != "adr:0007" {
			t.Fatalf("%+v", c)
		}
		if len(c.Evidence) != 1 || c.Evidence[0].Path == "" {
			t.Fatalf("evidence %+v", c.Evidence)
		}
		if _, err := engine.NewFinding(c, rs); err != nil {
			t.Fatal(err)
		}
	}
	if pm := PriorMatches(hits); len(pm) != 1 || pm[0].TripwireID != "t1" {
		t.Fatalf("%+v", pm)
	}
	a, _ := Candidates(hits)
	b, _ := Candidates(hits)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("candidates not deterministic")
	}
	if cs, _ := Candidates(nil); len(cs) != 0 {
		t.Fatal("nil hits")
	}
	if pm := PriorMatches(nil); len(pm) != 0 {
		t.Fatal("nil prior")
	}
}

func TestPriorMatchesOrderAndDedupe(t *testing.T) {
	hits := []Hit{
		{TripwireID: "z", DecisionKey: "adr:2"}, {TripwireID: "a", DecisionKey: "adr:2"},
		{TripwireID: "z", DecisionKey: "adr:2"}, {TripwireID: "m", DecisionKey: "adr:1"},
	}
	pm := PriorMatches(hits)
	if len(pm) != 3 || pm[0].TripwireID != "m" || pm[1].TripwireID != "a" || pm[2].TripwireID != "z" {
		t.Fatalf("%+v", pm)
	}
}

func TestRulesCatalogue(t *testing.T) {
	rs := Rules()
	if len(rs) != 1 || rs[0].DefaultSeverity != engine.Info {
		t.Fatalf("%+v", rs)
	}
	if _, err := engine.NewRuleSet(rs); err != nil {
		t.Fatal(err)
	}
}
