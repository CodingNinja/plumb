package claims

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// longSentenceRunes is the length from which a sentence is split again at semicolons.
const longSentenceRunes = 300

type seg struct{ start, end int } // byte offsets in the block text, trimmed

// abbreviations that end in a period without ending the sentence.
var abbreviations = map[string]bool{
	"e.g": true, "i.e": true, "vs": true, "cf": true, "approx": true,
	"mr": true, "mrs": true, "dr": true, "fig": true,
}

// splitSentences cuts text into trimmed sentences. A break is a run of . ! ? (with closing
// quotes or brackets) followed by whitespace and then something that is not a lowercase
// letter, unless the period belongs to an abbreviation. Sentences of 300 characters or more
// are split again after each "; ".
func splitSentences(text string) []seg {
	var out []seg
	start := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		j := i + 1
		for j < len(text) && strings.IndexByte(".!?)]\"'*", text[j]) >= 0 {
			j++
		}
		if j < len(text) && !isSpaceByte(text[j]) {
			i = j - 1
			continue
		}
		k := j
		for k < len(text) && isSpaceByte(text[k]) {
			k++
		}
		if k < len(text) {
			r, _ := utf8.DecodeRuneInString(text[k:])
			if unicode.IsLower(r) || (c == '.' && abbreviationBefore(text[start:i])) {
				i = j - 1
				continue
			}
		}
		out = appendSeg(out, text, start, j)
		start = k
		i = j - 1
	}
	out = appendSeg(out, text, start, len(text))
	return out
}

func appendSeg(out []seg, text string, start, end int) []seg {
	s := trimSeg(text, start, end)
	if s.end <= s.start {
		return out
	}
	if utf8.RuneCountInString(text[s.start:s.end]) < longSentenceRunes {
		return append(out, s)
	}
	piece := s.start
	for i := s.start; i < s.end; i++ {
		if text[i] == ';' && (i+1 >= s.end || isSpaceByte(text[i+1])) {
			if p := trimSeg(text, piece, i); p.end > p.start {
				out = append(out, p)
			}
			piece = i + 1
		}
	}
	if p := trimSeg(text, piece, s.end); p.end > p.start {
		out = append(out, p)
	}
	return out
}

func trimSeg(text string, start, end int) seg {
	for start < end && isSpaceByte(text[start]) {
		start++
	}
	for end > start && isSpaceByte(text[end-1]) {
		end--
	}
	return seg{start, end}
}

func abbreviationBefore(s string) bool {
	i := len(s)
	for i > 0 && (s[i-1] == '.' || isWordByte(s[i-1])) {
		i--
	}
	return abbreviations[strings.ToLower(s[i:])]
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}
