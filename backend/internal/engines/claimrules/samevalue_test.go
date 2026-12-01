package claimrules

import "testing"

// Two documents write the same value in different notation: the unit as a suffix or a separate word, with or
// without spaces. They agree, so no finding.
func TestSameValueDifferentNotationIsNotAConflict(t *testing.T) {
	for _, p := range [][2]string{{"10 Hz", "10Hz"}, {"10 m", "10"}, {"48 h", "48 hours"}, {"v1.2", "1.2"}, {"1,000 m", "1000 m"}} {
		if !valuesAgree(p[0], p[1]) {
			t.Errorf("%q and %q should agree", p[0], p[1])
		}
		a, b := rate("d1", "docs/specs/rules.md", p[0]), rate("d2", "contracts/README.md", p[1])
		if cands, _ := Findings(&Input{Claims: []Claim{a, b}}); len(cands) != 0 {
			t.Errorf("%q vs %q: %d findings", p[0], p[1], len(cands))
		}
	}
	for _, p := range [][2]string{{"10 Hz", "20 Hz"}, {"10 m", "10 km"}} {
		if valuesAgree(p[0], p[1]) {
			t.Errorf("%q and %q really differ", p[0], p[1])
		}
	}
}

func cell(doc, path, text string, toks ...Token) Claim {
	return Claim{Doc: doc, Path: path, ContentOID: "c-" + doc, ClaimKey: "k-" + doc, Text: text, Tokens: toks,
		ValueSignature: "sig-" + doc, Assertion: AssertAsserted}
}

// A value conflict needs a value. Two statements that differ only in the names they use state no different value
// of one fact: a different name is a different thing (or the same thing renamed, which is not this rule's finding).
func TestNamesAreNotValues(t *testing.T) {
	id := func(v string) Token { return Token{"identifier", v} }
	num := func(v string) Token { return Token{"number_unit", v} }
	cases := map[string][2]Claim{
		"parameter lists, one with a unit-suffix placeholder": {
			cell("d1", "spec.md", "limit, floor", id("limit"), id("floor")),
			cell("d2", "contract.md", "limit_<u>, floor_<u>", id("limit_<u>"), id("floor_<u>")),
		},
		"a name and the same name with a unit suffix": {
			cell("d1", "spec.md", "depth", id("depth")),
			cell("d2", "contract.md", "depth_m", id("depth_m")),
		},
		"different names, each with its own number": {
			cell("d1", "spec.md", "depth is at most 10 m", id("depth"), num("10 m")),
			cell("d2", "contract.md", "depth_m is at most 20 m", id("depth_m"), num("20 m")),
		},
		"a name that is the start of another name": {
			cell("d1", "spec.md", "window defaults to 6 hours", id("window"), num("6 hours")),
			cell("d2", "contract.md", "window_h defaults to 12 hours", id("window_h"), num("12 hours")),
		},
	}
	for name, c := range cases {
		if k := kinds(Detect(&Input{Claims: []Claim{c[0], c[1]}})); k[KindConflict] != 0 {
			t.Errorf("%s: %d conflict hits, want none", name, k[KindConflict])
		}
	}
	// The other direction: the same name with two different numbers is still a conflict, reported on both documents.
	a := cell("d1", "spec.md", "depth_m is at most 10 m", id("depth_m"), num("10 m"))
	b := cell("d2", "contract.md", "depth_m is at most 20 m", id("depth_m"), num("20 m"))
	if k := kinds(Detect(&Input{Claims: []Claim{a, b}})); k[KindConflict] != 2 {
		t.Errorf("same name, different number: %d conflict hits, want 2", k[KindConflict])
	}
}
