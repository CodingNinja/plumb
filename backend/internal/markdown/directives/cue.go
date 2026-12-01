package directives

import (
	"regexp"
	"strings"
	"unicode"

	"plumb.app/backend/internal/markdown/doc"
)

// word is a run of letters, digits and apostrophes in a text, lowercased.
type word struct {
	start, end int
	lower      string
}

func wordsIn(text string, from, to int) []word {
	var out []word
	start := -1
	flush := func(end int) {
		if start >= 0 {
			out = append(out, word{start, end, strings.ToLower(strings.ReplaceAll(text[start:end], "’", "'"))})
			start = -1
		}
	}
	for i, r := range text[from:to] {
		at := from + i
		if unicode.IsLetter(r) || unicode.IsDigit(r) || (r == '\'' || r == '’') && start >= 0 {
			if start < 0 {
				start = at
			}
			continue
		}
		flush(at)
	}
	flush(to)
	return out
}

// cue is a matched imperative cue: its modality and the byte range of the cue
// words in the block text.
type cue struct {
	modality   doc.Modality
	start, end int
	// leading is true for a cue at the start of the sentence body, where the
	// subject follows the verb; false for an inline cue, where the grammatical
	// subject precedes it.
	leading bool
	// skipVerb: the word after the cue is the verb of the instruction
	// ("never *add* migrations"). For "only" the verb is skipped only if known.
	skipVerb   bool
	skipIfVerb bool
}

type cuePattern struct {
	words      []string
	modality   doc.Modality
	skipVerb   bool
	skipIfVerb bool
}

// leadingCues start a sentence; longest first. "use", "prefer" and "avoid"
// are themselves the verb, so the subject follows them directly.
var leadingCues = []cuePattern{
	{words: []string{"do", "not"}, modality: doc.ModalityMustNot, skipVerb: true},
	{words: []string{"don't"}, modality: doc.ModalityMustNot, skipVerb: true},
	{words: []string{"must", "not"}, modality: doc.ModalityMustNot, skipVerb: true},
	{words: []string{"mustn't"}, modality: doc.ModalityMustNot, skipVerb: true},
	{words: []string{"should", "not"}, modality: doc.ModalityAvoid, skipVerb: true},
	{words: []string{"shouldn't"}, modality: doc.ModalityAvoid, skipVerb: true},
	{words: []string{"never"}, modality: doc.ModalityMustNot, skipVerb: true},
	{words: []string{"always"}, modality: doc.ModalityMust, skipVerb: true},
	{words: []string{"must"}, modality: doc.ModalityMust, skipVerb: true},
	{words: []string{"should"}, modality: doc.ModalityShould, skipVerb: true},
	{words: []string{"prefer"}, modality: doc.ModalityPrefer},
	{words: []string{"avoid"}, modality: doc.ModalityAvoid},
	{words: []string{"use"}, modality: doc.ModalityShould},
	{words: []string{"only"}, modality: doc.ModalityMust, skipIfVerb: true},
}

// inlineCues may appear anywhere in a sentence.
var inlineCues = []cuePattern{
	{words: []string{"must", "not"}, modality: doc.ModalityMustNot},
	{words: []string{"should", "not"}, modality: doc.ModalityAvoid},
	{words: []string{"is", "not", "allowed"}, modality: doc.ModalityMustNot},
	{words: []string{"are", "not", "allowed"}, modality: doc.ModalityMustNot},
	{words: []string{"is", "banned"}, modality: doc.ModalityMustNot},
	{words: []string{"are", "banned"}, modality: doc.ModalityMustNot},
	{words: []string{"is", "forbidden"}, modality: doc.ModalityMustNot},
	{words: []string{"are", "forbidden"}, modality: doc.ModalityMustNot},
	{words: []string{"is", "required"}, modality: doc.ModalityMust},
	{words: []string{"are", "required"}, modality: doc.ModalityMust},
	{words: []string{"must"}, modality: doc.ModalityMust},
	{words: []string{"should"}, modality: doc.ModalityShould},
}

// fillers may precede a leading cue ("Please never ...", "You must ...").
var fillers = map[string]bool{"please": true, "you": true, "we": true, "ok": true, "okay": true}

// leadLen returns how many bytes of a sentence are a "Label:" lead-in or
// fillers that precede a leading cue ("**Rule:** never ..."): the cue is
// looked for after them.
func leadLen(sentence string) int {
	n := 0
	if i := strings.Index(sentence, ": "); i > 0 && i <= 40 && !strings.ContainsAny(sentence[:i], ".!?") {
		rest := sentence[i+2:]
		if _, ok := leadingCueAt(wordsIn(rest, 0, len(rest))); ok {
			n = i + 2
		}
	}
	for {
		ws := wordsIn(sentence, n, len(sentence))
		if len(ws) < 2 || !fillers[ws[0].lower] {
			return n
		}
		n = ws[1].start
	}
}

// leadingCueAt matches a leading cue at the start of ws.
func leadingCueAt(ws []word) (cuePattern, bool) {
	for _, p := range leadingCues {
		if matchWords(ws, 0, p.words) {
			return p, true
		}
	}
	return cuePattern{}, false
}

func matchWords(ws []word, at int, pat []string) bool {
	if at+len(pat) > len(ws) {
		return false
	}
	for i, w := range pat {
		if ws[at+i].lower != w {
			return false
		}
	}
	return true
}

// conditionWords open a condition label: "When converting units:", "Before you commit:".
var conditionWords = map[string]bool{"when": true, "whenever": true, "before": true, "after": true, "if": true, "while": true, "once": true}

// maxConditionLabel bounds a condition label in bytes: a label is a short lead-in, not a sentence.
const maxConditionLabel = 80

// conditionCue matches a sentence led by a condition label and a colon whose body has at least two words: the body
// is the instruction ("When writing under data/: go through the shared writers"), so its first word is the verb.
// The modality is should: the form says what to do, not how strongly.
func conditionCue(text string, sent span) (cue, bool) {
	raw := text[sent.start:sent.end]
	i := strings.Index(raw, ": ")
	if i <= 0 || i > maxConditionLabel || strings.ContainsAny(raw[:i], ".!?") {
		return cue{}, false
	}
	label := wordsIn(raw, 0, i)
	if len(label) == 0 || !conditionWords[label[0].lower] {
		return cue{}, false
	}
	body := wordsIn(text, sent.start+i+2, sent.end)
	if len(body) < 2 {
		return cue{}, false
	}
	return cue{modality: doc.ModalityShould, start: body[0].start, end: body[0].end, leading: true}, true
}

// findCue looks for the cue of the sentence body text[from:to]: a leading cue
// first, then the earliest inline cue.
func findCue(text string, from, to int) (cue, bool) {
	ws := wordsIn(text, from, to)
	if p, ok := leadingCueAt(ws); ok {
		return cue{
			modality: p.modality, start: ws[0].start, end: ws[len(p.words)-1].end, leading: true,
			skipVerb: p.skipVerb, skipIfVerb: p.skipIfVerb,
		}, true
	}
	for i := 1; i < len(ws); i++ {
		for _, p := range inlineCues {
			if matchWords(ws, i, p.words) {
				return cue{modality: p.modality, start: ws[i].start, end: ws[i+len(p.words)-1].end}, true
			}
		}
	}
	return cue{}, false
}

var (
	dateRe = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	// scopeWords turn an absolute into a conditional rule (APP_DESIGN §10.8),
	// plus "except" and the expiry words.
	scopeWords = map[string]bool{
		"in": true, "under": true, "for": true, "when": true, "until": true, "unless": true, "if": true,
		"except": true, "expires": true, "expire": true, "temporary": true, "temporarily": true,
	}
)

// isAbsolute: never/always with no scope words and no expiry.
func isAbsolute(text string) bool {
	if dateRe.MatchString(text) {
		return false
	}
	absolute := false
	for _, w := range wordsIn(text, 0, len(text)) {
		switch {
		case w.lower == "never" || w.lower == "always":
			absolute = true
		case scopeWords[w.lower]:
			return false
		}
	}
	return absolute
}
