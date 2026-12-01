package claims

import (
	"reflect"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
)

func TestNormEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		p    Perspective
		want string
	}{
		{"", Document, ""},
		{"   \t ", Document, ""},
		{"a an", Document, ""},
		{"Your binnacle", Agent, "our binnacle"},
		{"YOURS", Agent, "ours"},
		{"your binnacle", Document, "your binnacle"}, // only agent text is rewritten
		{"the Process", Document, "the process"},
		{"the bosses", Document, "the boss"},
		{"the series", Document, "the series"},
		{"the entries", Document, "the entry"},
		{"the boxes", Document, "the box"},
		{"the status", Document, "the status"},
		{"the crisis", Document, "the crisis"},
		{"the owners' binnacle", Document, "the owner binnacle"},
		{"S12X image", Document, "S12X image"},
		{"v1.2.3 build", Document, "v1.2.3 build"},
		{"(the gateway),", Document, "the gateway"},
		{"x y", Document, "x y"},
		{"①", Document, "①"},
		{"\ufb01le", Document, "file"},
	}
	for _, c := range cases {
		if got := Norm(c.in, c.p); got != c.want {
			t.Errorf("Norm(%q, %v) = %q, want %q", c.in, c.p, got, c.want)
		}
	}
	// idempotent on its own output
	for _, in := range []string{"The Batteries of our Boxes", "your binnacle is S12X"} {
		n := Norm(in, Agent)
		if Norm(n, Agent) != n {
			t.Errorf("Norm not idempotent for %q: %q -> %q", in, n, Norm(n, Agent))
		}
	}
}

func TestSPOEdgeCases(t *testing.T) {
	type r struct {
		s, p, o string
		ok      bool
	}
	cases := []struct {
		in   string
		pers Perspective
		want r
	}{
		{"The gateway runs v2.", Document, r{"the gateway", "runs", "v2", true}},
		{"The services are redundant.", Document, r{"the service", "is", "redundant", true}},
		{"The gateway was retired.", Document, r{"the gateway", "was", "retired", true}},
		{"The loader targets arm64.", Document, r{"the loader", "targets", "arm64", true}},
		{"The cache uses redis.", Document, r{"the cache", "uses", "redis", true}},
		{"Our image is based on alpine.", Document, r{"our image", "is based on", "alpine", true}},
		{"rate = 10 Hz", Document, r{"rate", "=", "10 hz", true}},
		{"After the reset, the gateway is up.", Document, r{"the gateway", "is", "up", true}},
		{"[INFERRED] our binnacle is S12X (uxdbwabr).", Document, r{"our binnacle", "is", "S12X", true}},
		{"The gateway probably runs v2.", Document, r{"the gateway", "runs", "v2", true}},
		{"Our helm is S12X, so the loader applies.", Document, r{"our helm", "is", "S12X", true}},
		{"But your binnacle is S12X.", Agent, r{"our binnacle", "is", "S12X", true}},
		{"This is it", Document, r{"", "", "", false}}, // subject "this" kept? see below
		{"The gateway starts.", Document, r{"", "", "", false}},
		{"", Document, r{"", "", "", false}},
		{"is up", Document, r{"", "", "", false}},
		{"The gateway is", Document, r{"", "", "", false}},
		{"Use `a is b` here.", Document, r{"", "", "", false}},
		{"if x == y then", Document, r{"", "", "", false}},
		{"The thisness lasts", Document, r{"", "", "", false}},
	}
	for _, c := range cases {
		if c.in == "This is it" {
			// "this" is a kept determiner, so the split is valid: subject "this"
			s, p, o, ok := SPO(c.in, c.pers)
			if !ok || s != "this" || p != "is" || o != "it" {
				t.Errorf("SPO(%q) = %q %q %q %v", c.in, s, p, o, ok)
			}
			continue
		}
		s, p, o, ok := SPO(c.in, c.pers)
		if got := (r{s, p, o, ok}); got != c.want {
			t.Errorf("SPO(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestSPOSingularAndPluralShareKey(t *testing.T) {
	a1, a2, a3, _ := SPO("The service is redundant.", Document)
	b1, b2, b3, _ := SPO("The services are redundant.", Document)
	if PatternKey(a1, a2, a3) != PatternKey(b1, b2, b3) {
		t.Error("singular and plural statements have different pattern keys")
	}
}

func TestPatternKeyEmptyParts(t *testing.T) {
	if PatternKey("", "is", "x") != "" || PatternKey("x", "", "y") != "" || PatternKey("x", "is", "") != "" {
		t.Error("an empty part must give an empty key")
	}
	if PatternKey("a", "is", "b") == PatternKey("a is", "", "b") || len(PatternKey("a", "is", "b")) != 64 {
		t.Error("key shape")
	}
	// the separator keeps parts apart
	if PatternKey("a b", "is", "c") == PatternKey("a", "is", "b c") {
		t.Error("parts not separated")
	}
}

func TestEligibleAndEnglish(t *testing.T) {
	cases := []struct {
		lang string
		want bool
	}{{"", true}, {"und", true}, {"en", true}, {"EN", true}, {"en-GB", true}, {"de", false}, {"enx", false}, {"fr-en", false}}
	for _, c := range cases {
		if got := English(c.lang); got != c.want {
			t.Errorf("English(%q) = %v", c.lang, got)
		}
	}
	for _, in := range ExtractIntents {
		if !Eligible(in, "en") || Eligible(in, "de") {
			t.Errorf("Eligible(%q)", in)
		}
	}
	for _, in := range []string{"", "meeting_notes", "field_notes", "design_proposal"} {
		if Eligible(in, "en") {
			t.Errorf("intent %q must not be eligible", in)
		}
	}
}

func TestRuleIDs(t *testing.T) {
	ids := RuleIDs()
	if len(ids) != 3 {
		t.Fatalf("%v", ids)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id.String()] {
			t.Errorf("duplicate %s", id)
		}
		seen[id.String()] = true
	}
	for _, w := range []string{"claims.checkable@1", "claims.spo@1", "claims.epistemic_vocab@1"} {
		if !seen[w] {
			t.Errorf("missing %s", w)
		}
	}
}

func TestSpeculationSectionsNesting(t *testing.T) {
	secs := []doc.Section{
		{Ordinal: 0, Heading: "Overview", Parent: -1},
		{Ordinal: 1, Heading: "Hypothesis", Parent: 0},
		{Ordinal: 2, Heading: "Details", Parent: 1},
		{Ordinal: 3, Heading: "Findings", Parent: 0},
	}
	got := SpeculationSections(secs)
	want := map[int]bool{1: true, 2: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SpeculationSections = %v, want %v", got, want)
	}
	if len(SpeculationSections(nil)) != 0 {
		t.Error("nil sections")
	}
	// a parent cycle must terminate
	cyc := []doc.Section{{Ordinal: 0, Heading: "A", Parent: 1}, {Ordinal: 1, Heading: "B", Parent: 0}}
	_ = SpeculationSections(cyc)
}

func TestAssertionSectionOnlyForInvestigation(t *testing.T) {
	c := one(t, "The `0x1F0` frame broadcasts at 10 Hz.\n")
	if s := Assertion(&c, &Context{Intent: "specification", InSpeculationSection: true}); s.Assertion != doc.Asserted {
		t.Errorf("speculation section in a specification: %+v", s)
	}
	s := Assertion(&c, &Context{Intent: "investigation", InSpeculationSection: true})
	if s.Assertion != doc.Speculative || s.Source != doc.AssertionFromSection {
		t.Errorf("investigation speculation section: %+v", s)
	}
	if s := Assertion(&c, &Context{Intent: "investigation"}); s.Assertion != doc.Asserted || s.Source != doc.AssertionFromLexicon {
		t.Errorf("plain: %+v", s)
	}
	h := one(t, "The `0x1F0` frame probably broadcasts at 10 Hz.\n")
	if s := Assertion(&h, &Context{Intent: "readme"}); s.Assertion != doc.Hedged {
		t.Errorf("hedge cue: %+v", s)
	}
}

func TestLabelsForNoBlocksAndDedupe(t *testing.T) {
	labels := []Label{{Label: "READ", StartByte: 5, EndByte: 9}, {Label: "READ", StartByte: 10, EndByte: 14}}
	if got := LabelsFor(0, 20, nil, labels); !reflect.DeepEqual(got, []string{"READ"}) {
		t.Errorf("dedupe: %v", got)
	}
	if got := LabelsFor(0, 20, nil, nil); got != nil {
		t.Errorf("none: %v", got)
	}
	if got := LabelsFor(30, 40, nil, labels); got != nil {
		t.Errorf("outside: %v", got)
	}
}
