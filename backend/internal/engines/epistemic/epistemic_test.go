package epistemic_test

import (
	"testing"

	"plumb.app/backend/internal/engines/epistemic"
	"plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/markdown/doc"
)

func occ(label, uid string, line int, f claims.LabelForm) epistemic.Occurrence {
	return epistemic.Occurrence{Label: label, DocUID: uid, Path: uid + ".md", Line: line, Form: f}
}

// fixture mirrors the epistemicVocabulary scenario: READ 6, INFERRED 6, OWNER-STATED 5 over 3 docs, one stray READ.
func fixture() []epistemic.Occurrence {
	var o []epistemic.Occurrence
	for i := range 6 {
		d := []string{"a", "b", "c"}[i%3]
		o = append(o, occ("READ", d, i+1, claims.FormBracket), occ("INFERRED", d, i+20, claims.FormParenthesis))
	}
	for i := range 5 {
		o = append(o, occ("OWNER-STATED", []string{"a", "b"}[i%2], i+40, claims.FormSentenceStart))
	}
	return append(o, occ("READ", "d", 3, claims.FormStray))
}

func TestAdoptFixture(t *testing.T) {
	got := map[string]epistemic.Vocab{}
	for _, v := range epistemic.Adopt(fixture()) {
		got[v.Label] = v
	}
	for label, n := range map[string]int{"READ": 6, "INFERRED": 6, "OWNER-STATED": 5} {
		v := got[label]
		if !v.Adopted || v.Occurrences != n {
			t.Errorf("%s: %s", label, v.Describe())
		}
		if len(v.Examples) != 3 {
			t.Errorf("%s examples = %d", label, len(v.Examples))
		}
	}
	if got["READ"].DocCount != 3 {
		t.Errorf("stray doc counted: %d", got["READ"].DocCount)
	}
}

func TestAdoptThresholds(t *testing.T) {
	var four, oneDoc []epistemic.Occurrence
	for i := range 4 {
		four = append(four, occ("PROXY", []string{"a", "b"}[i%2], i, claims.FormBracket))
	}
	for i := range 6 {
		oneDoc = append(oneDoc, occ("PROXY", "a", i, claims.FormBracket))
	}
	for name, in := range map[string][]epistemic.Occurrence{"four": four, "oneDoc": oneDoc} {
		if v := epistemic.Adopt(in); len(v) != 1 || v[0].Adopted {
			t.Errorf("%s adopted: %+v", name, v)
		}
	}
	if v := epistemic.Adopt([]epistemic.Occurrence{occ("READ", "a", 1, claims.FormStray)}); len(v) != 0 {
		t.Errorf("stray-only produced rows: %+v", v)
	}
}

func TestMappingRows(t *testing.T) {
	rows := map[epistemic.MapsTo][]string{
		epistemic.Asserted:     {"READ", "MEASURED", "CAPTURED", "OBSERVED", "CROSS-VERIFIED", "VERIFIED", "CONFIRMED", "OWNER-STATED", "STATED"},
		epistemic.Hedged:       {"INFERRED", "PROXY", "ASSUMED"},
		epistemic.Speculative:  {"HYPOTHESIS", "SPECULATIVE", "UNVERIFIED"},
		epistemic.OpenQuestion: {"UNKNOWN", "OPEN", "OPEN QUESTION", "TBD"},
	}
	n := 0
	for want, labels := range rows {
		for _, l := range labels {
			n++
			if m, ok := epistemic.MapLabel(l); !ok || m != want {
				t.Errorf("%s -> %s, want %s", l, m, want)
			}
		}
	}
	if n != len(claims.LabelLexicon()) {
		t.Errorf("mapping covers %d of %d lexicon labels", n, len(claims.LabelLexicon()))
	}
}

func TestApply(t *testing.T) {
	vocab := epistemic.Adopt(fixture())
	vocab = append(vocab, epistemic.Vocab{Label: "TBD", MapsTo: epistemic.OpenQuestion, Adopted: true},
		epistemic.Vocab{Label: "PROXY", MapsTo: epistemic.Hedged})
	o, ok := epistemic.Apply(vocab, []string{"OWNER-STATED"})
	if !ok || o.Assertion != doc.Asserted || o.Source != doc.AssertionFromRepoVocabulary || o.Label != "OWNER-STATED" {
		t.Errorf("owner-stated: %+v %v", o, ok)
	}
	if o, _ := epistemic.Apply(vocab, []string{"READ", "INFERRED"}); o.Assertion != doc.Hedged || o.Label != "INFERRED" {
		t.Errorf("weakest wins: %+v", o)
	}
	if o, _ := epistemic.Apply(vocab, []string{"TBD"}); !o.OpenQuestion || o.Assertion != doc.Speculative {
		t.Errorf("open question: %+v", o)
	}
	if _, ok := epistemic.Apply(vocab, []string{"PROXY", "HYPOTHESIS"}); ok {
		t.Error("unadopted label applied")
	}
}
