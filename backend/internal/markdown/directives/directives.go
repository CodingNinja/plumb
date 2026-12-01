// Package directives extracts instructions.directive@2 records from the
// TextBlocks of an agent instruction file (APP_DESIGN §10.8): bullet items and
// sentences that start with, or contain, an imperative cue (always, never,
// must, do not, use, prefer, avoid, only, must not, should not, is banned,
// is required, ...), and sentences led by a condition label ("When X: do Y").
//
// Each record carries the modality, the subject noun phrase, the subject
// tokens from a fixed lexicon, is_absolute, the normalised text and the
// source range; Key derives directive_key (§9.1.1). Origin (blame), scope_glob
// and agents are filled by the agent-instructions adapter, not here.
//
// There is no part-of-speech tagger in Go; the subject rule is deterministic
// and documented in decisions/m3a-11-subject-rule.md. Everything is pure: the
// same blocks give the same directives.
package directives

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// RuleID is the rule that produces these directives. 2: a sentence led by a condition label ("When X: do Y") is a
// directive although its body has no cue word.
const RuleID = "instructions.directive@2"

// maxSentenceBytes drops run-on sentences: a directive is a short line.
const maxSentenceBytes = 600

// Extract returns the directives in blocks, in document order. Only
// paragraphs, list items and block quotes are read; headings and table cells
// are not instructions. Questions are skipped.
func Extract(blocks []doc.TextBlock) []doc.Directive {
	out := []doc.Directive{}
	for i := range blocks {
		b := &blocks[i]
		switch b.Kind {
		case doc.TextParagraph, doc.TextListItem, doc.TextBlockQuote:
		default:
			continue
		}
		for _, sent := range splitSentences(b.Text) {
			if d, ok := directiveOf(b, sent); ok {
				out = append(out, d)
			}
		}
	}
	return out
}

// Key is directive_key: the lowercase hex sha256 of the document uid followed
// by the normalised text. text may be raw or already normalised.
func Key(docUID core.DocUID, text string) string {
	sum := sha256.Sum256([]byte(docUID.String() + Normalise(text)))
	return hex.EncodeToString(sum[:])
}

// Normalise lowercases text, collapses whitespace runs to one space, removes
// a leading list marker and trailing sentence punctuation. Normalise is
// idempotent.
func Normalise(text string) string {
	s := strings.ToLower(strings.Join(strings.Fields(text), " "))
	s = strings.TrimLeft(s, "-*+> ")
	s = strings.TrimRight(s, ".!?;:, ")
	return s
}

// span is a sentence as byte offsets into a block's Text.
type span struct{ start, end int }

// splitSentences splits at ". ", "! " and "? " followed by something other
// than a lowercase letter, except after common abbreviations. Offsets exclude
// surrounding spaces; empty sentences are dropped.
func splitSentences(text string) []span {
	var out []span
	start := 0
	emit := func(end int) {
		s, e := start, end
		for s < e && text[s] == ' ' {
			s++
		}
		for e > s && text[e-1] == ' ' {
			e--
		}
		if s < e {
			out = append(out, span{s, e})
		}
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		j := i + 1
		for j < len(text) && (text[j] == '.' || text[j] == '!' || text[j] == '?' || text[j] == ')' || text[j] == '"') {
			j++
		}
		if j >= len(text) {
			continue
		}
		if text[j] != ' ' {
			i = j - 1
			continue
		}
		k := j
		for k < len(text) && text[k] == ' ' {
			k++
		}
		if k < len(text) && isLowerStart(text[k:]) {
			i = j - 1
			continue
		}
		if c == '.' && endsWithAbbreviation(text[:i]) {
			continue
		}
		emit(j)
		start = j
		i = j - 1
	}
	emit(len(text))
	return out
}

func isLowerStart(s string) bool {
	for _, r := range s {
		return unicode.IsLower(r)
	}
	return false
}

var abbreviations = []string{"e.g", "i.e", "etc", "vs", "cf", "approx", "incl"}

func endsWithAbbreviation(before string) bool {
	lower := strings.ToLower(before)
	for _, a := range abbreviations {
		if strings.HasSuffix(lower, a) && (len(lower) == len(a) || !isWordByte(lower[len(lower)-len(a)-1])) {
			return true
		}
	}
	return false
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// directiveOf builds the directive for one sentence of block b, if it has a cue.
func directiveOf(b *doc.TextBlock, sent span) (doc.Directive, bool) {
	raw := b.Text[sent.start:sent.end]
	if len(raw) > maxSentenceBytes || strings.HasSuffix(raw, "?") {
		return doc.Directive{}, false
	}
	// body is the sentence after a "Label:" lead-in and filler such as "please".
	bodyStart := sent.start + leadLen(raw)
	c, ok := findCue(b.Text, bodyStart, sent.end)
	if !ok {
		// "When converting units: only through …", "Before you commit: run the tests": a condition label states
		// when, and what follows is the instruction, cue word or not.
		if c, ok = conditionCue(b.Text, sent); !ok {
			return doc.Directive{}, false
		}
		bodyStart = c.start
	}
	text := strings.Join(strings.Fields(raw), " ")
	return doc.Directive{
		SectionOrdinal: b.SectionOrdinal,
		Text:           text,
		NormalisedText: Normalise(text),
		Modality:       c.modality,
		Subject:        subjectOf(b.Text, bodyStart, sent.end, c),
		SubjectTokens:  subjectTokens(b, sent),
		Agents:         []string{},
		IsAbsolute:     isAbsolute(text),
		Range:          sourceRange(b, sent),
		RuleID:         RuleID,
	}, true
}

// sourceRange maps a sentence of b.Text to source bytes through the spans.
// Where the first or last span maps one-to-one onto one line of source the
// range is exact; otherwise it widens to that span's bounds.
func sourceRange(b *doc.TextBlock, sent span) doc.SourceRange {
	first, last := -1, -1
	for i, sp := range b.Spans {
		if sp.TextEnd > sent.start && sp.TextStart < sent.end {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return b.Range
	}
	r := b.Spans[first].Source
	if sp := b.Spans[first]; sp.TextStart < sent.start && oneToOne(sp) {
		d := sent.start - sp.TextStart
		r.StartByte += d
		r.Col += d
	}
	end := b.Spans[last].Source
	if sp := b.Spans[last]; sp.TextEnd > sent.end && oneToOne(sp) {
		end.EndByte -= sp.TextEnd - sent.end
	}
	r.EndByte, r.EndLine = end.EndByte, end.EndLine
	return r
}

func oneToOne(sp doc.TextSpan) bool {
	return sp.Source.StartLine == sp.Source.EndLine && sp.Source.Len() == sp.TextEnd-sp.TextStart
}
