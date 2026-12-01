package knowledgesearch

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/service/knowledgesearch/fuzzy"
	"plumb.app/backend/internal/service/lists"
)

const (
	understandRows   = 8
	subjectHits      = 100 // names read for the words of a question
	subjectTypoBelow = 3
)

// understandOp serves knowledge.understand (decisions/pp-09-readback.md): it reads a typed question against the
// snapshot's vocabulary and answers from stored fields. Nothing is scanned per call but the name index of ideas and
// decisions, and only when the question has words of its own to look for.
func understandOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeUnderstandParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if !strings.ContainsFunc(p.Query, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
		return nil, fmt.Errorf("%w: query needs at least one word", gen.ErrInvalidParams)
	}
	limit := int(p.Limit)
	if limit == 0 {
		limit = understandRows
	}
	t, err := knowledge.Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	v, err := viewOf(ctx, &t)
	if err != nil {
		return nil, err
	}
	plain := map[string]bool{}
	for _, w := range p.PlainWords {
		plain[strings.Join(normWords(w), " ")] = true
	}
	vc := v.vocabulary()
	rd := readQuestion(p.Query, vc, plain)
	res := &gen.KnowledgeUnderstandResult{
		Index: knowledge.Envelope(&t), Trust: gen.TrustNotice, Tokens: []gen.KnowledgeUnderstandToken{},
		Breakdown: []gen.KnowledgeUnderstandCount{}, Rows: []gen.KnowledgeUnderstandRow{}, Partial: v.capped,
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	if !rd.understood {
		return res, nil
	}
	a := plan(&rd, vc)
	res.Understood = true
	res.Operator = a.operator()
	for i := range rd.tokens {
		res.Tokens = append(res.Tokens, rd.tokens[i].wire())
	}
	res.Leftover = knowledge.Clean(strings.Join(rd.leftover, " "))
	if a.kinds[0].stored() {
		a.answerStored(vc, limit, res)
	} else {
		a.answerFacts(ctx, call, &t, vc, res)
	}
	res.ReadBack = knowledge.Clean(a.readBack(vc, res))
	return res, nil
}

func (t *utoken) wire() gen.KnowledgeUnderstandToken {
	kind := map[string]gen.KnowledgeUnderstandTokenKind{
		"kind": gen.KnowledgeUnderstandTokenKindKind, "system": gen.KnowledgeUnderstandTokenKindSystem,
		"state": gen.KnowledgeUnderstandTokenKindState, "question": gen.KnowledgeUnderstandTokenKindQuestion,
	}[t.kind]
	return gen.KnowledgeUnderstandToken{
		Kind: kind, Value: knowledge.Clean(t.value), Label: knowledge.Clean(t.label), Words: knowledge.Clean(t.words),
		Start: int64(t.start), End: int64(t.end), Settled: t.settled,
	}
}

// asked is what a reading asks for.
type asked struct {
	rd      *reading
	kinds   []uKind
	systems []int    // item indexes
	states  []string // state words
	subject string   // the words to look for, "" for none
}

func plan(rd *reading, vc *vocab) *asked {
	a := &asked{rd: rd, subject: strings.Join(rd.subject, " ")}
	for i := range rd.tokens {
		t := &rd.tokens[i]
		switch t.kind {
		case "kind":
			if !slices.Contains(a.kinds, t.k) {
				a.kinds = append(a.kinds, t.k)
			}
		case "system":
			a.systems = append(a.systems, t.sysIdx)
		case "state":
			a.states = append(a.states, t.value)
		}
	}
	switch {
	case len(a.kinds) == 0 && rd.why:
		a.kinds = []uKind{uDecisions}
	case len(a.kinds) == 0:
		a.kinds = []uKind{uDocs}
	}
	if !a.kinds[0].stored() {
		a.kinds = a.kinds[:1]
	} else {
		a.kinds = slices.DeleteFunc(a.kinds, func(k uKind) bool { return !k.stored() })
	}
	if a.rd.why {
		a.kinds = []uKind{uDecisions}
	}
	return a
}

func (a *asked) operator() gen.KnowledgeUnderstandOperator {
	switch {
	case a.rd.why:
		return gen.KnowledgeUnderstandOperatorWhy
	case a.subject != "":
		return gen.KnowledgeUnderstandOperatorFind
	}
	return gen.KnowledgeUnderstandOperatorList
}

func (a *asked) systemKeys(vc *vocab) []string {
	out := make([]string, 0, len(a.systems))
	for _, i := range a.systems {
		out = append(out, vc.items[i].key)
	}
	return out
}

// answerStored fills the result for ideas and decisions: counts from the indexed tallies, rows from the indexed
// lists, or from the name index when the question has words to look for.
func (a *asked) answerStored(vc *vocab, limit int, res *gen.KnowledgeUnderstandResult) {
	sys := a.systemKeys(vc)
	scopes := sys
	if len(scopes) == 0 {
		scopes = []string{""}
	}
	for _, k := range a.kinds {
		for _, s := range scopes {
			res.Of += int64(vc.totals[ki(k)][s])
		}
	}
	var rows []int
	if fq := fuzzy.Parse(a.subject); a.subject != "" && !fq.Empty() {
		rows = a.look(vc, fq, sys)
		res.Matched = int64(len(rows))
	} else {
		for _, k := range a.kinds {
			for _, s := range scopes {
				if len(a.states) == 0 {
					res.Matched += int64(vc.totals[ki(k)][s])
					continue
				}
				for _, st := range a.states {
					res.Matched += int64(vc.counts[ki(k)][s][st])
				}
			}
		}
		rows = a.gather(vc, sys, limit)
		if len(a.kinds) == 1 && len(a.states) == 0 {
			for _, st := range stateOrder {
				n := 0
				for _, s := range scopes {
					n += vc.counts[ki(a.kinds[0])][s][st]
				}
				if n > 0 {
					res.Breakdown = append(res.Breakdown, gen.KnowledgeUnderstandCount{State: st, Count: int64(n)})
				}
			}
		}
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	for _, i := range rows {
		res.Rows = append(res.Rows, vc.row(i))
	}
	if len(rows) > 0 {
		res.Answer = vc.answer(rows[0])
	}
	if a.rd.why && (res.Answer == nil || res.Answer.Rationale == "") {
		res.NoReasonFor = knowledge.Clean(a.subject)
	}
}

// gather lists the first `limit` items of the question's kinds, systems and states, in display order, from the
// indexed buckets (no scan).
func (a *asked) gather(vc *vocab, sys []string, limit int) []int {
	type rank struct{ k, pos, idx int }
	var all []rank
	for kn, k := range a.kinds {
		var lists [][]int
		switch {
		case len(sys) > 0 && len(a.states) > 0:
			for _, s := range sys {
				for _, st := range a.states {
					lists = append(lists, vc.bySysSt[ki(k)][s+"\x00"+st])
				}
			}
		case len(sys) > 0:
			for _, s := range sys {
				lists = append(lists, vc.bySys[ki(k)][s])
			}
		case len(a.states) > 0:
			for _, st := range a.states {
				lists = append(lists, vc.byState[ki(k)][st])
			}
		default:
			lists = [][]int{vc.lists[ki(k)]}
		}
		for _, l := range lists {
			for _, i := range l[:min(len(l), limit)] {
				all = append(all, rank{kn, vc.pos[i], i})
			}
		}
	}
	slices.SortFunc(all, func(x, y rank) int {
		if x.k != y.k {
			return x.k - y.k
		}
		return x.pos - y.pos
	})
	out := make([]int, 0, min(limit, len(all)))
	for _, r := range all {
		if len(out) == limit {
			break
		}
		out = append(out, r.idx)
	}
	return out
}

// look finds the ideas and decisions whose title (or, when it matches at word starts, question or statement)
// matches the words, inside the chosen systems and states, best first.
func (a *asked) look(vc *vocab, fq *fuzzy.Query, sys []string) []int {
	kinds := map[nameKind]bool{}
	for _, k := range a.kinds {
		kinds[map[uKind]nameKind{uIdeas: nkIdea, uDecisions: nkDecision}[k]] = true
	}
	visible := func(owner uint32) bool {
		it := &vc.items[owner]
		if len(sys) > 0 && !slices.Contains(sys, it.info.system) {
			return false
		}
		if len(a.states) > 0 {
			k := uIdeas
			if it.kind == nkDecision {
				k = uDecisions
			}
			return slices.Contains(a.states, stateOf(k, it.info.status))
		}
		return true
	}
	var hits []nameHit
	for _, typos := range []bool{false, true} {
		if typos && (len(hits) >= subjectTypoBelow || !longWord(fq)) {
			break
		}
		hits = scan(fq, &vc.subj, scanFilter{kinds: kinds, visible: visible}, subjectHits, typos)
	}
	best := map[uint32]int{}
	for i := range hits {
		h := &hits[i]
		if h.ord > 0 && !h.strong {
			continue // a loose match in a long sentence says little
		}
		adj := h.rank - 8*h.ord
		if old, ok := best[h.owner]; !ok || adj > old {
			best[h.owner] = adj
		}
	}
	owners := make([]uint32, 0, len(best))
	for o := range best {
		owners = append(owners, o)
	}
	slices.SortFunc(owners, func(x, y uint32) int {
		if best[x] != best[y] {
			return best[y] - best[x]
		}
		return vc.pos[x] - vc.pos[y]
	})
	out := make([]int, len(owners))
	for i, o := range owners {
		out[i] = int(o)
	}
	return out
}

func (vc *vocab) row(i int) gen.KnowledgeUnderstandRow {
	it := &vc.items[i]
	kind := gen.KnowledgeResultKindIdea
	if it.kind == nkDecision {
		kind = gen.KnowledgeResultKindDecision
	}
	return gen.KnowledgeUnderstandRow{
		Kind: kind, ID: it.key, Title: knowledge.Clean(it.title), Status: it.info.status,
		System: knowledge.Clean(vc.sysTitle[it.info.system]),
	}
}

// answer is the item's stored fields, one line each.
func (vc *vocab) answer(i int) *gen.KnowledgeUnderstandAnswer {
	it := &vc.items[i]
	r := vc.row(i)
	a := &gen.KnowledgeUnderstandAnswer{
		Kind: r.Kind, ID: r.ID, Title: r.Title, Status: it.info.status, SourcePath: knowledge.Clean(it.info.source),
		Statement: knowledge.Clean(cmpStatement(it)), Rationale: knowledge.Clean(it.info.rationale),
		RevisitWhen: knowledge.Clean(it.info.revisit), DecidedAt: it.info.decided.UTC(),
	}
	if it.info.basis != "" {
		a.Basis = gen.Basis(it.info.basis)
	}
	if it.kind != nkDecision {
		return a
	}
	a.Holds = holds(&it.info)
	if it.info.supersededBy != "" {
		a.ReplacedByID = it.info.supersededBy
		if j, ok := vc.byKey[ki(uDecisions)][it.info.supersededBy]; ok {
			a.ReplacedByTitle = knowledge.Clean(vc.items[j].title)
		}
	}
	return a
}

// cmpStatement is what the item says it is: a decision's statement, else its title.
func cmpStatement(it *item) string {
	if it.info.statement != "" {
		return it.info.statement
	}
	return it.title
}

func holds(in *itemInfo) gen.KnowledgeUnderstandHolds {
	switch {
	case in.status == "reverted":
		return gen.KnowledgeUnderstandHoldsReverted
	case in.status == "superseded" || in.supersededBy != "":
		return gen.KnowledgeUnderstandHoldsReplaced
	case in.status == "rejected":
		return gen.KnowledgeUnderstandHoldsRejected
	case in.status == "deferred":
		return gen.KnowledgeUnderstandHoldsParked
	case in.status == "proposed":
		return gen.KnowledgeUnderstandHoldsNotDecided
	case in.status == "accepted" && in.changed > 0:
		return gen.KnowledgeUnderstandHoldsAssumptionChanged
	case in.status == "accepted":
		return gen.KnowledgeUnderstandHoldsInForce
	}
	return gen.KnowledgeUnderstandHoldsUnknown
}

// answerFacts counts documents and findings from the facts the Systems list shows. A repository without them (or
// before its first scoring pass) answers nothing about the numbers: the read-back says the kind and stops.
func (a *asked) answerFacts(ctx context.Context, call *kit.Call, t *knowledge.Target, vc *vocab, res *gen.KnowledgeUnderstandResult) {
	stale := slices.Contains(a.states, "stale")
	targets := a.systems
	if len(targets) == 0 {
		targets = []int{-1}
	}
	known := false
	for _, i := range targets {
		var c lists.UnderstandCounts
		var ok bool
		if i < 0 {
			c, ok = lists.CountsOf(ctx, call, t.Repo, &t.Snapshot, nil)
		} else {
			c, ok = lists.CountsOf(ctx, call, t.Repo, &t.Snapshot, vc.items[i].info.sys)
		}
		if !ok || !c.Scored && (stale || a.kinds[0] == uFindings) {
			continue
		}
		known = true
		if a.kinds[0] == uFindings {
			res.Matched += int64(c.OpenFindings)
			res.Of += int64(c.OpenFindings)
			continue
		}
		res.Of += int64(c.Documents)
		if stale {
			res.Matched += int64(c.Stale)
		} else {
			res.Matched += int64(c.Documents)
		}
	}
	if !known {
		res.Matched, res.Of = 0, 0
		res.Partial = true
	}
}

// readBack is the understanding in one English line, for agents and logs.
func (a *asked) readBack(vc *vocab, res *gen.KnowledgeUnderstandResult) string {
	var b strings.Builder
	if len(a.states) > 0 {
		b.WriteString(strings.ToUpper(a.states[0][:1]) + strings.Join(a.states, ", ")[1:] + " ")
	}
	var names []string
	for _, k := range a.kinds {
		names = append(names, strings.ToLower(k.label()))
	}
	if a.rd.why {
		b.WriteString("Reason behind the decision")
	} else if len(a.states) > 0 {
		b.WriteString(strings.Join(names, " and "))
	} else {
		b.WriteString(strings.ToUpper(names[0][:1]) + strings.Join(names, " and ")[1:])
	}
	var sys []string
	for _, i := range a.systems {
		sys = append(sys, vc.items[i].title)
	}
	if len(sys) > 0 {
		b.WriteString(" in " + strings.Join(sys, " and "))
	}
	if a.subject != "" {
		b.WriteString(fmt.Sprintf(" about %q", a.subject))
	}
	switch {
	case len(res.Breakdown) > 0:
		parts := make([]string, len(res.Breakdown))
		for i, c := range res.Breakdown {
			parts[i] = fmt.Sprintf("%d %s", c.Count, c.State)
		}
		b.WriteString(": " + strings.Join(parts, ", "))
	case res.Partial && !a.kinds[0].stored():
		b.WriteString(": not counted yet")
	default:
		b.WriteString(fmt.Sprintf(": %d", res.Matched))
	}
	return b.String()
}
