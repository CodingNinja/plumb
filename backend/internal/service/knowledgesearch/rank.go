package knowledgesearch

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/service/knowledgesearch/fuzzy"
	"plumb.app/backend/internal/store"
)

// tier orders hits, Alfred-like: what the user picked before for this query, then names that match by word starts
// or initials, then sections holding every word, then names whose letters are merely in order, then sections
// holding some of the words, then names that match only with a typo. Within a tier the score decides, then the id,
// so the order is stable.
type tier int

const (
	tierPicked tier = iota
	tierName
	tierText
	tierFuzzy
	tierSome
	tierTypo
)

// cand is one hit being ranked, keyed by what it opens: a document (by index in the view), a section (content oid
// and ordinal) or a snapshot item.
type cand struct {
	key   string
	tier  tier
	score float64

	kind    gen.KnowledgeResultKind
	doc     int // view document index; -1 for items
	oid     core.ContentOID
	ord     int
	line    int
	heading string
	item    *item

	snippet                 string
	snipR                   []fuzzy.Range
	headingR, titleR, pathR []fuzzy.Range
	matches                 []string
	picked                  bool
}

func (c *cand) less(d *cand) bool {
	if c.tier != d.tier {
		return c.tier < d.tier
	}
	if c.score != d.score {
		return c.score > d.score
	}
	return c.key < d.key
}

// merge folds d into c (same key): the better tier and score, and every highlight and explanation either has.
func (c *cand) merge(d *cand) {
	if d.less(c) {
		c.tier, c.score = d.tier, d.score
	}
	if c.snippet == "" && d.snippet != "" {
		c.snippet, c.snipR = d.snippet, d.snipR
	}
	c.headingR = fuzzy.Merge(append(c.headingR, d.headingR...))
	c.titleR = fuzzy.Merge(append(c.titleR, d.titleR...))
	c.pathR = fuzzy.Merge(append(c.pathR, d.pathR...))
	for _, m := range d.matches {
		if !slices.Contains(c.matches, m) {
			c.matches = append(c.matches, m)
		}
	}
	if c.line == 0 {
		c.line = d.line
	}
}

func nameTier(h *nameHit) tier {
	switch {
	case h.res.How.Strong():
		return tierName
	case h.res.How == fuzzy.Typo:
		return tierTypo
	}
	return tierFuzzy
}

// run answers a search over the view: names from the name indexes, text from the search projection, merged,
// boosted by picks and resolved to wire hits.
func run(ctx context.Context, t *knowledge.Target, v *view, cn *contentNames, idx store.SearchIndex,
	p *gen.KnowledgeSearchParams, limit int, picks map[string]float64) ([]gen.KnowledgeSearchHit, error) {
	want := map[gen.KnowledgeKind]bool{}
	for _, k := range p.Kinds {
		want[k] = true
	}
	wants := func(k gen.KnowledgeKind) bool { return len(want) == 0 || want[k] }
	// inPrefix keeps documents under path_prefix; -1 (a system, decision or idea) passes only without one.
	df, err := newDocFilter(ctx, t, v, p)
	if err != nil {
		return nil, err
	}
	inPrefix := func(doc int) bool {
		if !df.keep(doc) {
			return false
		}
		if p.PathPrefix == "" {
			return true
		}
		return doc >= 0 && strings.HasPrefix(v.docs[doc].Path.String(), p.PathPrefix)
	}

	fq := fuzzy.Parse(p.Query)
	cands := map[string]*cand{}
	add := func(c *cand) {
		if old, ok := cands[c.key]; ok {
			old.merge(c)
			return
		}
		cands[c.key] = c
	}
	k := limit * overfetch

	// Names.
	if !fq.Empty() {
		found := 0
		for _, typos := range []bool{false, true} {
			if typos && (found >= limit || !longWord(fq)) {
				break
			}
			found += nameCands(fq, v, cn, wants, inPrefix, k, typos, add)
		}
	}

	// Text: every word first; with too few hits and more than one word, sections with some of the words.
	if wants(gen.KnowledgeKindSection) {
		q := store.SearchQuery{Text: p.Query, PathPrefix: p.PathPrefix, Kinds: []string{store.SearchKindSection},
			Limit: min(k, store.SearchMaxLimit)}
		hits, err := idx.Search(ctx, q)
		if err != nil {
			return nil, err
		}
		n := textCands(v, hits, df.keep, tierText, "text: all words", add)
		if n < limit && len(strings.Fields(p.Query)) > 1 {
			q.AnyWords = true
			if hits, err = idx.Search(ctx, q); err != nil {
				return nil, err
			}
			textCands(v, hits, df.keep, tierSome, "text: some words", add)
		}
	}

	list := make([]*cand, 0, len(cands))
	for _, c := range cands {
		list = append(list, c)
	}
	slices.SortFunc(list, func(a, b *cand) int { return cmpCand(a, b) })
	if len(list) > 2*limit {
		list = list[:2*limit] // picks can lift a hit from the next page, not from further down
	}
	out, err := resolve(ctx, t, v, cn, fq, list, picks)
	if err != nil {
		return nil, err
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func cmpCand(a, b *cand) int {
	switch {
	case a.less(b):
		return -1
	case b.less(a):
		return 1
	}
	return 0
}

func longWord(q *fuzzy.Query) bool {
	for _, w := range q.Words {
		if len(w) >= fuzzy.MinTypo {
			return true
		}
	}
	return false
}

// nameCands scans the three name lists and adds what matched; it returns how many names matched.
func nameCands(fq *fuzzy.Query, v *view, cn *contentNames, wants func(gen.KnowledgeKind) bool, inPrefix func(int) bool,
	k int, typos bool, add func(*cand)) int {
	n := 0
	contentKinds := map[nameKind]bool{}
	if wants(gen.KnowledgeKindDoc) {
		contentKinds[nkTitle] = true
	}
	if wants(gen.KnowledgeKindSection) {
		contentKinds[nkHeading] = true
	}
	if len(contentKinds) > 0 {
		cn.mu.RLock()
		hits := scan(fq, &cn.names, scanFilter{kinds: contentKinds, visible: func(owner uint32) bool {
			doc, ok := v.byOID[cn.oids[owner]]
			return ok && inPrefix(doc)
		}}, k, typos)
		oids := make([]core.ContentOID, len(hits))
		for i := range hits {
			oids[i] = cn.oids[hits[i].owner]
		}
		cn.mu.RUnlock()
		for i := range hits {
			h := &hits[i]
			doc := v.byOID[oids[i]]
			c := &cand{tier: nameTier(h), score: float64(h.rank), doc: doc, oid: oids[i], ord: -1,
				matches: []string{h.kind.field() + ": " + h.res.How.String()}}
			if h.kind == nkTitle {
				c.key, c.kind, c.titleR = fmt.Sprintf("d:%d", doc), gen.KnowledgeResultKindDoc, h.res.Ranges
			} else {
				c.key, c.kind = fmt.Sprintf("s:%s:%d", oids[i], h.ord), gen.KnowledgeResultKindSection
				c.ord, c.line, c.heading, c.headingR = h.ord, h.line, h.text, h.res.Ranges
			}
			add(c)
		}
		n += len(hits)
	}
	if wants(gen.KnowledgeKindDoc) {
		hits := scan(fq, &v.paths, scanFilter{visible: func(owner uint32) bool { return inPrefix(int(owner)) }}, k, typos)
		for i := range hits {
			h := &hits[i]
			doc := int(h.owner)
			add(&cand{key: fmt.Sprintf("d:%d", doc), tier: nameTier(h), score: float64(h.rank), kind: gen.KnowledgeResultKindDoc,
				doc: doc, oid: v.docs[doc].Content, ord: -1, pathR: h.res.Ranges, matches: []string{"path: " + h.res.How.String()}})
		}
		n += len(hits)
	}
	itemKinds := map[nameKind]bool{}
	for nk, gk := range map[nameKind]gen.KnowledgeKind{nkSystem: gen.KnowledgeKindSystem, nkDecision: gen.KnowledgeKindDecision, nkIdea: gen.KnowledgeKindIdea} {
		if wants(gk) {
			itemKinds[nk] = true
		}
	}
	if len(itemKinds) > 0 && inPrefix(-1) {
		hits := scan(fq, &v.itemNm, scanFilter{kinds: itemKinds}, k, typos)
		for i := range hits {
			h := &hits[i]
			it := &v.items[h.owner]
			kind := map[nameKind]gen.KnowledgeResultKind{nkSystem: gen.KnowledgeResultKindSystem, nkDecision: gen.KnowledgeResultKindDecision, nkIdea: gen.KnowledgeResultKindIdea}[it.kind]
			add(&cand{key: "i:" + string(kind) + ":" + it.key, tier: nameTier(h), score: float64(h.rank), kind: kind, doc: -1, ord: -1,
				item: it, heading: it.title, headingR: h.res.Ranges, matches: []string{h.kind.field() + ": " + h.res.How.String()}})
		}
		n += len(hits)
	}
	return n
}

// textCands adds the section hits of the snapshot's documents; it returns how many it added.
func textCands(v *view, hits []store.SearchHit, visible func(int) bool, tr tier, match string, add func(*cand)) int {
	n := 0
	for i := range hits {
		h := &hits[i]
		doc, ok := v.exact[docKey{h.OID, h.Path}]
		if !ok {
			if doc, ok = v.byOID[h.OID]; !ok {
				continue // a content this snapshot does not have
			}
		}
		if !visible(doc) {
			continue // filtered out by intent or min_authority (path_prefix went to the index)
		}
		snipR := make([]fuzzy.Range, len(h.SnippetRanges))
		for j, r := range h.SnippetRanges {
			snipR[j] = fuzzy.Range{Start: r.Start, End: r.End}
		}
		add(&cand{key: fmt.Sprintf("s:%s:%d", h.OID, h.Ordinal), tier: tr, score: h.Score, kind: gen.KnowledgeResultKindSection,
			doc: doc, oid: h.OID, ord: h.Ordinal, line: h.Line, heading: h.Heading, snippet: h.Snippet, snipR: snipR,
			matches: []string{match}})
		n++
	}
	return n
}

// resolve turns candidates into wire hits (section anchors, ids, highlights), lifts the picked ones, and sorts.
func resolve(ctx context.Context, t *knowledge.Target, v *view, cn *contentNames, fq *fuzzy.Query, list []*cand, picks map[string]float64) ([]gen.KnowledgeSearchHit, error) {
	sections := map[core.ContentOID][]store.SectionRecord{}
	type built struct {
		c   *cand
		hit gen.KnowledgeSearchHit
	}
	out := make([]built, 0, len(list))
	terms := fq.Terms()
	for _, c := range list {
		hit := gen.KnowledgeSearchHit{Kind: c.kind}
		if c.item != nil {
			hit.ID, hit.Heading = c.item.key, knowledge.Clean(c.item.title)
		} else {
			rec := &v.docs[c.doc]
			title := cn.titleOf(rec.Content, rec.Path.String())
			hit.Doc = &gen.KnowledgeDocRef{DocID: rec.Doc.String(), Path: knowledge.Clean(rec.Path.String()), Title: knowledge.Clean(title)}
			hit.ID = rec.Doc.String()
			if c.kind == gen.KnowledgeResultKindSection {
				secs, ok := sections[c.oid]
				if !ok {
					var err error
					if secs, err = sectionsOf(ctx, t, c.oid); err != nil {
						return nil, err
					}
					sections[c.oid] = secs
				}
				for j := range secs {
					if secs[j].Ordinal == c.ord {
						hit.Anchor = knowledge.Clean(secs[j].Anchor)
						if c.heading == "" {
							c.heading = secs[j].Heading
						}
						if c.line == 0 {
							c.line = secs[j].StartLine
						}
					}
				}
				if hit.Anchor != "" {
					hit.ID += "#" + hit.Anchor
				}
				hit.Heading, hit.Line = knowledge.Clean(c.heading), int64(c.line)
				if c.headingR == nil && c.heading != "" {
					if r, ok := fq.Match(c.heading); ok {
						c.headingR = r.Ranges
					}
				}
			} else {
				c.snippet, c.snipR = title, c.titleR
				if c.titleR == nil {
					if r, ok := fq.Match(title); ok {
						c.titleR, c.snipR = r.Ranges, r.Ranges
					}
				}
			}
		}
		hit.Snippet = c.snippet
		hit.Why = gen.KnowledgeWhy{Terms: cleanAll(terms), Priors: []string{}, Match: strings.Join(c.matches, ", ")}
		if f, ok := picks[hit.ID]; ok && f > 0 {
			c.picked, c.tier, c.score = true, tierPicked, f*1e6+c.score
			hit.Why.Priors = append(hit.Why.Priors, "picked")
		}
		out = append(out, built{c, hit})
	}
	slices.SortStableFunc(out, func(a, b built) int { return cmpCand(a.c, b.c) })
	hits := make([]gen.KnowledgeSearchHit, len(out))
	for i := range out {
		h, c := &out[i].hit, out[i].c
		hl := &gen.KnowledgeHighlights{}
		h.Heading, hl.Heading = cleanRanged(h.Heading, c.headingR)
		if h.Doc != nil {
			h.Doc.Title, hl.Title = cleanRanged(h.Doc.Title, c.titleR)
			h.Doc.Path, hl.Path = cleanRanged(h.Doc.Path, c.pathR)
		} else {
			hl.Title, hl.Path = []gen.KnowledgeRange{}, []gen.KnowledgeRange{}
		}
		h.Snippet, hl.Snippet = cleanRanged(h.Snippet, c.snipR)
		h.Highlights = hl
		hits[i] = *h
	}
	return hits, nil
}

func cleanAll(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[i] = knowledge.Clean(v)
	}
	return out
}

// cleanRanged returns knowledge.Clean(s) with rs moved past the runes Clean removed, as wire ranges (never nil).
func cleanRanged(s string, rs []fuzzy.Range) (string, []gen.KnowledgeRange) {
	out := []gen.KnowledgeRange{}
	c := knowledge.Clean(s)
	if len(rs) == 0 {
		return c, out
	}
	var shift []int // shift[i]: runes removed before rune i of s
	if c != s {
		removed := 0
		for _, r := range s {
			shift = append(shift, removed)
			if knowledge.Clean(string(r)) == "" {
				removed++
			}
		}
		shift = append(shift, removed)
	}
	n := len([]rune(c))
	for _, r := range rs {
		st, en := r.Start, r.End
		if shift != nil {
			if st >= len(shift) || en >= len(shift) {
				continue
			}
			st, en = st-shift[st], en-shift[en]
		}
		if st < 0 || en > n || st >= en {
			continue
		}
		out = append(out, gen.KnowledgeRange{Start: int64(st), End: int64(en)})
		if len(out) == 64 {
			break
		}
	}
	return c, out
}
