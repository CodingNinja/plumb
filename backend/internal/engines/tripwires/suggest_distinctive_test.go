package tripwires

import (
	"reflect"
	"testing"
)

// Rules 1 to 5 of decisions/gf-04-watches.md over real option titles (a new project's decision records): a title
// word becomes a watch only when it is a distinctive term; ordinary words such as "files" or "another" never do.
func TestSuggestDistinctiveTitleRules(t *testing.T) {
	cases := []struct {
		title, outcome string
		want           []string // kind:pattern, in order
	}{
		// Rule 1: the lexicon (a package watch); rule 3: capital letters inside the word.
		{"PostgreSQL, with PostGIS or TimescaleDB", "rejected", []string{"package:postgresql", "keyword:postgis", "keyword:timescaledb"}},
		// Rule 3 for short upper-case names.
		{"A small VPS", "rejected", []string{"keyword:vps"}},
		{"GFS", "rejected", []string{"keyword:gfs"}},
		{"BOM ACCESS", "rejected", []string{"keyword:bom", "keyword:access"}},
		{"A columnar database server such as ClickHouse", "rejected", []string{"keyword:clickhouse"}},
		{"DuckDB's own database file as the store", "rejected", []string{"keyword:duckdb"}},
		// Rule 2: a digit, hyphen or underscore, at least 3 characters ("2" and "M8" are too short).
		{"Neural gap-filler (option 2)", "deferred", []string{"keyword:gap-filler"}},
		{"One cube per source with issued_time as a dimension, appended to as issues arrive", "rejected", []string{"keyword:issued_time"}},
		// Rule 4: a capital letter mid-sentence, not after a full stop or colon, at least 4 characters.
		{"Another language (Rust, for example)", "deferred", []string{"keyword:rust"}},
		{"A versioned grid store such as Icechunk", "deferred", []string{"keyword:icechunk"}},
		// Rule 5: a title of one or two words is the option's name.
		{"Dagster", "deferred", []string{"keyword:dagster"}},
		// Nothing distinctive: no watch at all.
		{"Storing files in order", "rejected", nil},
		{"Hashing each step's source file", "rejected", nil},
		{"Building everything again each night", "rejected", nil},
		{"An orchestrator's own database", "deferred", nil},
		{"Every kind of fishing given equal weight", "rejected", nil},
		// A capital after a full stop or a colon is the start of a sentence, not a name.
		{"Cron jobs. Another scheduler: Something else", "rejected", nil},
		// A chosen option is never watched.
		{"Python 3.12", "chosen", nil},
	}
	for _, c := range cases {
		var got []string
		for _, s := range Suggest(Option{DecisionKey: "adr:1", Title: c.title, Outcome: c.outcome}) {
			got = append(got, s.Kind+":"+s.Pattern)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.title, got, c.want)
		}
	}
}

// Subject tokens keep the older rule (word shape, MinKeywordLen letters, not a stop word): the distinctive-term
// rules apply only to a title.
func TestSuggestSubjectTokensKeepKeywordRule(t *testing.T) {
	got := Suggest(Option{DecisionKey: "d", Outcome: "rejected", Title: "Dagster",
		SubjectTokens: `["files","order","Rust"]`})
	var pats []string
	for _, s := range got {
		pats = append(pats, s.Pattern)
	}
	if !reflect.DeepEqual(pats, []string{"files", "order"}) {
		t.Errorf("subject tokens gave %v, want [files order] (Rust is under MinKeywordLen; the title is not read)", pats)
	}
}

func TestTitleTokensKnowWhatCameBefore(t *testing.T) {
	toks := titleTokens(`Wait. Then "Name" (Other), x: Label`)
	type tk struct {
		text      string
		index     int
		afterStop bool
	}
	var got []tk
	for _, x := range toks {
		got = append(got, tk{x.text, x.index, x.afterStop})
	}
	want := []tk{{"Wait.", 0, false}, {"Then", 1, true}, {"Name", 2, false}, {"Other", 3, false}, {"x", 4, false}, {"Label", 5, true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tokens %+v, want %+v", got, want)
	}
}

func TestTextsWithWordUsesTheCheckTest(t *testing.T) {
	texts := []string{
		"We keep FILES here, and files there.", // counted once
		"profiles and filesystem are other words",
		"a gap-filler model",
		"gap-fillers are not the word",
		"files",
	}
	got := TextsWithWord([]string{"files", "Files", "gap-filler", "dagster"}, texts)
	want := map[string]int{"files": 2, "gap-filler": 1, "dagster": 0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counts %v, want %v", got, want)
	}
	// The same verdict as Check, text by text.
	for i, body := range texts {
		hits := Check([]Tripwire{{ID: "w", DecisionKey: "d", Kind: KindKeyword, Pattern: "files", Enabled: true}},
			&Sources{Texts: []Text{{Source: SourceDoc, Path: "a.md", Body: body}}})
		if want := i == 0 || i == 4; (len(hits) > 0) != want {
			t.Errorf("text %d: Check found %d hits, TextsWithWord counts it %v", i, len(hits), want)
		}
	}
}

func TestCommonWordLimit(t *testing.T) {
	for _, c := range []struct{ docs, want int }{{0, 3}, {11, 3}, {30, 3}, {31, 4}, {40, 4}, {41, 5}, {1000, 100}} {
		if got := CommonWordLimit(c.docs); got != c.want {
			t.Errorf("CommonWordLimit(%d) = %d, want %d", c.docs, got, c.want)
		}
	}
}

// The hit's file is the finding's subject path; the fingerprint inputs (subject key, evidence key) do not change.
func TestCandidatesSubjectPathIsTheHitFile(t *testing.T) {
	cs, err := Candidates(asJudged([]Hit{{TripwireID: "w", DecisionKey: "adr:2", Kind: KindKeyword, Pattern: "dagster",
		Source: SourceDoc, Path: "docs/specs/ingest.md", Line: 9}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Subject.Path != "docs/specs/ingest.md" || cs[0].Subject.ID != "adr:2" ||
		cs[0].SubjectKey != "adr:2" || cs[0].EvidenceKey != "w|doc|docs/specs/ingest.md" {
		t.Errorf("candidate %+v", cs)
	}
}
