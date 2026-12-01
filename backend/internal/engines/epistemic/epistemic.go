// Package epistemic is the pure repo epistemic-vocabulary engine (claims.epistemic_vocab@1, APP_DESIGN §10.9): from the
// label occurrences of every document it decides which labels the repo really uses (>= 5 occurrences in >= 2 documents),
// maps them onto an assertion strength, and overrides a claim's assertion with them. The claims engine owns the
// epistemic_vocab table and calls this package; it has no adapter of its own. Decisions: decisions/m5-06-epistemic-mapping.md.
package epistemic

import (
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/markdown/doc"
)

// The adoption thresholds of §10.9.
const (
	MinOccurrences = 5
	MinDocs        = 2
	MaxExamples    = 3
)

// MapsTo is the strength a label maps to (epistemic_vocab.maps_to).
type MapsTo string

// The values of the epistemic_vocab.maps_to CHECK.
const (
	Asserted     MapsTo = "asserted"
	Hedged       MapsTo = "hedged"
	Speculative  MapsTo = "speculative"
	OpenQuestion MapsTo = "open_question"
)

var mapping = map[string]MapsTo{
	"READ": Asserted, "MEASURED": Asserted, "CAPTURED": Asserted, "OBSERVED": Asserted, "CROSS-VERIFIED": Asserted,
	"VERIFIED": Asserted, "CONFIRMED": Asserted, "OWNER-STATED": Asserted, "STATED": Asserted,
	"INFERRED": Hedged, "PROXY": Hedged, "ASSUMED": Hedged,
	"HYPOTHESIS": Speculative, "SPECULATIVE": Speculative, "UNVERIFIED": Speculative,
	"UNKNOWN": OpenQuestion, "OPEN": OpenQuestion, "OPEN QUESTION": OpenQuestion, "TBD": OpenQuestion,
}

// MapLabel gives the strength a lexicon label maps to; ok is false for a word outside the lexicon.
func MapLabel(label string) (m MapsTo, ok bool) {
	m, ok = mapping[label]
	return m, ok
}

// Assertion is the claims.assertion the strength stands for (an open question is stated as speculative).
func (m MapsTo) Assertion() doc.Assertion {
	switch m {
	case Asserted:
		return doc.Asserted
	case Hedged:
		return doc.Hedged
	default:
		return doc.Speculative
	}
}

// Occurrence is one label use in one document.
type Occurrence struct {
	Label  string
	DocUID string
	Path   string
	Line   int
	Form   claims.LabelForm
}

// Example is where a label is used.
type Example struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// Vocab is one epistemic_vocab row.
type Vocab struct {
	Label       string
	MapsTo      MapsTo
	Occurrences int
	DocCount    int
	Adopted     bool
	Examples    []Example
}

// Adopt counts the non-stray occurrences per label and returns one row per label seen, sorted by label. Stray forms
// and words outside the lexicon never count.
func Adopt(occurrences []Occurrence) []Vocab {
	type acc struct {
		n    int
		docs map[string]struct{}
		ex   []Example
	}
	byLabel := map[string]*acc{}
	for _, o := range occurrences {
		if o.Form == claims.FormStray {
			continue
		}
		if _, ok := mapping[o.Label]; !ok {
			continue
		}
		a := byLabel[o.Label]
		if a == nil {
			a = &acc{docs: map[string]struct{}{}}
			byLabel[o.Label] = a
		}
		a.n++
		a.docs[o.DocUID] = struct{}{}
		a.ex = append(a.ex, Example{Path: o.Path, Line: o.Line})
	}
	out := make([]Vocab, 0, len(byLabel))
	for label, a := range byLabel {
		slices.SortFunc(a.ex, func(x, y Example) int {
			if c := strings.Compare(x.Path, y.Path); c != 0 {
				return c
			}
			return x.Line - y.Line
		})
		a.ex = slices.Compact(a.ex)
		if len(a.ex) > MaxExamples {
			a.ex = a.ex[:MaxExamples]
		}
		out = append(out, Vocab{
			Label: label, MapsTo: mapping[label], Occurrences: a.n, DocCount: len(a.docs),
			Adopted:  a.n >= MinOccurrences && len(a.docs) >= MinDocs,
			Examples: a.ex,
		})
	}
	slices.SortFunc(out, func(x, y Vocab) int { return strings.Compare(x.Label, y.Label) })
	return out
}

// Override is the result of applying the vocabulary to a claim.
type Override struct {
	Assertion doc.Assertion
	Source    doc.AssertionSource
	// Label is the repo's own label, kept as epistemic_label (OWNER-STATED stays visible as such).
	Label string
	// OpenQuestion is set when the label maps to open_question (the claims engine also records an idea).
	OpenQuestion bool
}

// Apply overrides a claim's assertion with the adopted labels that apply to it (written on its sentence, or on the
// bullet or table row containing it). When several apply, the weakest wins so a label never upgrades certainty; ties
// keep the first label. ok is false when no adopted label applies.
func Apply(vocab []Vocab, claimLabels []string) (o Override, ok bool) {
	best := -1
	for _, l := range claimLabels {
		i := slices.IndexFunc(vocab, func(v Vocab) bool { return v.Adopted && v.Label == l })
		if i < 0 {
			continue
		}
		if r := rank(vocab[i].MapsTo); r > best {
			best = r
			v := vocab[i]
			o = Override{Assertion: v.MapsTo.Assertion(), Source: doc.AssertionFromRepoVocabulary, Label: v.Label, OpenQuestion: v.MapsTo == OpenQuestion}
		}
	}
	return o, best >= 0
}

func rank(m MapsTo) int {
	switch m {
	case Asserted:
		return 0
	case Hedged:
		return 1
	case Speculative:
		return 2
	default:
		return 3
	}
}

// Describe is a one-line summary of a row for logs and the Settings list.
func (v *Vocab) Describe() string {
	return fmt.Sprintf("%s -> %s (%d in %d docs, adopted=%t)", v.Label, v.MapsTo, v.Occurrences, v.DocCount, v.Adopted)
}
