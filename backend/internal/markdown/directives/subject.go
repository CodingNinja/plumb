package directives

import (
	"slices"
	"strings"
)

// maxSubjectWords caps a subject phrase.
const maxSubjectWords = 6

// stopWords end a noun phrase: prepositions, conjunctions, subordinators and
// relative words.
var stopWords = setOf(`in on at for to from with without by under over into onto of about as via per
	and or but nor so yet than that which who whom whose where when while if unless until because since
	instead rather after before during between through against within outside except not is are was were be
	been being must should will would can could may might do does did has have had it its`)

var articles = setOf(`a an the`)

// adverbs may stand between a cue and its verb ("never ever edit ...").
var adverbs = setOf(`ever just really simply directly manually also still`)

// verbs are the instruction verbs skipped after "only"; after the other
// leading cues one word is always skipped.
var verbs = setOf(`use add commit run write edit create delete modify install import call push touch change remove
	skip mock rely put make ask keep check follow store log send update`)

// tryVerbs take an infinitive: the instruction verb follows "to".
var tryVerbs = setOf(`try attempt`)

// particles after a verb that belong to it ("never try to edit").
var particles = setOf(`to`)

func setOf(words string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(words) {
		m[w] = true
	}
	return m
}

// subjectOf returns the normalised subject of the cue's sentence: the noun
// phrase after the cue verb (leading cue) or before the cue (inline cue),
// lowercased, articles dropped, up to the first preposition, conjunction or
// punctuation. "" if there is none.
func subjectOf(text string, from, to int, c cue) string {
	if c.leading {
		toks := strings.Fields(text[c.end:to])
		toks = skipVerbTokens(toks, c)
		return nounPhrase(toks)
	}
	before := nounPhraseBefore(strings.Fields(text[from:c.start]))
	if before != "" {
		return before
	}
	return nounPhrase(strings.Fields(text[c.end:to]))
}

// skipVerbTokens drops adverbs and the instruction verb after a leading cue.
func skipVerbTokens(toks []string, c cue) []string {
	for len(toks) > 0 && adverbs[clean(toks[0])] {
		toks = toks[1:]
	}
	if len(toks) == 0 {
		return toks
	}
	if !c.skipVerb && (!c.skipIfVerb || !verbs[clean(toks[0])]) {
		return toks
	}
	// "never try to edit x": the verb is the one after the particle.
	wrapper := tryVerbs[clean(toks[0])]
	toks = toks[1:]
	if wrapper {
		for len(toks) > 0 && particles[clean(toks[0])] {
			toks = toks[1:]
		}
		if len(toks) > 0 {
			toks = toks[1:]
		}
	}
	return toks
}

// clean lowercases a token and trims quotes, emphasis and punctuation.
func clean(tok string) string {
	return strings.ToLower(strings.Trim(tok, "\"'“”‘’*_`[]().,;:!?"))
}

func isDash(tok string) bool { return tok == "-" || tok == "—" || tok == "–" || tok == "--" }

// nounPhrase reads tokens forward until a stop word, a dash, punctuation or
// an opening parenthesis.
func nounPhrase(toks []string) string {
	var out []string
	for _, tok := range toks {
		if isDash(tok) || strings.HasPrefix(tok, "(") {
			break
		}
		w := clean(tok)
		if stopWords[w] {
			break
		}
		if w != "" && !articles[w] {
			out = append(out, w)
		}
		if len(out) == maxSubjectWords || strings.ContainsAny(tok[len(tok)-1:], ",;:)") {
			break
		}
	}
	return strings.Join(out, " ")
}

// nounPhraseBefore reads tokens backward from the end of toks.
func nounPhraseBefore(toks []string) string {
	var rev []string
	for _, tok := range slices.Backward(toks) {
		if isDash(tok) || strings.ContainsAny(tok[len(tok)-1:], ",;:(") {
			break
		}
		w := clean(tok)
		if stopWords[w] {
			break
		}
		if w != "" && !articles[w] {
			rev = append(rev, w)
		}
		if len(rev) == maxSubjectWords || strings.HasPrefix(tok, "(") {
			break
		}
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return strings.Join(rev, " ")
}
