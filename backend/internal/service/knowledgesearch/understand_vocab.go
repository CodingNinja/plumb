package knowledgesearch

import (
	"cmp"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"plumb.app/backend/internal/store"
)

// The vocabulary of knowledge.understand (decisions/pp-09-readback.md): the words of this repository (its systems,
// their folders, the states and titles of its ideas and decisions) laid out once per snapshot view, so reading a
// question is a handful of map lookups and never a scan of a list. It is rebuilt with the view, that is after every
// index run.

// uKind is what a question asks about.
type uKind int

const (
	uIdeas uKind = iota
	uDecisions
	uFindings
	uDocs
)

func (k uKind) value() string { return [...]string{"ideas", "decisions", "findings", "docs"}[k] }
func (k uKind) label() string { return [...]string{"Ideas", "Decisions", "Findings", "Documents"}[k] }

// stored says whether ideas and decisions of this kind are rows of the vocabulary (findings and documents are
// counted by the lists package instead).
func (k uKind) stored() bool { return k == uIdeas || k == uDecisions }

// itemInfo is what knowledge.understand reads of an item: compact, one line each, cut short.
type itemInfo struct {
	status       string
	system       string // the subsystem's key
	statement    string
	question     string
	rationale    string
	whyNot       string
	revisit      string
	source       string
	decided      time.Time
	basis        string
	supersededBy string
	changed      int                    // assumptions whose state is changed
	sys          *store.SubsystemRecord // systems only
}

const (
	statementCut = 240
	rationaleCut = 280
	subjectCut   = 200
)

func decisionInfo(d *store.DecisionRecord) itemInfo {
	in := itemInfo{
		status: string(d.Status), system: d.Subsystem, statement: cut(oneLine(d.Decision), statementCut),
		question: cut(oneLine(d.Question), subjectCut), rationale: cut(oneLine(d.Rationale), rationaleCut),
		source: d.SourcePath, decided: d.DecidedAt, basis: string(d.Basis), supersededBy: d.SupersededBy,
	}
	if d.Assumptions != "" {
		var as []struct {
			State string `json:"state"`
		}
		if json.Unmarshal([]byte(d.Assumptions), &as) == nil {
			for _, a := range as {
				if a.State == "changed" {
					in.changed++
				}
			}
		}
	}
	return in
}

func ideaInfo(i *store.IdeaRecord) itemInfo {
	return itemInfo{
		status: string(i.Status), system: i.Subsystem, statement: cut(oneLine(i.Summary), statementCut),
		rationale: cut(oneLine(i.WhyNot), rationaleCut), revisit: cut(oneLine(i.RevisitWhen), subjectCut),
		basis: string(i.Basis), supersededBy: "", question: cut(oneLine(i.Reasoning), subjectCut),
	}
}

func systemInfo(s *store.SubsystemRecord) itemInfo {
	c := *s
	return itemInfo{sys: &c}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}

// stateOf is the state word of an idea's or decision's stored status; "" when the status has no word.
func stateOf(k uKind, status string) string {
	if k == uIdeas {
		switch status {
		case "proposed", "exploring", "open_question":
			return "open"
		case "deferred":
			return "parked"
		case "rejected":
			return "rejected"
		case "abandoned":
			return "dropped"
		case "implemented":
			return "implemented"
		}
		return ""
	}
	switch status {
	case "proposed":
		return "open"
	case "accepted", "rejected", "superseded", "reverted":
		return status
	case "deferred":
		return "parked"
	}
	return ""
}

// stateOrder is the order states are read back in.
var stateOrder = []string{"open", "accepted", "implemented", "parked", "superseded", "reverted", "rejected", "dropped"}

type sysRef struct {
	idx       int // item index of the system
	strong    bool
	ambiguous bool
}

// vocab is the indexed vocabulary of one snapshot view.
type vocab struct {
	items    []item
	sys      map[string]sysRef // normalised phrase -> the system it names
	maxWords int               // words of the longest system phrase
	sysTitle map[string]string // system key -> title
	byKey    [2]map[string]int // item key -> item index, per stored kind
	pos      []int             // item index -> its place in its list's display order
	lists    [2][]int          // item indexes in display order
	bySys    [2]map[string][]int
	byState  [2]map[string][]int
	bySysSt  [2]map[string][]int
	counts   [2]map[string]map[string]int // system key ("" = every system) -> state -> count
	totals   [2]map[string]int            // system key ("" = every system) -> count
	subj     names                        // titles, questions and statements of ideas and decisions; owner = item index
}

func ki(k uKind) int { return int(k) }

func (v *view) vocabulary() *vocab {
	v.vocabOnce.Do(func() { v.vocab = buildVocab(v.items) })
	return v.vocab
}

func buildVocab(items []item) *vocab {
	vc := &vocab{items: items, sys: map[string]sysRef{}, sysTitle: map[string]string{}, pos: make([]int, len(items)), maxWords: 1}
	for k := range vc.byKey {
		vc.byKey[k], vc.bySys[k], vc.byState[k], vc.bySysSt[k] = map[string]int{}, map[string][]int{}, map[string][]int{}, map[string][]int{}
		vc.counts[k], vc.totals[k] = map[string]map[string]int{}, map[string]int{}
	}
	wordSystems := map[string]map[int]bool{} // title word -> the systems that use it
	for i := range items {
		it := &items[i]
		if it.kind != nkSystem {
			continue
		}
		vc.sysTitle[it.key] = it.title
		vc.addSystem(i, it, wordSystems)
	}
	for w, owners := range wordSystems {
		if len(owners) != 1 || len([]rune(w)) < 4 || lexicon[w].kind != lexNone || fillers[w] {
			continue
		}
		for idx := range owners {
			vc.addPhrase(w, sysRef{idx: idx})
		}
	}

	var ideas, decisions []int
	for i := range items {
		switch items[i].kind {
		case nkIdea:
			ideas = append(ideas, i)
		case nkDecision:
			decisions = append(decisions, i)
		}
	}
	slices.SortStableFunc(ideas, func(a, b int) int {
		return cmp.Or(
			cmp.Compare(stateRank(items[a].info.status), stateRank(items[b].info.status)),
			strings.Compare(strings.ToLower(items[a].title), strings.ToLower(items[b].title)))
	})
	slices.SortStableFunc(decisions, func(a, b int) int {
		da, db := items[a].info.decided, items[b].info.decided
		if !da.Equal(db) {
			if da.After(db) {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(items[a].title), strings.ToLower(items[b].title))
	})
	vc.lists[ki(uIdeas)], vc.lists[ki(uDecisions)] = ideas, decisions
	for _, k := range []uKind{uIdeas, uDecisions} {
		for p, i := range vc.lists[ki(k)] {
			it := &items[i]
			vc.pos[i] = p
			vc.byKey[ki(k)][it.key] = i
			st, sy := stateOf(k, it.info.status), it.info.system
			vc.totals[ki(k)][""]++
			vc.bump(k, "", st)
			if sy != "" {
				vc.totals[ki(k)][sy]++
				vc.bump(k, sy, st)
				vc.bySys[ki(k)][sy] = append(vc.bySys[ki(k)][sy], i)
			}
			if st != "" {
				vc.byState[ki(k)][st] = append(vc.byState[ki(k)][st], i)
				if sy != "" {
					vc.bySysSt[ki(k)][sy+"\x00"+st] = append(vc.bySysSt[ki(k)][sy+"\x00"+st], i)
				}
			}
			// What "why" and a subject find an item by: its title first, then the question, then the statement.
			vc.subj.add(it.kind, it.title, uint32(i), 0, 0)
			vc.subj.add(it.kind, it.info.question, uint32(i), 1, 0)
			vc.subj.add(it.kind, it.info.statement, uint32(i), 2, 0)
		}
	}
	return vc
}

// stateRank puts open ideas first, then the rest in stateOrder, then those with no state word.
func stateRank(ideaStatus string) int {
	i := slices.Index(stateOrder, stateOf(uIdeas, ideaStatus))
	if i < 0 {
		return len(stateOrder)
	}
	return i
}

func (vc *vocab) bump(k uKind, sys, state string) {
	m := vc.counts[ki(k)][sys]
	if m == nil {
		m = map[string]int{}
		vc.counts[ki(k)][sys] = m
	}
	if state != "" {
		m[state]++
	}
}

// addSystem names a system by its title, its key, the last folder of each root and, when no other system uses it,
// any one word of its title.
func (vc *vocab) addSystem(i int, it *item, words map[string]map[int]bool) {
	vc.addPhrase(strings.Join(normWords(it.title), " "), sysRef{idx: i, strong: true})
	vc.addPhrase(strings.Join(normWords(it.key), " "), sysRef{idx: i, strong: true})
	if it.info.sys != nil {
		for _, root := range it.info.sys.RootPaths {
			if root != "" && root != "." {
				vc.addPhrase(strings.Join(normWords(path.Base(root)), " "), sysRef{idx: i})
			}
		}
	}
	for _, w := range normWords(it.title) {
		if words[w] == nil {
			words[w] = map[int]bool{}
		}
		words[w][i] = true
	}
}

func (vc *vocab) addPhrase(p string, ref sysRef) {
	if p == "" || len([]rune(p)) < 2 {
		return
	}
	if old, ok := vc.sys[p]; ok {
		switch {
		case old.idx == ref.idx:
			old.strong = old.strong || ref.strong
			vc.sys[p] = old
		case old.strong == ref.strong:
			old.ambiguous = true
			vc.sys[p] = old
		case ref.strong:
			vc.sys[p] = ref
		}
		return
	}
	vc.sys[p] = ref
	vc.maxWords = max(vc.maxWords, strings.Count(p, " ")+1)
}

// normWords lower-cases s and splits it into its letter and digit runs.
func normWords(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			cur = append(cur, unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return out
}

func (vc *vocab) systemToken(idx int) utoken {
	return utoken{kind: "system", value: vc.items[idx].key, label: vc.items[idx].title, sysIdx: idx}
}
