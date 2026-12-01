// Package lang detects a document's dominant language, deterministically and
// without a model: it replaces the macOS NLLanguageRecognizer of the Swift
// design (APP_DESIGN §10.17, §9.1 contents.doc_language).
//
// The result is a BCP 47 tag ("en", "de", "ja", ...) or Unknown. Detection runs
// over prose only: fenced and indented code, inline code, URLs and HTML are
// stripped first (DetectMarkdown), or the caller passes the plain text of the
// parser's TextBlocks that are not code spans (DetectBlocks).
//
// Two steps, both pure counting:
//
//  1. Unicode script shares over the letters. Kana anywhere means Japanese
//     (kana is unique to it, and Japanese prose mixes in Han); Hangul means
//     Korean; Han alone means Chinese; Cyrillic, Greek, Arabic, Hebrew, Thai
//     and Devanagari map to their main language (Cyrillic with Ukrainian-only
//     letters is "uk").
//  2. For Latin script, stop-word scores for en, de, fr, es, it, nl and pt.
//     The best language needs enough words, enough stop-word hits, a share of
//     the words, and a clear margin over the runner-up; otherwise Unknown.
package lang

import (
	"strings"
	"unicode"

	"plumb.app/backend/internal/markdown/doc"
)

// Unknown is the result when the text is too short or too ambiguous.
const Unknown = "unknown"

// Thresholds. They are tuned so the five-to-fifteen word documents in the
// nonEnglish fixture are recognised and a single shared word is not.
const (
	minLetters     = 12   // fewer letters than this: Unknown
	minWords       = 5    // fewer Latin words than this: Unknown
	minHits        = 2    // stop-word hits the winner needs
	minShare       = 0.18 // winner's hits / words
	minMargin      = 1.5  // winner's score / runner-up's score
	minScriptShare = 0.3  // share of letters a non-Latin script needs
)

// Detect returns the dominant language of plain prose.
func Detect(prose string) string {
	var counts scriptCounts
	letters := 0
	for _, r := range prose {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		counts.add(r)
	}
	if letters < minLetters && counts.kana+counts.hangul+counts.han == 0 {
		return Unknown
	}
	if letters == 0 {
		return Unknown
	}
	if tag, ok := counts.scriptTag(letters); ok {
		return tag
	}
	return latinLanguage(prose)
}

// DetectBlocks returns the dominant language of the text blocks, leaving out
// code spans and headings' markup (the blocks hold plain text already).
func DetectBlocks(blocks []doc.TextBlock) string {
	var b strings.Builder
	for i := range blocks {
		bl := &blocks[i]
		for _, sp := range bl.Spans {
			if sp.Kind == doc.SpanCode || sp.TextStart < 0 || sp.TextEnd > len(bl.Text) || sp.TextStart > sp.TextEnd {
				continue
			}
			b.WriteString(stripURLs(bl.Text[sp.TextStart:sp.TextEnd]))
			b.WriteByte(' ')
		}
		if len(bl.Spans) == 0 {
			b.WriteString(stripURLs(bl.Text))
			b.WriteByte(' ')
		}
	}
	return Detect(b.String())
}

// DetectMarkdown returns the dominant language of Markdown source: fenced and
// indented code blocks, inline code, HTML tags, link targets and bare URLs are
// removed first. It exists for callers that have no parse (and for tests).
func DetectMarkdown(src string) string {
	return Detect(proseOf(src))
}

// scriptCounts counts letters per script.
type scriptCounts struct {
	kana, hangul, han, cyrillic, greek, arabic, hebrew, thai, devanagari, ukrainian int
}

func (c *scriptCounts) add(r rune) {
	switch {
	case unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r):
		c.kana++
	case unicode.Is(unicode.Hangul, r):
		c.hangul++
	case unicode.Is(unicode.Han, r):
		c.han++
	case unicode.Is(unicode.Cyrillic, r):
		c.cyrillic++
		switch r {
		case 'і', 'ї', 'є', 'ґ', 'І', 'Ї', 'Є', 'Ґ':
			c.ukrainian++
		}
	case unicode.Is(unicode.Greek, r):
		c.greek++
	case unicode.Is(unicode.Arabic, r):
		c.arabic++
	case unicode.Is(unicode.Hebrew, r):
		c.hebrew++
	case unicode.Is(unicode.Thai, r):
		c.thai++
	case unicode.Is(unicode.Devanagari, r):
		c.devanagari++
	}
}

// scriptTag maps a dominant non-Latin script to its language. Japanese needs
// kana only as a small share because kanji dominate running text.
func (c *scriptCounts) scriptTag(letters int) (string, bool) {
	share := func(n int) bool { return float64(n) >= minScriptShare*float64(letters) }
	switch {
	case c.kana > 0 && share(c.kana+c.han+c.hangul) && c.kana >= c.hangul:
		return "ja", true
	case c.hangul > 0 && share(c.hangul):
		return "ko", true
	case share(c.han):
		return "zh", true
	case share(c.cyrillic):
		if c.ukrainian > 0 {
			return "uk", true
		}
		return "ru", true
	case share(c.greek):
		return "el", true
	case share(c.arabic):
		return "ar", true
	case share(c.hebrew):
		return "he", true
	case share(c.thai):
		return "th", true
	case share(c.devanagari):
		return "hi", true
	}
	return "", false
}

// latinLanguage scores the stop-word lists over the lowercased words.
func latinLanguage(prose string) string {
	words := splitWords(prose)
	if len(words) < minWords {
		return Unknown
	}
	best, bestScore, second := "", 0.0, 0.0
	for _, l := range languages {
		s := l.score(words)
		switch {
		case s > bestScore:
			best, second, bestScore = l.tag, bestScore, s
		case s > second:
			second = s
		}
	}
	if bestScore < minHits || bestScore < minShare*float64(len(words)) {
		return Unknown
	}
	if second > 0 && bestScore < minMargin*second {
		return Unknown
	}
	return best
}

// splitWords returns the lowercased letter runs (apostrophes inside a word are
// kept) of s; digits and punctuation separate words.
func splitWords(s string) []string {
	var words []string
	start := -1
	for i, r := range s {
		in := unicode.IsLetter(r) || (r == '\'' || r == '’') && start >= 0
		switch {
		case in && start < 0:
			start = i
		case !in && start >= 0:
			words = append(words, strings.ToLower(s[start:i]))
			start = -1
		}
	}
	if start >= 0 {
		words = append(words, strings.ToLower(s[start:]))
	}
	return words
}
