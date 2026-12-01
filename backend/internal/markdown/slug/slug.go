// Package slug computes GitHub-compatible heading anchors (APP_DESIGN §10.3,
// AM1 §4.2: the slugger is written by us and tested against GitHub's output).
//
// # Input contract
//
// Slug and Slugger.Slug take the heading's rendered plain text, not its
// Markdown source. Whoever builds the text (the section builder, m3a-07) must
// hand over:
//
//   - the text of inline code spans, without the backticks;
//   - the text of links and images (the label or alt text), without the
//     destination or the brackets;
//   - the text of emphasis, strong and strikethrough, without the markers;
//   - entity references already decoded, and backslash escapes already
//     resolved;
//   - no raw inline HTML tags (the text between them stays);
//   - no trailing {#custom-id} (use SplitCustomID first);
//   - soft line breaks inside the heading as a single space.
//
// Leading and trailing spaces are NOT trimmed here, exactly as in GitHub: the
// parser strips them from an ATX heading before it reaches the slugger, and a
// trailing space that survives (a setext heading text ending in a space)
// becomes a trailing "-".
//
// # Algorithm (the semantics of github-slugger)
//
//  1. Lowercase (full Unicode lowercasing as JavaScript does it: "İ" becomes
//     "i" plus U+0307, and a word-final capital sigma becomes "ς").
//  2. Remove every character that is not a letter (L*), mark (M*), decimal
//     number (Nd), letter number (Nl), connector punctuation (Pc, which holds
//     "_"), "-" or U+0020. Tabs, no-break spaces and other whitespace are
//     removed, not converted.
//  3. Replace each U+0020 with "-". Runs of "-" are kept as they are.
//
// Duplicates within one document get "-1", "-2", ... in document order. A
// generated slug also counts as taken when an explicit id (Reserve) used it
// earlier. An empty heading slugs to "" and repeats as "-1", "-2" like any
// other.
//
// The Unicode tables come from the Go toolchain; GitHub's come from its own
// Unicode version, so characters assigned only in the newest Unicode release
// can differ until both catch up (testdata/fixtures.json shows none today).
package slug

import (
	"strconv"
	"strings"
	"unicode"
)

// Slug returns the GitHub slug of one heading's plain text, without any
// duplicate handling.
func Slug(text string) string {
	rs := []rune(text)
	var b strings.Builder
	b.Grow(len(text))
	for i, r := range rs {
		for _, l := range lower(rs, i, r) {
			switch {
			case l == ' ':
				b.WriteByte('-')
			case keep(l):
				b.WriteRune(l)
			}
		}
	}
	return b.String()
}

// keep reports whether a (lowercased) rune survives step 2.
func keep(r rune) bool {
	if r == '-' {
		return true
	}
	return unicode.In(r, unicode.L, unicode.M, unicode.Nd, unicode.Nl, unicode.Pc, unicode.Other_Alphabetic)
}

// lower lowercases rs[i] the way JavaScript's String.prototype.toLowerCase
// does for the two cases where it differs from a rune-by-rune mapping.
func lower(rs []rune, i int, r rune) []rune {
	switch r {
	case 'İ': // İ
		return []rune{'i', '̇'}
	case 'Σ':
		if finalSigma(rs, i) {
			return []rune{'ς'}
		}
	}
	return []rune{unicode.ToLower(r)}
}

// finalSigma implements the Final_Sigma context: a cased letter before
// (ignoring combining marks and apostrophes) and none after.
func finalSigma(rs []rune, i int) bool {
	before := false
	for j := i - 1; j >= 0; j-- {
		if caseIgnorable(rs[j]) {
			continue
		}
		before = cased(rs[j])
		break
	}
	if !before {
		return false
	}
	for j := i + 1; j < len(rs); j++ {
		if caseIgnorable(rs[j]) {
			continue
		}
		return !cased(rs[j])
	}
	return true
}

func cased(r rune) bool { return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) }

func caseIgnorable(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk) ||
		r == '\'' || r == '.' || r == ':' || r == '·' || r == '’'
}

// Slugger hands out unique slugs for one document. The zero value is ready.
// It is not safe for concurrent use.
type Slugger struct {
	occurrences map[string]int
}

// Slug returns the unique slug for the next heading, in document order.
func (s *Slugger) Slug(text string) string {
	if s.occurrences == nil {
		s.occurrences = map[string]int{}
	}
	base := Slug(text)
	out := base
	for {
		if _, taken := s.occurrences[out]; !taken {
			break
		}
		s.occurrences[base]++
		out = base + "-" + strconv.Itoa(s.occurrences[base])
	}
	s.occurrences[out] = 0
	return out
}

// Reserve marks an explicit id ({#custom-id}, <a name>, id="...") as taken so a
// later generated slug that equals it gets a suffix. Reserve does not change
// the id and reports false if the id was already taken.
func (s *Slugger) Reserve(id string) bool {
	if s.occurrences == nil {
		s.occurrences = map[string]int{}
	}
	if _, taken := s.occurrences[id]; taken {
		return false
	}
	s.occurrences[id] = 0
	return true
}

// Reset forgets every slug and id, ready for the next document.
func (s *Slugger) Reset() { s.occurrences = nil }
