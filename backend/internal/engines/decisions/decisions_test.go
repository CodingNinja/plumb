package decisions

import (
	"plumb.app/backend/internal/engines/engine"
	"slices"
	"testing"
)

func TestMergeLinkedSimilarMerges(t *testing.T) {
	adr := Candidate{Key: "adr:0012", Source: "adr", Observed: true, Path: "docs/adr/0012.md",
		Statement: "Use SQLite for the local index store", DecidedMs: 200}
	com := Candidate{Key: "commit:abc", Source: "commit_trailer", Observed: true, Touches: []string{"docs/adr/0012.md"},
		Statement: "use sqlite for the local index store", DecidedMs: 100}
	far := Candidate{Key: "commit:def", Source: "commit_pattern", Statement: "switch from yaml to toml"}
	for _, in := range [][]Candidate{{adr, com, far}, {far, com, adr}} {
		got := Merge(in)
		if len(got) != 2 {
			t.Fatalf("want 2 decisions, got %d: %+v", len(got), got)
		}
		m := got[0]
		if m.Winner.Key != "adr:0012" || !slices.Equal(m.Absorbed, []string{"commit:abc"}) || m.DecidedMs != 100 {
			t.Fatalf("merge result %+v", m)
		}
		if got[1].Winner.Key != "commit:def" {
			t.Fatalf("unrelated candidate must stay apart: %+v", got[1])
		}
	}
}

func TestMergeNeedsLinkAndSimilarityAndSubsystem(t *testing.T) {
	a := Candidate{Key: "a", Source: "adr", Path: "a.md", Statement: "cache results in memory", Subsystem: "x"}
	linkedOtherText := Candidate{Key: "b", Source: "doc_section", Links: []string{"a.md"}, Statement: "rewrite the parser", Subsystem: "x"}
	unlinkedSame := Candidate{Key: "c", Source: "doc_section", Statement: "cache results in memory", Subsystem: "x"}
	otherSub := Candidate{Key: "d", Source: "doc_section", Links: []string{"a"}, Statement: "cache results in memory", Subsystem: "y"}
	if got := Merge([]Candidate{a, linkedOtherText, unlinkedSame, otherSub}); len(got) != 4 {
		t.Fatalf("nothing should merge, got %d", len(got))
	}
}

func TestJaccardBoundary(t *testing.T) {
	if j := Jaccard(Tokens("alpha beta gamma"), Tokens("alpha beta delta")); j != 0.5 {
		t.Fatalf("jaccard %v", j)
	}
	if Jaccard(nil, nil) != 0 {
		t.Fatal("empty is 0")
	}
}

func TestAssumptionsExtractAndRecheck(t *testing.T) {
	text := "We chose Postgres because `db/schema.sql` pins version 14.2. It is fast. Revisit until docs/ops.md changes."
	hashes := map[string]string{"db/schema.sql": "h1", "14.2": "", "docs/ops.md": "h2"}
	resolve := func(r string) (string, bool) { h, ok := hashes[r]; return h, ok && h != "" }
	as := Assumptions(text, resolve)
	if len(as) != 2 {
		t.Fatalf("want 2 assumptions, got %+v", as)
	}
	if as[0].State != StateUnknown { // 14.2 does not resolve
		t.Fatalf("first state %q", as[0].State)
	}
	if as[1].State != StateHolds || !slices.Equal(as[1].EvidenceIDs, []string{"docs/ops.md@h2"}) {
		t.Fatalf("second %+v", as[1])
	}
	hashes["docs/ops.md"] = "h3"
	st, ch := Recheck(as[1], resolve)
	if st != StateChanged || !slices.Equal(ch, []string{"docs/ops.md"}) {
		t.Fatalf("recheck %s %v", st, ch)
	}
	delete(hashes, "docs/ops.md")
	if st, _ := Recheck(as[1], resolve); st != StateChanged {
		t.Fatalf("a vanished evidence is a change, got %s", st)
	}
	js, err := Marshal(as)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(js)
	if err != nil || len(back) != 2 {
		t.Fatalf("round trip %v %v", back, err)
	}
}

func TestSupersessionAndEffective(t *testing.T) {
	rows := ApplySupersession([]Row{
		{Key: "adr:0001", Status: "accepted", Basis: "observed", SupersededBy: "adr:0004"},
		{Key: "adr:0004", Status: "accepted", Basis: "observed"},
		{Key: "adr:0009", Status: "accepted", Basis: "observed", SupersededBy: "adr:9999"},
		{Key: "ledger:x", Status: "proposed", Basis: "attested"},
	})
	if rows[0].Status != "superseded" || rows[2].Status != "accepted" {
		t.Fatalf("supersession %+v", rows)
	}
	eff := EffectiveRows(rows, []Registration{{Key: "ledger:x", Status: "accepted", AtMs: 5}, {Key: "adr:0004", Status: "rejected", AtMs: 6}})
	byKey := map[string]Effective{}
	for _, e := range eff {
		byKey[e.Key] = e
	}
	if e := byKey["ledger:x"]; e.Basis != "judged" || e.Status != "accepted" || e.AcceptedMs != 5 {
		t.Fatalf("registration %+v", e)
	}
	if e := byKey["adr:0004"]; e.Basis != "observed" || e.Status != "accepted" {
		t.Fatalf("an observed decision is never judged by a registration: %+v", e)
	}
}

func TestFindingsEmitsOnlyChangedAssumptions(t *testing.T) {
	as := []Assumption{
		{Text: "because docs/ops.md pins it", EvidenceIDs: []string{"docs/ops.md@h2"}, State: StateHolds},
		{Text: "since a.go is stable", EvidenceIDs: []string{"a.go@h9"}, State: StateHolds},
	}
	got, err := Findings(&FindingsInput{
		Decisions: []Decided{{Key: "adr:0003", Title: "t", Path: "docs/adr/3.md", Line: 7, Assumptions: as}},
		Current:   map[string]string{"docs/ops.md": "h3", "a.go": "h9"},
	})
	if err != nil || len(got) != 1 {
		t.Fatalf("want one candidate, got %d (%v)", len(got), err)
	}
	rs, _ := engine.NewRuleSet(Rules())
	if err := got[0].Validate(rs); err != nil {
		t.Fatal(err)
	}
}
