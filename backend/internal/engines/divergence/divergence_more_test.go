package divergence

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
)

func TestEmptyInput(t *testing.T) {
	cs, err := Findings(&Input{})
	if err != nil || len(cs) != 0 {
		t.Fatalf("got %v %v", cs, err)
	}
}

func TestBothModifiedEvidenceAndKeys(t *testing.T) {
	cs, err := Findings(&Input{Snapshot: "feature/x", Docs: []Doc{
		{UID: "d1", BaseContentOID: "b", Default: Side{Path: "docs/a.md", ContentOID: "h"}, Snapshot: Side{Path: "docs/a.md", ContentOID: "s"}},
	}})
	if err != nil || len(cs) != 1 {
		t.Fatalf("got %v %v", cs, err)
	}
	c := cs[0]
	if c.Rule != RuleDocDivergence || c.EvidenceKey != "both_modified:feature/x" || c.Subject.Kind != engine.NodeDoc || c.Subject.ID != "d1" {
		t.Errorf("candidate %+v", c)
	}
	if !strings.Contains(c.Title, "feature/x") || !strings.Contains(c.Title, "a.md") || !strings.Contains(c.Explanation.Summary, "docs/a.md") || c.FixPrompt == "" {
		t.Errorf("title/fix %q / %q", c.Title, c.FixPrompt)
	}
	var d Detail
	if err := json.Unmarshal(c.Evidence[0].Detail, &d); err != nil {
		t.Fatal(err)
	}
	if d.Kind != KindBothModified || d.HeadContent != "h" || d.BaseContent != "b" || d.SnapContent != "s" {
		t.Errorf("detail %+v", d)
	}
}

func TestClaimConflictDetailHeadVsSnapshot(t *testing.T) {
	cs, err := Findings(&Input{Snapshot: "wt", Docs: []Doc{{
		UID: "d1", Default: side("h", Claim{Key: "k", Signature: "100", Text: "100 ms", Line: 7}),
		Snapshot: side("s", Claim{Key: "k", Signature: "25", Text: "25 ms", Line: 5}),
	}}})
	if err != nil || len(cs) != 1 {
		t.Fatalf("got %v %v", cs, err)
	}
	c := cs[0]
	if c.EvidenceKey != "claim_value:k:wt" || c.Evidence[1].StartLine != 7 || c.Evidence[0].StartLine != 5 {
		t.Errorf("candidate %+v", c)
	}
	var d Detail
	if err := json.Unmarshal(c.Evidence[0].Detail, &d); err != nil {
		t.Fatal(err)
	}
	if d.HeadValue != "100" || d.SnapshotValue != "25" || d.ClaimKey != "k" || d.Kind != KindClaimValue {
		t.Errorf("detail %+v", d)
	}
}

func TestBothFindingsForOneDoc(t *testing.T) {
	cs, _ := Findings(&Input{Snapshot: "b", Docs: []Doc{{
		UID: "d", BaseContentOID: "base", Default: side("h", Claim{Key: "k", Signature: "1"}),
		Snapshot: side("s", Claim{Key: "k", Signature: "2"}),
	}}})
	if len(cs) != 2 || cs[0].EvidenceKey == cs[1].EvidenceKey {
		t.Fatalf("want both_modified and claim_value, got %+v", cs)
	}
}

func TestClaimOnlyOnOneSideIsNotConflict(t *testing.T) {
	cs, _ := Findings(&Input{Docs: []Doc{{UID: "d",
		Default:  side("h", Claim{Key: "only-head", Signature: "1"}),
		Snapshot: side("s", Claim{Key: "only-snap", Signature: "2"})}}})
	if len(cs) != 0 {
		t.Errorf("got %v", cs)
	}
}

// A claim key is the claim's words with its values masked, so many claims of one document share a key: every row of
// a table of names masks to the same words. The values under a key are compared as a whole.
func TestSharedClaimKeysAreComparedAsAWhole(t *testing.T) {
	row := func(sig string, line int) Claim { return Claim{Key: "k", Signature: sig, Text: sig, Line: line} }
	find := func(def, snap []Claim) []string {
		cs, err := Findings(&Input{Docs: []Doc{{UID: "d", Default: side("h", def...), Snapshot: side("s", snap...)}}})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range cs {
			out = append(out, c.Evidence[0].Excerpt+"|"+c.Evidence[1].Excerpt)
		}
		return out
	}
	names := []Claim{row("name", 3), row("long_name", 4), row("units", 5)}
	// The same rows on both sides, in the same or another order, with rows inserted on one side: nothing differs.
	for name, snap := range map[string][]Claim{
		"identical":     {row("name", 3), row("long_name", 4), row("units", 5)},
		"rows inserted": {row("id", 3), row("name", 4), row("long_name", 5), row("units", 6), row("scale", 7)},
		"reordered":     {row("units", 3), row("name", 4), row("long_name", 5)},
		"row removed":   {row("name", 3), row("units", 4)},
	} {
		if got := find(names, snap); len(got) != 0 {
			t.Errorf("%s: %v, want nothing", name, got)
		}
	}
	// One row changed its value: that row is paired with the row it was, not with the first row of the table.
	if got := find(names, []Claim{row("name", 3), row("full_name", 4), row("units", 5)}); len(got) != 1 || got[0] != "full_name|long_name" {
		t.Errorf("one changed row: %v, want full_name against long_name", got)
	}
	// Two rows left over on one side cannot be paired with one on the other: say nothing rather than guess.
	if got := find([]Claim{row("1", 3)}, []Claim{row("2", 3), row("3", 4)}); len(got) != 0 {
		t.Errorf("ambiguous: %v, want nothing", got)
	}
}

func TestClaimCapPerDoc(t *testing.T) {
	var hc, sc []Claim
	for i := range MaxClaimConflictsPerDoc + 15 {
		k := fmt.Sprintf("k%03d", i)
		hc = append(hc, Claim{Key: k, Signature: "a"})
		sc = append(sc, Claim{Key: k, Signature: "b"})
	}
	cs, _ := Findings(&Input{Docs: []Doc{{UID: "d", Default: side("h", hc...), Snapshot: side("s", sc...)}}})
	if len(cs) != MaxClaimConflictsPerDoc {
		t.Errorf("got %d want %d", len(cs), MaxClaimConflictsPerDoc)
	}
	if cs[0].EvidenceKey != "claim_value:k000:" {
		t.Errorf("first %q (sorted by key)", cs[0].EvidenceKey)
	}
}

func TestExcerptClippedOnRuneBoundary(t *testing.T) {
	long := strings.Repeat("é", MaxExcerpt) // 2 bytes each, so the cut falls inside a rune
	cs, _ := Findings(&Input{Docs: []Doc{{UID: "d",
		Default:  side("h", Claim{Key: "k", Signature: "1", Text: long}),
		Snapshot: side("s", Claim{Key: "k", Signature: "2", Text: long})}}})
	if len(cs) != 1 {
		t.Fatal(len(cs))
	}
	for _, e := range cs[0].Evidence {
		if len(e.Excerpt) > MaxExcerpt || !utf8.ValidString(e.Excerpt) {
			t.Errorf("bad excerpt len %d", len(e.Excerpt))
		}
	}
}

func TestDeterministicAndInputUnchanged(t *testing.T) {
	mk := func(order []string) *Input {
		in := &Input{Snapshot: "b"}
		for _, u := range order {
			in.Docs = append(in.Docs, Doc{UID: u, BaseContentOID: "base",
				Default:  side("h-"+u, Claim{Key: "k", Signature: "1"}),
				Snapshot: side("s-"+u, Claim{Key: "k", Signature: "2"})})
		}
		return in
	}
	in := mk([]string{"c", "a", "b"})
	a, _ := Findings(in)
	b, _ := Findings(mk([]string{"b", "c", "a"}))
	if !reflect.DeepEqual(a, b) {
		t.Error("order of input docs changed the output")
	}
	if in.Docs[0].UID != "c" {
		t.Error("input slice was reordered")
	}
	var uids []string
	for _, c := range a {
		uids = append(uids, c.SubjectKey)
	}
	if got := strings.Join(uids, ","); got != "a,a,b,b,c,c" {
		t.Errorf("order %s", got)
	}
}

func TestRuleCatalogue(t *testing.T) {
	r := Rules()[0]
	if r.ID != RuleDocDivergence || r.Basis != engine.Observed || r.Category != engine.CategoryConsistency || r.Pack != engine.PackCore {
		t.Errorf("%+v", r)
	}
}
