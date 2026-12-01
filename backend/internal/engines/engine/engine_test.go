package engine

import (
	"encoding/json/v2"
	"errors"
	"slices"
	"testing"
)

func TestRuleIDParse(t *testing.T) {
	good := []struct {
		in       string
		name     string
		version  int
		category string
	}{
		{"integrity.broken_link@1", "integrity.broken_link", 1, "integrity"},
		{"duplication.near@2", "duplication.near", 2, "duplication"},
		{"freshness@3", "freshness", 3, ""},
		{"links@1", "links", 1, ""},
		{"lifecycle.temporary_never_finalised@12", "lifecycle.temporary_never_finalised", 12, "lifecycle"},
		{"a.b.c2@1", "a.b.c2", 1, "a"},
	}
	for _, c := range good {
		id, err := ParseRuleID(c.in)
		if err != nil {
			t.Fatalf("ParseRuleID(%q): %v", c.in, err)
		}
		if id.Name() != c.name || id.Version() != c.version || id.Category() != c.category || id.String() != c.in {
			t.Errorf("ParseRuleID(%q) = name %q version %d category %q string %q", c.in, id.Name(), id.Version(),
				id.Category(), id.String())
		}
		if MustRuleID(c.in) != id {
			t.Errorf("MustRuleID(%q) differs from ParseRuleID", c.in)
		}
	}
	bad := []string{
		"", "@1", "links", "links@", "links@0", "links@01", "links@-1", "links@1x", "links@ 1", "Links@1",
		"1links@1", "integrity..broken@1", ".links@1", "links.@1", "links@1@2", "integrity.broken-link@1",
		"links@99999999999999999999999",
	}
	for _, s := range bad {
		if _, err := ParseRuleID(s); !errors.Is(err, ErrRuleID) {
			t.Errorf("ParseRuleID(%q) error = %v, want ErrRuleID", s, err)
		}
	}
	if _, err := NewRuleID("links", 0); !errors.Is(err, ErrRuleID) {
		t.Errorf("NewRuleID(links, 0) error = %v, want ErrRuleID", err)
	}
	var zero RuleID
	if !zero.IsZero() || zero.String() != "" {
		t.Errorf("zero RuleID: IsZero %v String %q", zero.IsZero(), zero.String())
	}
}

func TestRuleIDOrderAndText(t *testing.T) {
	ids := []RuleID{
		MustRuleID("orphan.no_inbound@1"), MustRuleID("duplication.near@2"), MustRuleID("duplication.near@1"),
		MustRuleID("duplication.exact@1"),
	}
	slices.SortFunc(ids, RuleID.Compare)
	var got []string
	for _, id := range ids {
		got = append(got, id.String())
	}
	want := []string{"duplication.exact@1", "duplication.near@1", "duplication.near@2", "orphan.no_inbound@1"}
	if !slices.Equal(got, want) {
		t.Errorf("sorted = %v, want %v", got, want)
	}

	type wrap struct{ Rule RuleID }
	b, err := json.Marshal(wrap{MustRuleID("freshness@3")})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"Rule":"freshness@3"}` {
		t.Errorf("marshal = %s", b)
	}
	var back wrap
	if err := json.Unmarshal(b, &back); err != nil || back.Rule != MustRuleID("freshness@3") {
		t.Errorf("unmarshal = %v, %v", back.Rule, err)
	}
	if err := json.Unmarshal([]byte(`{"Rule":"freshness"}`), &back); err == nil {
		t.Error("unmarshal of a malformed id succeeded")
	}
	if _, err := json.Marshal(wrap{}); err == nil {
		t.Error("marshal of the zero id succeeded")
	}
}

func TestTierOrdering(t *testing.T) {
	if Direct >= Structural || Structural >= Semantic {
		t.Fatalf("tier order: direct %d structural %d semantic %d", Direct, Structural, Semantic)
	}
	var zero Tier
	if zero.Valid() || Tier(4).Valid() {
		t.Error("zero or out-of-range tier is valid")
	}
	for _, tier := range []Tier{Direct, Structural, Semantic} {
		p, err := ParseTier(tier.String())
		if err != nil || p != tier {
			t.Errorf("ParseTier(%q) = %v, %v", tier.String(), p, err)
		}
		b, err := tier.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		var back Tier
		if err := back.UnmarshalText(b); err != nil || back != tier {
			t.Errorf("text round trip of %v = %v, %v", tier, back, err)
		}
	}
	if _, err := ParseTier("Direct"); err == nil {
		t.Error("ParseTier accepts a capitalised value")
	}
	if _, err := zero.MarshalText(); err == nil {
		t.Error("the zero tier marshals")
	}
}

func TestTierWeakest(t *testing.T) {
	cases := []struct{ a, b, want Tier }{
		{Direct, Direct, Direct},
		{Direct, Structural, Structural},
		{Structural, Direct, Structural},
		{Direct, Semantic, Semantic},
		{Semantic, Structural, Semantic},
		{Structural, Structural, Structural},
		{Semantic, Semantic, Semantic},
	}
	for _, c := range cases {
		if got := Weakest(c.a, c.b); got != c.want {
			t.Errorf("Weakest(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
	// A path is only as strong as its weakest edge, whatever the order of its edges.
	path := []Tier{Direct, Structural, Direct}
	w := path[0]
	for _, e := range path[1:] {
		w = Weakest(w, e)
	}
	if w != Structural {
		t.Errorf("path tier = %v, want structural", w)
	}
}

func TestColumn(t *testing.T) {
	rule := MustRuleID("integrity.broken_link@1")
	c := CandidatesColumn(rule)
	if c != "candidates.integrity.broken_link@1" || c.Table() != CandidatesTable || c.Name() != rule.String() || !c.Valid() {
		t.Errorf("candidates column %q: table %q name %q valid %v", c, c.Table(), c.Name(), c.Valid())
	}
	for _, ok := range []Column{"doc_scores.freshness", "relationships.type", "findings.rule_id"} {
		if !ok.Valid() {
			t.Errorf("%q is not valid", ok)
		}
	}
	for _, bad := range []Column{"", "doc_scores", ".x", "x.", "Doc.x", "a.b.c", "candidates.links", "candidates.@1"} {
		if bad.Valid() {
			t.Errorf("%q is valid", bad)
		}
	}
}

func TestEnumsMatchTheSchemaChecks(t *testing.T) {
	if n := len(Categories()); n != 14 {
		t.Errorf("%d categories, want the 14 of the findings CHECK", n)
	}
	for _, c := range Categories() {
		if !c.Valid() {
			t.Errorf("category %q is not valid", c)
		}
	}
	if Category("style").Valid() || Severity("urgent").Valid() || Basis("guessed").Valid() || Layer("L3").Valid() ||
		EvidenceKind("hunch").Valid() || EdgeType("LIKES").Valid() || NodeKind("folder").Valid() {
		t.Error("an unknown enum value is valid")
	}
	for _, b := range []Basis{Observed, Inferred, Hypothesis, Attested, Judged} {
		if !b.Valid() {
			t.Errorf("basis %q is not valid", b)
		}
		if b.Engine() != (b == Observed || b == Inferred) {
			t.Errorf("basis %q: Engine() = %v", b, b.Engine())
		}
	}
	if s := (Spec{Name: "refs", Version: 2}).String(); s != "refs@2" {
		t.Errorf("Spec.String = %q", s)
	}
}
