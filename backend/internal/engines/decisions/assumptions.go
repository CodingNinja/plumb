package decisions

import (
	"encoding/json/v2"
	"regexp"
	"slices"
	"strings"
)

// Kinds of an Assumption.
const (
	KindAssumption   = "assumption"
	KindOpenQuestion = "open_question"
)

// Assumption is one assumption a decision rests on (or one open question it leaves), with the evidence it was
// checked against when the decision was recorded. Text is plain: no list markers, link syntax or backticks. Points
// are the short sub-points of a list item that ends in a colon, also plain. EvidenceIDs are "<ref>@<hash>" for every
// checkable token the resolver could resolve; the JSON is the decisions.assumptions column. CheckRefs are the
// checkable tokens of the Markdown as written; they are not stored.
type Assumption struct {
	Text        string   `json:"text"`
	Kind        string   `json:"kind,omitempty"`
	Points      []string `json:"points,omitempty"`
	EvidenceIDs []string `json:"evidence_ids"`
	State       string   `json:"state"`
	CheckRefs   []string `json:"-"`
}

var (
	cueRE     = regexp.MustCompile(`(?i)\b(because|since|given|assum\w*|until|as long as)\b`)
	openRE    = regexp.MustCompile(`(?i)\b(not\s+(?:yet\s+)?(?:known|decided|determined|confirmed|settled)|unknown|undecided|unresolved|tbd|tbc|open\s+(?:question|issue)|to\s+be\s+(?:confirmed|decided|determined)|until\s+(?:a|the|we)\s+[\w\s-]{0,30}?(?:test|check|trial)|stays?\s+an?\s+[\w\s-]{0,30}?question)\b`)
	sentSplit = regexp.MustCompile(`[.!?]+\s+`)
	listRE    = regexp.MustCompile(`^(\s*)(?:[-*+]|\d+[.)])\s+(.*)$`)
	linkRE    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	spaceRE   = regexp.MustCompile(`\s+`)
	tickRE    = regexp.MustCompile("`([^`\n]{1,120})`")
	pathRE    = regexp.MustCompile(`(?:[\w.-]+/)+[\w.-]+|[\w-]+\.[a-z]{1,5}\b`)
	verRE     = regexp.MustCompile(`\bv?\d+\.\d+(?:\.\d+)?\b`)
)

// Refs returns the checkable tokens of text in order of appearance, without duplicates: backticked spans, path-like
// words and version numbers.
func Refs(text string) []string {
	type hit struct {
		at  int
		ref string
	}
	var hits []hit
	for _, m := range tickRE.FindAllStringSubmatchIndex(text, -1) {
		hits = append(hits, hit{m[0], strings.TrimSpace(text[m[2]:m[3]])})
	}
	for _, re := range []*regexp.Regexp{pathRE, verRE} {
		for _, m := range re.FindAllStringIndex(text, -1) {
			hits = append(hits, hit{m[0], strings.Trim(text[m[0]:m[1]], ".,;:()")})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return a.at - b.at })
	var out []string
	for _, h := range hits {
		if h.ref != "" && !slices.Contains(out, h.ref) {
			out = append(out, h.ref)
		}
	}
	if len(out) > MaxRefsPerAssumption {
		out = out[:MaxRefsPerAssumption]
	}
	return out
}

// unit is one thing read from the Markdown: a prose sentence, or a list item with its sub-items.
type unit struct {
	head string
	subs []string
}

// units reads text as Markdown: a list item (with its continuation lines) is one unit and takes its sub-items with
// it; prose lines of a paragraph are joined and split into sentences. Everything is still raw Markdown here.
func units(text string) []unit {
	var out []unit
	var para []string
	var topIndent = -1
	flush := func() {
		if len(para) == 0 {
			return
		}
		for _, s := range sentSplit.Split(strings.Join(para, " "), -1) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, unit{head: s})
			}
		}
		para = nil
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.ReplaceAll(line, "\t", "    ")
		if strings.TrimSpace(line) == "" {
			flush()
			topIndent = -1
			continue
		}
		if m := listRE.FindStringSubmatch(line); m != nil {
			flush()
			if indent := len(m[1]); topIndent < 0 || indent <= topIndent {
				topIndent = indent
				out = append(out, unit{head: strings.TrimSpace(m[2])})
			} else {
				u := &out[len(out)-1]
				u.subs = append(u.subs, strings.TrimSpace(m[2]))
			}
			continue
		}
		if topIndent >= 0 && line[0] == ' ' { // a wrapped line of the last item or sub-item
			u := &out[len(out)-1]
			if n := len(u.subs); n > 0 {
				u.subs[n-1] += " " + strings.TrimSpace(line)
			} else {
				u.head += " " + strings.TrimSpace(line)
			}
			continue
		}
		topIndent = -1
		para = append(para, strings.TrimSpace(line))
	}
	flush()
	return out
}

// Plain turns Markdown into the plain sentence a person reads: link syntax becomes its text, backticks and
// emphasis marks go, white space is one space.
func Plain(s string) string {
	s = linkRE.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("`", "", "**", "", "__", "").Replace(s)
	return strings.TrimSpace(spaceRE.ReplaceAllString(s, " "))
}

// extract reads text as Markdown and returns its assumptions (a sentence or item with a cue) and open questions (an
// item that says something is not yet known or decided), unchecked. With questionsOnly, assumptions are skipped.
func extract(text string, questionsOnly bool) []Assumption {
	var out []Assumption
	for _, u := range units(text) {
		colon := len(u.subs) > 0 && strings.HasSuffix(strings.TrimSpace(u.head), ":")
		head := Plain(strings.TrimRight(strings.TrimSpace(u.head), ":"))
		if head == "" {
			continue
		}
		kind := ""
		switch {
		case openRE.MatchString(head):
			kind = KindOpenQuestion
		case !questionsOnly && cueRE.MatchString(head):
			kind = KindAssumption
		default:
			continue
		}
		a := Assumption{Text: head, Kind: kind, State: StateUnknown, EvidenceIDs: []string{}}
		raw := u.head
		if colon {
			for _, s := range u.subs {
				if s = Plain(s); s != "" {
					a.Points = append(a.Points, s)
				}
			}
		}
		for _, s := range u.subs {
			raw += "\n" + s
		}
		a.CheckRefs = Refs(raw)
		out = append(out, a)
		if len(out) == MaxAssumptions {
			break
		}
	}
	return out
}

// check resolves a's checkable tokens: the state is holds when every one resolved, unknown otherwise (and when
// there is none). A changed state only ever arises from Recheck, later.
func (a *Assumption) check(resolve func(ref string) (hash string, ok bool)) {
	resolved := 0
	for _, r := range a.CheckRefs {
		if resolve == nil {
			continue
		}
		if h, ok := resolve(r); ok {
			a.EvidenceIDs = append(a.EvidenceIDs, r+"@"+h)
			resolved++
		}
	}
	if len(a.CheckRefs) > 0 && resolved == len(a.CheckRefs) {
		a.State = StateHolds
	}
}

// Check resolves the checkable tokens of as in place; see ForRecord. resolve may be nil.
func Check(as []Assumption, resolve func(ref string) (hash string, ok bool)) {
	for i := range as {
		as[i].check(resolve)
	}
}

// Assumptions extracts the assumptions and open questions of a decision's context read as Markdown: a list item is
// one unit (and an item ending in a colon keeps its sub-items as Points); in prose, every sentence with a cue
// (because, since, given, assum*, until, as long as) is an assumption; any unit that says something is not yet
// known or decided is an open question. resolve returns the hash of a checkable token's evidence now (a file's
// content oid, say) and whether there is one; it may be nil.
func Assumptions(text string, resolve func(ref string) (hash string, ok bool)) []Assumption {
	as := extract(text, false)
	Check(as, resolve)
	return as
}

// ForRecord is Assumptions for a whole record: the context and rationale, plus the open questions of the
// consequences. The same open question in both is kept once (the first). The result is unchecked: call Check.
func ForRecord(context, rationale, consequences string) []Assumption {
	as := extract(context+"\n\n"+rationale, false)
	for _, q := range extract(consequences, true) {
		if q.Kind == KindOpenQuestion && !hasSameQuestion(as, q) {
			as = append(as, q)
		}
	}
	if len(as) > MaxAssumptions {
		as = as[:MaxAssumptions]
	}
	return as
}

// hasSameQuestion reports whether as already holds an open question that says the same thing as q: most of the
// shorter one's words are in the other.
func hasSameQuestion(as []Assumption, q Assumption) bool {
	qt := Tokens(q.Text)
	for _, a := range as {
		if a.Kind != KindOpenQuestion {
			continue
		}
		at := Tokens(a.Text)
		short, long := qt, at
		if len(short) > len(long) {
			short, long = long, short
		}
		if len(short) == 0 {
			continue
		}
		n := 0
		for _, w := range short {
			if slices.Contains(long, w) {
				n++
			}
		}
		if float64(n)/float64(len(short)) >= 0.6 {
			return true
		}
	}
	return false
}

// Marshal returns the decisions.assumptions JSON of as; "" when there are none.
func Marshal(as []Assumption) (string, error) {
	if len(as) == 0 {
		return "", nil
	}
	b, err := json.Marshal(as)
	return string(b), err
}

// Parse reads the decisions.assumptions JSON; "" gives none.
func Parse(s string) ([]Assumption, error) {
	if s == "" {
		return nil, nil
	}
	var as []Assumption
	err := json.Unmarshal([]byte(s), &as)
	return as, err
}

// SplitEvidence splits an evidence id "<ref>@<hash>" at its last @.
func SplitEvidence(id string) (ref, hash string) {
	i := strings.LastIndexByte(id, '@')
	if i < 0 {
		return id, ""
	}
	return id[:i], id[i+1:]
}

// Recheck re-checks one assumption against the evidence as it is now: current returns the hash of a token's
// evidence now. The state is changed when any recorded evidence now has another hash or is gone, holds when all of
// it matches, and unknown when the assumption has no evidence. Changed lists the refs whose evidence changed, in
// order.
func Recheck(a Assumption, current func(ref string) (hash string, ok bool)) (state string, changed []string) {
	if len(a.EvidenceIDs) == 0 {
		return StateUnknown, nil
	}
	for _, id := range a.EvidenceIDs {
		ref, want := SplitEvidence(id)
		if got, ok := current(ref); !ok || got != want {
			changed = append(changed, ref)
		}
	}
	if len(changed) > 0 {
		return StateChanged, changed
	}
	return StateHolds, nil
}
