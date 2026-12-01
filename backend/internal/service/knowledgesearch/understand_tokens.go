package knowledgesearch

import (
	"strings"
	"unicode"
)

// Reading a question (decisions/pp-09-readback.md): longest phrase first, at each word, against the repository's
// system names and a small fixed vocabulary. Order is free; words nothing claims stay as leftover text. Small
// words (about, the, for, ...) are dropped only when they sit next to a recognised word.

type lexKind int

const (
	lexNone lexKind = iota
	lexKindWord
	lexState
	lexQuestion
)

type lexEntry struct {
	kind  lexKind
	k     uKind  // for lexKindWord
	value string // the state word, or the question
}

// maxLexWords is the longest phrase of the fixed vocabulary.
const maxLexWords = 3

var lexicon = func() map[string]lexEntry {
	m := map[string]lexEntry{}
	kinds := map[uKind][]string{
		uIdeas:     {"idea", "ideas"},
		uDecisions: {"decision", "decisions", "decide", "decided"},
		uFindings:  {"finding", "findings", "issue", "issues"},
		uDocs:      {"doc", "docs", "document", "documents", "documentation"},
	}
	for k, ws := range kinds {
		for _, w := range ws {
			m[w] = lexEntry{kind: lexKindWord, k: k}
		}
	}
	states := map[string][]string{
		"open":        {"open", "unresolved"},
		"parked":      {"parked", "deferred", "postponed", "on hold"},
		"accepted":    {"accepted", "approved"},
		"rejected":    {"rejected", "declined"},
		"dropped":     {"dropped", "abandoned", "given up"},
		"implemented": {"implemented", "built", "shipped"},
		"superseded":  {"superseded", "replaced"},
		"reverted":    {"reverted"},
		"stale":       {"stale", "outdated", "out of date"},
	}
	for state, ws := range states {
		for _, w := range ws {
			m[w] = lexEntry{kind: lexState, value: state}
		}
	}
	m["why"] = lexEntry{kind: lexQuestion, value: "why"}
	return m
}()

// fillers are small words a person types around the words that matter.
var fillers = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the of to for in on at about with from by and or is are was were be do does did
		we our us i my me you your what whats which who show list find get give tell any all there that it its should would
		could can have has had choose chose pick picked use used using go went`) {
		m[w] = true
	}
	return m
}()

type word struct {
	text       string // lower case
	start, end int    // code points of the query: [start, end)
}

func splitWords(rs []rune) []word {
	var out []word
	for i := 0; i < len(rs); {
		if !isWordRune(rs[i]) {
			i++
			continue
		}
		j := i
		for j < len(rs) && isWordRune(rs[j]) {
			j++
		}
		out = append(out, word{text: strings.ToLower(string(rs[i:j])), start: i, end: j})
		i = j
	}
	return out
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// utoken is one recognised part of a question.
type utoken struct {
	kind        string // kind, system, state or question: the wire's token kind
	value       string
	label       string
	words       string
	start, end  int
	settled     bool
	k           uKind // kind tokens
	sysIdx      int   // system tokens: the item index
	first, last int   // the recognised words, as indexes into the query's words
}

// reading is what a question was read as.
type reading struct {
	tokens     []utoken
	leftover   []string // the words nothing claimed, as typed
	subject    []string // leftover without small words, lower case
	understood bool
	why        bool
}

func readQuestion(q string, vc *vocab, plain map[string]bool) reading {
	rs := []rune(q)
	ws := splitWords(rs)
	n := len(ws)
	owner := make([]int, n)     // token index of a recognised or absorbed word; -1 otherwise
	absorbed := make([]bool, n) // a small word that went with a token
	for i := range owner {
		owner[i] = -1
	}
	var toks []utoken
	seen := map[string]bool{}
	for i := 0; i < n; {
		found := false
		for l := min(max(vc.maxWords, maxLexWords), n-i); l >= 1 && !found; l-- {
			parts := make([]string, l)
			for j := range l {
				parts[j] = ws[i+j].text
			}
			ph := strings.Join(parts, " ")
			if plain[ph] {
				continue
			}
			lex := lexicon[ph]
			sys, hasSys := vc.sys[ph]
			hasSys = hasSys && !sys.ambiguous
			var t utoken
			switch {
			case hasSys && sys.strong:
				t = vc.systemToken(sys.idx)
			case lex.kind != lexNone:
				t = lex.token()
			case hasSys:
				t = vc.systemToken(sys.idx)
			default:
				continue
			}
			id := t.kind + "\x00" + t.value
			if seen[id] {
				continue
			}
			seen[id] = true
			t.first, t.last = i, i+l-1
			t.start, t.end = ws[i].start, ws[i+l-1].end
			for j := range l {
				owner[i+j] = len(toks)
			}
			toks = append(toks, t)
			i += l
			found = true
		}
		if !found {
			i++
		}
	}
	// Small words next to a recognised word go with it: those before it, else those after it.
	for i := 0; i < n; {
		if owner[i] >= 0 || !fillers[ws[i].text] {
			i++
			continue
		}
		j := i
		for j < n && owner[j] < 0 && fillers[ws[j].text] {
			j++
		}
		switch {
		case j < n && owner[j] >= 0:
			t := &toks[owner[j]]
			t.start = min(t.start, ws[i].start)
			markAbsorbed(owner, absorbed, i, j, owner[j])
		case i > 0 && owner[i-1] >= 0 && ws[j-1].end < len(rs):
			t := &toks[owner[i-1]]
			t.end = max(t.end, ws[j-1].end)
			markAbsorbed(owner, absorbed, i, j, owner[i-1])
		}
		i = j
	}
	r := reading{}
	for i := range ws {
		if owner[i] >= 0 {
			continue
		}
		r.leftover = append(r.leftover, string(rs[ws[i].start:ws[i].end]))
		if !fillers[ws[i].text] {
			r.subject = append(r.subject, ws[i].text)
		}
	}
	for i := range toks {
		t := &toks[i]
		t.words = recognisedWords(rs, ws, owner, absorbed, i)
		t.settled = t.end < len(rs)
		if t.kind == "question" && t.value == "why" {
			r.why = true
		}
	}
	r.tokens = toks
	for i := range toks {
		t := &toks[i]
		switch {
		case t.kind == "kind":
			r.understood = true
		case t.kind == "state" && t.value == "stale":
			r.understood = true
		}
	}
	if r.why {
		r.understood = len(r.subject) > 0
	}
	return r
}

// markAbsorbed gives the words [from, to) to token t, so they are neither leftover nor recognised on their own.
func markAbsorbed(owner []int, absorbed []bool, from, to, t int) {
	for i := from; i < to; i++ {
		owner[i], absorbed[i] = t, true
	}
}

// recognisedWords is the text of the token's own words (not the small words absorbed with it), as typed.
func recognisedWords(rs []rune, ws []word, owner []int, absorbed []bool, t int) string {
	var parts []string
	for i := range ws {
		if owner[i] == t && !absorbed[i] {
			parts = append(parts, string(rs[ws[i].start:ws[i].end]))
		}
	}
	return strings.Join(parts, " ")
}

func (e lexEntry) token() utoken {
	switch e.kind {
	case lexKindWord:
		return utoken{kind: "kind", value: e.k.value(), label: e.k.label(), k: e.k}
	case lexState:
		return utoken{kind: "state", value: e.value, label: strings.ToUpper(e.value[:1]) + e.value[1:]}
	}
	return utoken{kind: "question", value: e.value, label: "Why"}
}
