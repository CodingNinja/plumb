package validity_test

import (
	"bytes"
	"encoding/json/v2"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/validity"
)

func ver() *validity.Verification { return &validity.Verification{ID: "v1", Commit: "abc", AtMs: 5} }

func entry(o int, kind string, direct bool, s validity.Status) validity.Entry {
	return validity.Entry{Ordinal: o, Kind: kind, Label: kind + "-label", Direct: direct, Status: s}
}

func TestEvaluateStates(t *testing.T) {
	cases := []struct {
		name   string
		in     validity.Input
		want   validity.State
		reason string
	}{
		{"no verification", validity.Input{}, validity.Unknown, "no human verification applies"},
		{
			"all match",
			validity.Input{Verification: ver(), Entries: []validity.Entry{entry(0, "file", true, validity.Match), entry(1, "fact", false, validity.Match)}},
			validity.VerifiedCurrent, "all 2 verified items still match the verification",
		},
		{"empty lockfile", validity.Input{Verification: ver()}, validity.VerifiedCurrent, "verified, with nothing recorded to compare"},
		{
			"one mismatch",
			validity.Input{Verification: ver(), Entries: []validity.Entry{entry(0, "file", true, validity.Match), entry(1, "literal", true, validity.Mismatch)}},
			validity.Drifted, "1 verified item changed since the verification",
		},
		{
			"structural target gone drifts",
			validity.Input{Verification: ver(), Entries: []validity.Entry{entry(0, "file", false, validity.Missing)}},
			validity.Drifted, "1 verified item changed since the verification",
		},
		{
			"direct target gone breaks",
			validity.Input{Verification: ver(), Entries: []validity.Entry{entry(0, "file", true, validity.Missing), entry(1, "file", true, validity.Mismatch)}},
			validity.EvidenceBroken, "1 missing direct reference",
		},
		{
			"unchecked is unknown",
			validity.Input{Verification: ver(), Entries: []validity.Entry{entry(0, "symbol", true, validity.Unchecked)}},
			validity.Unknown, "1 verified item could not be checked",
		},
		{
			"mismatch beats unchecked",
			validity.Input{Verification: ver(), Entries: []validity.Entry{entry(0, "symbol", true, validity.Unchecked), entry(1, "file", true, validity.Mismatch)}},
			validity.Drifted, "1 verified item changed since the verification",
		},
		{
			"gone without a verification",
			validity.Input{Gone: []validity.Gone{{Kind: "file", Label: "a.go"}, {Kind: "symbol", Label: "f()"}}},
			validity.EvidenceBroken, "2 missing direct references",
		},
		{
			"gone beats verified",
			validity.Input{Verification: ver(), Gone: []validity.Gone{{Kind: "file", Label: "a.go"}}, Entries: []validity.Entry{entry(0, "file", true, validity.Match)}},
			validity.EvidenceBroken, "1 missing direct reference",
		},
		{"lost claim", validity.Input{LostClaims: []string{"c1", "c2"}}, validity.EvidenceBroken, "2 claims lost all their direct evidence"},
		{
			"gone and lost",
			validity.Input{Gone: []validity.Gone{{Kind: "file", Label: "a.go"}}, LostClaims: []string{"c1"}},
			validity.EvidenceBroken, "1 missing direct reference, 1 claim lost all its direct evidence",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := validity.Evaluate(&c.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.State != c.want || got.Reason != c.reason {
				t.Errorf("got %s %q, want %s %q", got.State, got.Reason, c.want, c.reason)
			}
		})
	}
}

func TestEvaluateNeverProducesSuspectedInaccurate(t *testing.T) {
	for _, in := range []validity.Input{{}, {Verification: ver()}, {LostClaims: []string{"c"}}} {
		r, err := validity.Evaluate(&in)
		if err != nil || r.State == "suspected_inaccurate" {
			t.Errorf("state %q err %v", r.State, err)
		}
	}
}

func TestEvaluateExplanationListsEveryMismatch(t *testing.T) {
	in := validity.Input{Verification: ver(), Entries: []validity.Entry{
		{Ordinal: 0, Kind: "file", Label: "src/a.go", Direct: true, Status: validity.Mismatch, Detail: "blob changed"},
		{Ordinal: 1, Kind: "fact", Label: "node.version", Status: validity.Mismatch, Detail: strings.Repeat("x", 500)},
		{Ordinal: 2, Kind: "file", Label: "src/ok.go", Direct: true, Status: validity.Match},
		{Ordinal: 3, Kind: "symbol", Label: "F()", Direct: true, Status: validity.Unchecked},
	}}
	r, err := validity.Evaluate(&in)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Rule         string `json:"rule"`
		State        string `json:"state"`
		Verification struct {
			ID      string `json:"id"`
			Entries int    `json:"entries"`
		} `json:"verification"`
		Mismatches []struct {
			Ordinal int    `json:"ordinal"`
			Tier    string `json:"tier"`
			Change  string `json:"change"`
			Detail  string `json:"detail"`
		} `json:"mismatches"`
		Unchecked []struct {
			Ordinal int `json:"ordinal"`
		} `json:"unchecked"`
	}
	if err := json.Unmarshal(r.Explanation, &m); err != nil {
		t.Fatalf("explanation %s: %v", r.Explanation, err)
	}
	if m.Rule != "validity@2" || m.State != "drifted" || m.Verification.ID != "v1" || m.Verification.Entries != 4 {
		t.Errorf("explanation = %s", r.Explanation)
	}
	if len(m.Mismatches) != 2 || m.Mismatches[0].Ordinal != 0 || m.Mismatches[0].Tier != "direct" || m.Mismatches[1].Tier != "structural" ||
		len([]rune(m.Mismatches[1].Detail)) != validity.MaxDetail {
		t.Errorf("mismatches = %+v", m.Mismatches)
	}
	if len(m.Unchecked) != 1 || m.Unchecked[0].Ordinal != 3 {
		t.Errorf("unchecked = %+v", m.Unchecked)
	}
}

func TestEvaluateIsDeterministicAndDedupesGone(t *testing.T) {
	in := validity.Input{
		Verification: ver(),
		Gone:         []validity.Gone{{Kind: "file", Label: "b.go"}, {Kind: "file", Label: "a.go"}},
		Entries:      []validity.Entry{{Ordinal: 0, Kind: "file", Label: "a.go", Direct: true, Status: validity.Missing}},
	}
	first, err := validity.Evaluate(&in)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := validity.Evaluate(&in)
	if !bytes.Equal(first.Explanation, second.Explanation) {
		t.Error("explanation differs between runs")
	}
	if first.Reason != "2 missing direct references" {
		t.Errorf("a.go referenced and locked counts once: reason %q", first.Reason)
	}
	if a, b := bytes.Index(first.Explanation, []byte("a.go")), bytes.Index(first.Explanation, []byte("b.go")); a < 0 || b < a {
		t.Errorf("missing not sorted: %s", first.Explanation)
	}
}

// A document whose only unresolved mentions name things history never saw is unknown, not evidence_broken, and its
// explanation lists them under not_built, once each and sorted (greenfield report D2).
func TestNotBuiltNeverBreaksADocument(t *testing.T) {
	in := validity.Input{NotBuilt: []validity.Gone{
		{Kind: "file", Label: "core/units.py", Path: "docs/specs/units.md", Line: 9},
		{Kind: "file", Label: "api/routes.py", Path: "docs/specs/units.md", Line: 4},
		{Kind: "file", Label: "core/units.py", Path: "docs/specs/units.md", Line: 12},
		{Kind: "symbol", Label: "convert(value, unit)", Path: "docs/specs/units.md", Line: 15},
	}}
	res, err := validity.Evaluate(&in)
	if err != nil {
		t.Fatal(err)
	}
	if res.State != validity.Unknown || res.Reason != "no human verification applies" {
		t.Errorf("state %s (%s), want unknown", res.State, res.Reason)
	}
	var ex struct {
		Missing  []map[string]any `json:"missing"`
		NotBuilt []struct {
			Kind  string `json:"kind"`
			Label string `json:"label"`
		} `json:"not_built"`
	}
	if err := json.Unmarshal(res.Explanation, &ex); err != nil {
		t.Fatal(err)
	}
	if len(ex.Missing) != 0 {
		t.Errorf("missing = %v, want none", ex.Missing)
	}
	var got []string
	for _, g := range ex.NotBuilt {
		got = append(got, g.Kind+":"+g.Label)
	}
	if want := "file:api/routes.py file:core/units.py symbol:convert(value, unit)"; strings.Join(got, " ") != want {
		t.Errorf("not_built = %v, want %s", got, want)
	}

	// With a verification that matches, it stays verified_current; with one deleted target, it is broken by that
	// one alone, and the not-built mentions are still listed beside it.
	in.Verification, in.Entries = ver(), []validity.Entry{entry(0, "file", true, validity.Match)}
	if res, _ := validity.Evaluate(&in); res.State != validity.VerifiedCurrent {
		t.Errorf("verified with not-built mentions = %s, want verified_current", res.State)
	}
	in.Gone = []validity.Gone{{Kind: "file", Label: "docs/old/setup.md", Path: "docs/specs/units.md", Line: 20}}
	res, _ = validity.Evaluate(&in)
	if res.State != validity.EvidenceBroken || res.Reason != "1 missing direct reference" || !bytes.Contains(res.Explanation, []byte(`"not_built":[`)) {
		t.Errorf("one deleted target = %s (%s) %s", res.State, res.Reason, res.Explanation)
	}
	// Without not-built mentions the key is left out.
	if res, _ := validity.Evaluate(&validity.Input{}); bytes.Contains(res.Explanation, []byte("not_built")) {
		t.Errorf("empty not_built is written: %s", res.Explanation)
	}
}
