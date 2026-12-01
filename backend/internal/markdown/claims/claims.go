package claims

import (
	"slices"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// ExtractorID is the extractor id of the claims this package produces.
const ExtractorID = "rule:checkable-sentence@1"

// quoteContext is the number of characters kept on each side of a claim as its quote
// prefix and suffix.
const quoteContext = 32

// Options carries what the caller knows about the document.
type Options struct {
	// SpeculationSections holds the ordinals of the sections whose heading names a
	// speculation (see IsSpeculationHeading). Claims inside are flagged, not re-rated.
	SpeculationSections map[int]bool
}

// Candidate is a claim candidate and the facts that are not columns of the claim.
type Candidate struct {
	Claim doc.Claim
	// InSpeculationSection is true when the claim lies in a speculation section; M5
	// decides what that does to the assertion.
	InSpeculationSection bool
}

// Key is the claim_key of the candidate in the document docUID.
func (c *Candidate) Key(docUID core.DocUID) string { return Key(docUID, c.Claim.MaskedText) }

// Result is what Extract finds in one document.
type Result struct {
	Candidates []Candidate
	// Labels lists every lexicon word with its form, strays included, in document order.
	Labels []LabelOccurrence
	// HedgeDensity is hedged sentences over all sentences of non-heading blocks (0 when
	// there are none): the contents.hedge_density column.
	HedgeDensity float64
}

// EpistemicLabels returns the occurrences that are used as labels (not strays) in the
// shape of doc.ParsedDocument.EpistemicLabels.
func (r Result) EpistemicLabels() []doc.EpistemicLabel {
	out := []doc.EpistemicLabel{}
	for _, l := range r.Labels {
		if l.Form != FormStray {
			out = append(out, doc.EpistemicLabel{Label: l.Label, SectionOrdinal: l.SectionOrdinal, Range: l.Range})
		}
	}
	return out
}

// Extract finds the claim candidates, the label occurrences and the hedge density of the
// blocks of one document. Headings are not searched for claims or counted as sentences.
func Extract(blocks []doc.TextBlock, opts Options) Result {
	res := Result{Candidates: []Candidate{}, Labels: []LabelOccurrence{}}
	var sentences, hedged int
	for i := range blocks {
		b := &blocks[i]
		segs := splitSentences(b.Text)
		res.Labels = append(res.Labels, findLabels(b, segs)...)
		if b.Kind == doc.TextHeading {
			continue
		}
		for _, g := range segs {
			sentences++
			text := b.Text[g.start:g.end]
			code := codeRanges(b, g)
			cues, q := hedgeCues(text, code)
			if len(cues) > 0 {
				hedged++
			}
			toks := findTokens(text, code)
			if len(toks) == 0 || isDefinitionCell(b, text, code) {
				continue
			}
			masked, sig := maskSentence(text, toks)
			res.Candidates = append(res.Candidates, Candidate{
				InSpeculationSection: opts.SpeculationSections[b.SectionOrdinal],
				Claim: doc.Claim{
					SectionOrdinal:  b.SectionOrdinal,
					Text:            text,
					MaskedText:      masked,
					ValueSignature:  sig,
					CheckableTokens: checkable(toks),
					Assertion:       assertionOf(cues, q),
					HedgeCues:       nonNil(cues),
					AssertionSource: doc.AssertionFromLexicon,
					QuotePrefix:     tail(b.Text[:g.start], quoteContext),
					QuoteSuffix:     head(b.Text[g.end:], quoteContext),
					Range:           rangeIn(b, g.start, g.end),
					Extractor:       ExtractorID,
					Basis:           doc.BasisObserved,
				},
			})
		}
	}
	if sentences > 0 {
		res.HedgeDensity = float64(hedged) / float64(sentences)
	}
	return res
}

func checkable(toks []token) []doc.CheckableToken {
	out := make([]doc.CheckableToken, 0, len(toks))
	for _, t := range toks {
		ct := doc.CheckableToken{Kind: t.kind, Value: strings.TrimSpace(t.value)}
		if !slices.Contains(out, ct) {
			out = append(out, ct)
		}
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// codeRanges returns the parts of sentence g of block b that came from code spans, as
// offsets relative to the sentence.
func codeRanges(b *doc.TextBlock, g seg) []seg {
	var out []seg
	for _, sp := range b.Spans {
		if sp.Kind != doc.SpanCode {
			continue
		}
		s, e := max(sp.TextStart, g.start), min(sp.TextEnd, g.end)
		if s < e {
			out = append(out, seg{s - g.start, e - g.start})
		}
	}
	return out
}

// tail returns the last n characters of s.
func tail(s string, n int) string {
	i := len(s)
	for ; n > 0 && i > 0; n-- {
		_, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
	}
	return s[i:]
}

// head returns the first n characters of s.
func head(s string, n int) string {
	i := 0
	for ; n > 0 && i < len(s); n-- {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i]
}
