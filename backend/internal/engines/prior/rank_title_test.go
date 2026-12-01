package prior

import (
	"strings"
	"testing"
)

// TestRankFindsLongDocByTitle: a decision written up at length, among short entries, is found by a proposal that is
// nearly its title; how long the write-up is does not matter.
func TestRankFindsLongDocByTitle(t *testing.T) {
	docs := []Doc{
		{Key: "adr:0001", Title: "Ship the tide chart before the rest of the plan",
			Text: strings.Repeat("Skippers check the tide on a phone in bright sunlight before they leave the marina. ", 15)},
		{Key: "opt:a", Title: "Dagster", Text: "until ingest has more than one step"},
		{Key: "opt:b", Title: "PostgreSQL", Text: "a server to run"},
		{Key: "opt:c", Title: "Cron", Text: "already on every server"},
	}
	got := Rank(Query{Text: "Ship the tide chart first before the rest of the plan"}, docs, nil)
	if len(got) != 1 || got[0].Key != "adr:0001" || got[0].Score < Threshold {
		t.Fatalf("Rank = %+v, want adr:0001 alone", got)
	}
	// A title that shares one word with a longer proposal stays out.
	if got := Rank(Query{Text: "Draw the tide heights in feet for the harbour office"}, docs, nil); len(got) != 0 {
		t.Fatalf("one shared title word passed: %+v", got)
	}
}

// TestRankListsEachSubjectBeforeRepeats: when many entries hit the same subject, another subject the proposal names
// is still listed.
func TestRankListsEachSubjectBeforeRepeats(t *testing.T) {
	// Three deferred Dagster options score higher than the one rejected PostgreSQL option (whose word the other
	// entries use often).
	dagster := "orchestrate keep tables orchestrate keep tables"
	docs := []Doc{
		{Key: "a", Title: "Dagster", Text: dagster}, {Key: "b", Title: "Dagster", Text: dagster}, {Key: "c", Title: "Dagster", Text: dagster},
		{Key: "d", Title: "PostgreSQL", Text: "a server to run, patch and back up for one small table of tides"},
		{Key: "e", Title: "Replicas", Text: "postgresql replicas"}, {Key: "f", Title: "Backups", Text: "postgresql backups"},
		{Key: "g", Title: "Pooling", Text: "postgresql pooling"}, {Key: "h", Title: "Vacuum", Text: "postgresql vacuum"},
	}
	got := Rank(Query{Text: "orchestrate with Dagster and keep tables in PostgreSQL"}, docs,
		map[string]string{"a": "dagster", "b": "dagster", "c": "dagster", "d": "postgresql"})
	if len(got) != MaxMatches || got[0].Key != "a" || got[1].Key != "d" || got[2].Key != "b" {
		t.Fatalf("Rank = %+v, want a, d, b", got)
	}
}

func TestOrdinary(t *testing.T) {
	for _, w := range []string{"the", "data", "use", "store", "Files", "tables", "x"} {
		if !Ordinary(w) {
			t.Errorf("Ordinary(%q) = false", w)
		}
	}
	for _, w := range []string{"dagster", "PostgreSQL", "TimescaleDB", "long-running"} {
		if Ordinary(w) {
			t.Errorf("Ordinary(%q) = true", w)
		}
	}
}
