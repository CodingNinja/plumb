package claims

import (
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
)

// LabelForm is how an epistemic label is written.
type LabelForm string

// The forms of a label occurrence.
const (
	FormBracket       LabelForm = "bracket"        // [INFERRED]
	FormParenthesis   LabelForm = "parenthesis"    // (READ)
	FormTableCell     LabelForm = "table_cell"     // a cell holding only the label
	FormSentenceStart LabelForm = "sentence_start" // READ: ..., READ — ..., READ) ...
	FormBoldLeadIn    LabelForm = "bold_lead_in"   // **READ** ...
	FormStray         LabelForm = "stray"          // the word, not used as a label
)

// LabelLexicon is the candidate lexicon (APP_DESIGN §10.9).
func LabelLexicon() []string {
	return []string{
		"READ", "MEASURED", "CAPTURED", "OBSERVED", "CROSS-VERIFIED", "VERIFIED", "CONFIRMED",
		"OWNER-STATED", "STATED", "INFERRED", "PROXY", "ASSUMED", "HYPOTHESIS", "SPECULATIVE",
		"UNKNOWN", "OPEN", "OPEN QUESTION", "TBD", "UNVERIFIED",
	}
}

// LabelOccurrence is one lexicon word in a block and the form it takes.
type LabelOccurrence struct {
	Label          string
	Form           LabelForm
	SectionOrdinal int
	Range          doc.SourceRange
}

var reLabel = func() *regexp.Regexp {
	words := LabelLexicon()
	slices.SortStableFunc(words, func(a, b string) int { return len(b) - len(a) })
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = regexp.QuoteMeta(w)
	}
	return regexp.MustCompile(strings.Join(quoted, "|"))
}()

// findLabels returns the label occurrences of one block. sentences are the block's sentence
// segments (a label at a sentence start can be a label form).
func findLabels(b *doc.TextBlock, sentences []seg) []LabelOccurrence {
	var out []LabelOccurrence
	text := b.Text
	for _, m := range reLabel.FindAllStringIndex(text, -1) {
		s, e := m[0], m[1]
		if s > 0 && (isWordByte(text[s-1]) || text[s-1] == '-') {
			continue
		}
		if e < len(text) && (isWordByte(text[e]) || (text[e] == '-' && e+1 < len(text) && isWordByte(text[e+1]))) {
			continue
		}
		out = append(out, LabelOccurrence{
			Label: text[s:e], Form: labelForm(b, sentences, s, e),
			SectionOrdinal: b.SectionOrdinal, Range: rangeIn(b, s, e),
		})
	}
	return out
}

func labelForm(b *doc.TextBlock, sentences []seg, s, e int) LabelForm {
	text := b.Text
	if b.Kind == doc.TextTableCell {
		inner := strings.TrimSpace(text)
		inner = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(inner, "["), "("), "]")
		inner = strings.TrimSuffix(inner, ")")
		if inner == text[s:e] {
			return FormTableCell
		}
	}
	var before, after byte
	if s > 0 {
		before = text[s-1]
	}
	if e < len(text) {
		after = text[e]
	}
	switch {
	case before == '[' && after == ']':
		return FormBracket
	case before == '(' && after == ')':
		return FormParenthesis
	}
	atStart := slices.ContainsFunc(sentences, func(g seg) bool { return g.start == s })
	if atStart && boldAround(b, s, e) {
		return FormBoldLeadIn
	}
	if atStart {
		rest := strings.TrimLeft(text[e:], " ")
		for _, p := range []string{":", "—", "–", ")"} {
			if strings.HasPrefix(rest, p) {
				return FormSentenceStart
			}
		}
	}
	return FormStray
}

// boldAround reports whether the label is the (strong) emphasised text: a text span that
// starts at the label, covers it (and at most a following colon) and whose source is four
// bytes longer than its text (the two ** or __ pairs).
func boldAround(b *doc.TextBlock, s, e int) bool {
	for _, sp := range b.Spans {
		if sp.TextStart != s || sp.Kind != doc.SpanText {
			continue
		}
		covered := sp.TextEnd - sp.TextStart
		if (sp.TextEnd == e || (sp.TextEnd == e+1 && b.Text[e] == ':')) && sp.Source.Len() == covered+4 {
			return true
		}
	}
	return false
}
