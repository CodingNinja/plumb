// Package claims is the pure claims engine (claims.checkable@1, claims.spo@1 and, through engines/epistemic,
// claims.epistemic_vocab@1; APP_DESIGN §10.9): it turns the adapters' claim candidates (markdown/claims, M3a) into
// claim rows of one document: the claim_key with the document's uid, the final assertion strength (hedge lexicon,
// investigation speculation sections, the repo's adopted epistemic labels) and the subject / predicate / object
// split with its pattern_key. It also owns the shared phrase normaliser Norm and the keys SubjectKey and PatternKey
// that refutation (m5-08) and refusal (m5-10) import: see Norm for that contract.
//
// Pure: no clock, no git, no store; the adapter (indexer/derive/eng_claims.go) gathers the inputs. Decisions:
// decisions/m5-07-norm-spo.md and decisions/m5-07-claims-adapter.md.
package claims

import (
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/epistemic"
	mdclaims "plumb.app/backend/internal/markdown/claims"
	"plumb.app/backend/internal/markdown/doc"
)

// Strength is a claim's final assertion strength and where it came from.
type Strength struct {
	Assertion doc.Assertion
	Source    doc.AssertionSource
	// Label is the adopted repo label that set it, or "".
	Label string
	// OpenQuestion is true when that label maps to open_question (the claim is speculative and also an open
	// question).
	OpenQuestion bool
}

// Context is what decides a claim's strength beyond its own sentence.
type Context struct {
	// Intent is the document's intent (snapshot_documents.intent).
	Intent string
	// InSpeculationSection is true when the claim lies in a section headed Hypothesis/Speculation (or under one).
	InSpeculationSection bool
	// Labels are the epistemic labels written on the claim's sentence, list item or table row (LabelsFor).
	Labels []string
	// Vocab is the repository's vocabulary; only adopted labels apply.
	Vocab []epistemic.Vocab
}

// Assertion is P8 for one claim: the hedge-lexicon strength from extraction (a hedge cue gives hedged, a closing
// "?" speculative), then speculative for a claim in a Hypothesis/Speculation section of an investigation
// (assertion_source section), then an adopted repo label on the claim's sentence or row overrides both
// (assertion_source repo_vocabulary; the weakest label wins, engines/epistemic.Apply). Investigation claims at most
// hedged in capsules is the capsule's rule, not stored here.
func Assertion(c *doc.Claim, ctx *Context) Strength {
	s := Strength{Assertion: c.Assertion, Source: doc.AssertionFromLexicon}
	if s.Assertion == "" {
		s.Assertion = doc.Asserted
	}
	if ctx.InSpeculationSection && ctx.Intent == SpeculationIntent && s.Assertion != doc.Speculative {
		s = Strength{Assertion: doc.Speculative, Source: doc.AssertionFromSection}
	}
	if o, ok := epistemic.Apply(ctx.Vocab, ctx.Labels); ok {
		s = Strength{Assertion: o.Assertion, Source: o.Source, Label: o.Label, OpenQuestion: o.OpenQuestion}
	}
	return s
}

// Claim is one claim row of a document (the claims table without content_id and doc_id).
type Claim struct {
	SectionOrdinal int
	ClaimKey       string
	ValueSignature string
	Text           string
	Tokens         []doc.CheckableToken
	Strength       Strength
	HedgeCues      []string
	StartByte      int
	EndByte        int
	QuotePrefix    string
	QuoteSuffix    string
	// Subject, Predicate and Object are the claims.spo@1 split (all "" when there is none); PatternKey is set when
	// all three are.
	Subject, Predicate, Object string
	PatternKey                 string
	Extractor                  string
	Basis                      doc.Basis
}

// Build makes the claim row of candidate c in the document docUID: claim_key = sha256(doc uid + masked text) (two
// documents sharing one content get their own keys), the value signature (EmptySignature when nothing is masked),
// the strength (Assertion) and the SPO split of the claim's text.
func Build(docUID core.DocUID, c *doc.Claim, ctx *Context) Claim {
	sig := c.ValueSignature
	if sig == "" {
		sig = EmptySignature
	}
	out := Claim{
		SectionOrdinal: c.SectionOrdinal,
		ClaimKey:       mdclaims.Key(docUID, c.MaskedText),
		ValueSignature: sig,
		Text:           c.Text,
		Tokens:         slices.Clone(c.CheckableTokens),
		Strength:       Assertion(c, ctx),
		HedgeCues:      slices.Clone(c.HedgeCues),
		StartByte:      c.Range.StartByte,
		EndByte:        c.Range.EndByte,
		QuotePrefix:    c.QuotePrefix,
		QuoteSuffix:    c.QuoteSuffix,
		Extractor:      c.Extractor,
		Basis:          c.Basis,
	}
	if out.Extractor == "" {
		out.Extractor = mdclaims.ExtractorID
	}
	if out.Basis == "" {
		out.Basis = doc.BasisObserved
	}
	if s, p, o, ok := SPO(c.Text, Document); ok {
		out.Subject, out.Predicate, out.Object = s, p, o
		out.PatternKey = PatternKey(s, p, o)
	}
	return out
}

// SpeculationSections returns the ordinals of the sections headed Hypothesis/Speculation
// (markdown/claims.IsSpeculationHeading) and of every section nested under one.
func SpeculationSections(sections []doc.Section) map[int]bool {
	byOrd := make(map[int]*doc.Section, len(sections))
	for i := range sections {
		byOrd[sections[i].Ordinal] = &sections[i]
	}
	out := map[int]bool{}
	for i := range sections {
		for s, hops := &sections[i], 0; s != nil && hops <= len(sections); hops++ {
			if mdclaims.IsSpeculationHeading(s.Heading) {
				out[sections[i].Ordinal] = true
				break
			}
			s = byOrd[s.Parent]
			if s != nil && s.Ordinal == sections[i].Ordinal {
				break
			}
		}
	}
	return out
}

// Block is a text block of a document, as far as label placement needs it.
type Block struct {
	Kind      doc.TextBlockKind
	Section   int
	StartByte int
	EndByte   int
	// StartLine identifies a table row: the cells of one row share it.
	StartLine int
}

// Label is one epistemic label occurrence of a document (markdown/claims.LabelOccurrence).
type Label struct {
	Label     string
	Stray     bool
	StartByte int
	EndByte   int
}

// LabelsFor returns the labels that apply to the claim at [start, end) (§10.9: "applied to a sentence, or to the
// bullet or table row containing it"): every non-stray label inside the claim's sentence; in a list item, every one
// of the item; in a table cell, every one of the cells of the same row. Order is document order, without
// duplicates.
func LabelsFor(start, end int, blocks []Block, labels []Label) []string {
	lo, hi := start, end
	row := -1
	section := 0
	for i := range blocks {
		b := &blocks[i]
		if start < b.StartByte || start >= b.EndByte {
			continue
		}
		switch b.Kind {
		case doc.TextListItem:
			lo, hi = b.StartByte, b.EndByte
		case doc.TextTableCell:
			row, section = b.StartLine, b.Section
		}
		break
	}
	var out []string
	in := func(l *Label) bool {
		if l.StartByte >= lo && l.EndByte <= hi {
			return true
		}
		if row < 0 {
			return false
		}
		for i := range blocks {
			b := &blocks[i]
			if b.Kind == doc.TextTableCell && b.StartLine == row && b.Section == section && l.StartByte >= b.StartByte &&
				l.EndByte <= b.EndByte {
				return true
			}
		}
		return false
	}
	for i := range labels {
		l := &labels[i]
		if !l.Stray && in(l) && !slices.Contains(out, l.Label) {
			out = append(out, l.Label)
		}
	}
	return out
}
