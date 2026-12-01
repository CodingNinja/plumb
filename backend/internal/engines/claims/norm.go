package claims

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Perspective says who wrote a text, for Norm.
type Perspective int

const (
	// Document is text written in the repository (docs, claims): no pronoun is changed.
	Document Perspective = iota
	// Agent is agent-authored text (refusals, transcripts, proposals, report_session): second-person forms are
	// read from the user's side, so "your binnacle" and the docs' "our binnacle" normalise alike (§10.19).
	Agent
)

// Norm is the shared phrase normaliser of §10.19 (claims.spo@1, refutation.match@1, refusal.premise@1). It is a
// contract: the claims engine stores its output in claims.subject_norm/object_norm, and refutations and refusal
// premises are matched by comparing Norm outputs and the keys made from them. Changing it changes every stored
// pattern_key, so it needs a version bump of the claims engine and of every consumer.
//
// The steps, in order:
//  1. Unicode compatibility folding (the NFKC subset in foldCompat: full-width ASCII, compatibility spaces,
//     ligatures, super/subscript digits, the ellipsis, non-breaking hyphens) and typographic quotes made straight.
//  2. Split into words at white space. A word written in backticks is an identifier.
//  3. Brackets, quotes, asterisks and backticks are trimmed from each word's edges, and . , ; : ! ? from its end.
//  4. A trailing possessive 's (or ' after s) is dropped: "the owner's binnacle" is "the owner binnacle".
//  5. With Perspective Agent: your -> our, yours -> ours, you're -> we're (any case; the result is lower case).
//  6. Identifiers are kept verbatim: a word with a digit, one of _ / . : # @ $ < > =, or an upper-case letter after
//     its first character (camelCase, ALLCAPS such as CAN or S12X). Every other word is lower-cased.
//  7. The articles "a" and "an" are dropped; "the", "this", "our" and every other determiner are kept, so
//     "our binnacle" != "the binnacle" != "this binnacle".
//  8. Plain words are made singular by a small rule set (singular): -ies -> -y, -sses -> -ss, -ches/-shes/-xes/-zes
//     drop -es, a final -s is dropped unless the word ends in -ss, -us or -is or is in the exception list.
//  9. The words are joined by single spaces.
func Norm(text string, p Perspective) string {
	t := foldCompat(text)
	var out []string
	for _, raw := range strings.Fields(t) {
		code := strings.HasPrefix(raw, "`") || strings.HasSuffix(raw, "`")
		w := strings.TrimLeft(raw, "([{\"'`*")
		w = strings.TrimRight(w, ")]}\"'`*.,;:!?")
		if w == "" {
			continue
		}
		w = stripPossessive(w)
		if p == Agent {
			if m, ok := agentPronouns[strings.ToLower(w)]; ok {
				out = append(out, m)
				continue
			}
		}
		if code || isIdentifier(w) {
			out = append(out, w)
			continue
		}
		lw := strings.ToLower(w)
		if lw == "a" || lw == "an" {
			continue
		}
		out = append(out, singular(lw))
	}
	return strings.Join(out, " ")
}

// SubjectKey is the subject_key of a normalised subject (refutations.subject_key, §10.19): lower-case hex sha256.
func SubjectKey(normSubject string) string {
	sum := sha256.Sum256([]byte(normSubject))
	return hex.EncodeToString(sum[:])
}

// PatternKey is the pattern_key of §9.1.1: lower-case hex sha256 of the normalised subject, predicate and object
// joined by U+001F. The arguments must already be normalised (Norm for subject and object, the canonical predicate
// SPO returns); it is "" when any of them is empty.
func PatternKey(normSubject, predicate, normObject string) string {
	if normSubject == "" || predicate == "" || normObject == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normSubject + "\x1f" + predicate + "\x1f" + normObject))
	return hex.EncodeToString(sum[:])
}

var agentPronouns = map[string]string{"your": "our", "yours": "ours", "you're": "we're"}

func stripPossessive(w string) string {
	switch {
	case strings.HasSuffix(w, "'s") && len(w) > 2:
		return w[:len(w)-2]
	case strings.HasSuffix(w, "s'") && len(w) > 2:
		return w[:len(w)-1]
	}
	return w
}

func isIdentifier(w string) bool {
	if strings.ContainsAny(w, "0123456789_/.:#@$<>=") {
		return true
	}
	_, size := utf8.DecodeRuneInString(w)
	for _, r := range w[size:] {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// singularExceptions end in -s and are not plurals (or must not be merged with their stem).
var singularExceptions = map[string]bool{
	"afterwards": true, "alias": true, "always": true, "atlas": true, "bias": true, "canvas": true, "does": true,
	"has": true, "his": true, "its": true, "lens": true, "news": true, "ours": true, "perhaps": true,
	"series": true, "sometimes": true, "species": true, "theirs": true, "this": true, "towards": true, "was": true,
	"whereas": true, "yes": true, "yours": true,
}

func singular(w string) string {
	if len(w) <= 3 || singularExceptions[w] {
		return w
	}
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		return w[:len(w)-3] + "y"
	case strings.HasSuffix(w, "sses"):
		return w[:len(w)-2]
	case strings.HasSuffix(w, "ches"), strings.HasSuffix(w, "shes"), strings.HasSuffix(w, "xes"),
		strings.HasSuffix(w, "zes"):
		return w[:len(w)-2]
	case strings.HasSuffix(w, "ss"), strings.HasSuffix(w, "us"), strings.HasSuffix(w, "is"):
		return w
	case strings.HasSuffix(w, "s"):
		return w[:len(w)-1]
	}
	return w
}

// foldCompat is the subset of NFKC that occurs in prose (golang.org/x/text is not a direct dependency of the
// module; decisions/m5-07-norm-spo.md), plus straight quotes.
func foldCompat(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E: // full-width ASCII
			b.WriteRune(r - 0xFEE0)
		case r == 0x3000 || r == 0x00A0 || (r >= 0x2000 && r <= 0x200A) || r == 0x202F || r == 0x205F:
			b.WriteByte(' ')
		case r == 0x2010 || r == 0x2011:
			b.WriteByte('-')
		case r == 0x2026:
			b.WriteString("...")
		case r == 0x2018 || r == 0x2019 || r == 0x201A || r == 0x201B:
			b.WriteByte('\'')
		case r == 0x201C || r == 0x201D || r == 0x201E || r == 0x201F:
			b.WriteByte('"')
		case r == 0x00B9:
			b.WriteByte('1')
		case r == 0x00B2 || r == 0x00B3:
			b.WriteByte(byte('0' + r - 0x00B0))
		case r == 0x2070 || (r >= 0x2074 && r <= 0x2079):
			b.WriteByte(byte('0' + r - 0x2070))
		case r >= 0x2080 && r <= 0x2089:
			b.WriteByte(byte('0' + r - 0x2080))
		default:
			if lig, ok := ligatures[r]; ok {
				b.WriteString(lig)
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

var ligatures = map[rune]string{0xFB00: "ff", 0xFB01: "fi", 0xFB02: "fl", 0xFB03: "ffi", 0xFB04: "ffl", 0xFB05: "st", 0xFB06: "st"}
