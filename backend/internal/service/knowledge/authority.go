package knowledge

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/authority"
	"plumb.app/backend/internal/engines/prior"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	authorityDefaultLimit = 5
	// authorityLabelCap bounds the per-document label reads of one get_authoritative call: the strongest ones only.
	authorityLabelCap = 200
	// contestGap is the authority gap under which the top two current documents are a tie.
	contestGap = 10
)

func getAuthoritativeOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeGetAuthoritativeParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	topic, sub, at := strings.TrimSpace(p.Topic), strings.TrimSpace(p.Subsystem), strings.TrimSpace(p.Path)
	if topic == "" && sub == "" && at == "" {
		return nil, fmt.Errorf("%w: give a topic, a subsystem or a path", gen.ErrInvalidParams)
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	sr, ok := scoresOf(t.Repo)
	if !ok {
		return nil, notBuilt("authority scores")
	}
	// Scores, like subsystems, may be derived for the default branch's snapshot only: a working copy without rows of
	// its own reads the default copy's (fp-27d).
	scoreKey, err := derivedKey(ctx, &t, func(key store.SnapshotKey) (bool, error) {
		rows, _, err := sr.DocScores(ctx, key, store.Page{Limit: 1})
		return len(rows) > 0, err
	})
	if err != nil {
		return nil, err
	}
	table, err := scoreTable(ctx, sr, scoreKey)
	if err != nil {
		return nil, err
	}
	docs, _, err := docCorpus(ctx, &t)
	if err != nil {
		return nil, err
	}
	// A topic that is a document's own path asks about that document: it is a candidate and leads (unless something
	// in force replaces it, which the avoid list below says).
	lead := ""
	if at == "" && strings.ContainsAny(topic, "/.") {
		rel := cleanPaths([]string{topic}, t.WorktreeRoot)[0]
		for i := range docs {
			if docs[i].rec.Path.String() == rel {
				at, topic, lead = rel, "", rel
			}
		}
	}
	if lead == "" && at != "" {
		lead = cleanPaths([]string{at}, t.WorktreeRoot)[0]
	}
	picked, covers, canonical, err := pickDocs(ctx, &t, docs, table, topic, sub, at)
	if err != nil {
		return nil, err
	}
	intent := prior.Tokens(p.Intent)
	type cand struct {
		d      *corpusDoc
		score  *store.DocScoreRecord
		rank   float64
		covers bool
	}
	cs := make([]cand, 0, len(picked))
	for _, d := range picked {
		c := cand{d: d, score: table[d.rec.Doc], covers: covers[d.rec.Doc]}
		if c.score != nil {
			c.rank = float64(c.score.Authority)
		}
		if ov, _ := d.overlap(intent); ov > 0 {
			c.rank += 10 * ov
		}
		cs = append(cs, c)
	}
	slices.SortStableFunc(cs, func(a, b cand) int {
		// A document named by the topic (its title, file name or path) comes before one that only has the topic in a
		// heading, whatever its score.
		return cmp.Or(boolInt(b.d.rec.Path.String() == lead)-boolInt(a.d.rec.Path.String() == lead), boolInt(b.covers)-boolInt(a.covers), cmp.Compare(b.rank, a.rank), strings.Compare(a.d.rec.Path.String(), b.d.rec.Path.String()))
	})
	limit := int(p.Limit)
	if limit <= 0 {
		limit = authorityDefaultLimit
	}
	res := &gen.KnowledgeAuthoritativeResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, Candidates: []gen.KnowledgeAuthorityCandidate{},
		Superseded: []gen.KnowledgeDocRef{}, Avoid: []gen.KnowledgeAvoidDoc{},
	}
	// contest is the pair of documents that dispute the answer, when there is one: an answer is contested only
	// with a named other document.
	var contest [2]string
	var sot *gen.KnowledgeDocRef
	nCovers := 0
	for i := range cs[:min(len(cs), authorityLabelCap)] {
		c := &cs[i]
		l, err := labelsOf(ctx, sr, scoreKey, c.d.rec.Doc)
		if err != nil {
			return nil, err
		}
		ref := c.d.ref()
		if reason := avoidReason(l); reason != "" {
			if l.label == gen.AuthorityLabelSuperseded || l.final == store.FinalSuperseded {
				res.Superseded = append(res.Superseded, ref)
			}
			res.Avoid = append(res.Avoid, gen.KnowledgeAvoidDoc{Doc: ref, Reason: reason})
			continue
		}
		if len(res.Candidates) >= limit {
			continue
		}
		rival := ""
		if l.contested && c.covers {
			if r := rivalOf(c.d, docs, table); r != nil {
				rival = r.rec.Path.String()
				if contest[0] == "" {
					contest = [2]string{c.d.rec.Path.String(), rival}
				}
			}
		}
		if c.covers {
			nCovers++
		}
		// Only a document the topic names can be the one to trust: a page that merely has the topic as a heading
		// (an index that links everything) is not the source of truth for it.
		if sot == nil && c.covers && !l.contested && (l.label == gen.AuthorityLabelSourceOfTruth || c.d.rec.Doc.String() == canonical) {
			r := ref
			sot = &r
		}
		res.Candidates = append(res.Candidates, candidateOf(c.d, c.score, l, rival))
	}
	leads := lead != "" && len(res.Candidates) > 0 && res.Candidates[0].Doc.Path == lead
	if leads {
		contest = contestAbout(lead, contest)
	}
	if sot == nil && contest[0] == "" && !leads && nCovers >= 2 && res.Candidates[0].Score-res.Candidates[1].Score < contestGap {
		contest = [2]string{res.Candidates[0].Doc.Path, res.Candidates[1].Doc.Path}
	}
	res.SourceOfTruth, res.Contested = sot, contest[0] != "" && sot == nil
	res.Message = authorityMessage(res, len(table) == 0, nCovers, contest)
	if leads && sot == nil && !res.Contested && len(res.Candidates) > 1 && len(table) > 0 {
		res.Message = "Start with " + shown(lead) + ": it is the document you asked about. The others are related documents."
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// pickDocs finds the documents a get_authoritative call is about. A path that is a document brings its topic
// cluster; another path, or a subsystem, brings the documents under the subsystem's roots; a topic brings the
// documents whose title, file name or headings name the topic's distinctive words: all of them (all but one of a
// topic of three or more words), so a document that shares one word of "run log" is not on the topic. covers marks the
// documents the request names: every document a path or subsystem brings, and a topic's document only when its title or
// path names the words (a document that has them only in headings is listed, but is not the one to trust). canonical is
// the subsystem's canonical document uid, "" for none.
func pickDocs(ctx context.Context, t *Target, docs []corpusDoc, table map[core.DocUID]*store.DocScoreRecord, topic, sub, at string) (picked []*corpusDoc, covers map[core.DocUID]bool, canonical string, err error) {
	seen := map[core.DocUID]bool{}
	covers = map[core.DocUID]bool{}
	add := func(d *corpusDoc, names bool) {
		if !seen[d.rec.Doc] {
			seen[d.rec.Doc] = true
			picked = append(picked, d)
		}
		covers[d.rec.Doc] = covers[d.rec.Doc] || names
	}
	if at != "" {
		rel := cleanPaths([]string{at}, t.WorktreeRoot)[0]
		var self *corpusDoc
		for i := range docs {
			if docs[i].rec.Path.String() == rel {
				self = &docs[i]
			}
		}
		if self != nil {
			add(self, true)
			if s := table[self.rec.Doc]; s != nil && s.TopicCluster != "" {
				for i := range docs {
					if o := table[docs[i].rec.Doc]; o != nil && o.TopicCluster == s.TopicCluster {
						add(&docs[i], true)
					}
				}
			}
		} else if sr, ok := subsystemsOf(t.Repo); ok {
			key, err := subsystemKey(ctx, t, sr)
			if err != nil {
				return nil, nil, "", err
			}
			rec, ok, err := sr.SubsystemOf(ctx, key, rel)
			if err != nil {
				return nil, nil, "", err
			}
			if ok {
				canonical = rec.CanonicalDoc
				underRoots(docs, rec.RootPaths, add)
			}
		}
	}
	if sub != "" {
		sr, ok := subsystemsOf(t.Repo)
		if !ok {
			return nil, nil, "", notBuilt("subsystems")
		}
		key, err := subsystemKey(ctx, t, sr)
		if err != nil {
			return nil, nil, "", err
		}
		rec, err := subsystemByKey(ctx, sr, key, sub)
		if err != nil {
			return nil, nil, "", err
		}
		canonical = cmp.Or(canonical, rec.CanonicalDoc)
		underRoots(docs, rec.RootPaths, add)
	}
	if terms := dedupe(prior.Tokens(topic)); len(terms) > 0 {
		need := len(terms)
		if need >= 3 {
			need--
		}
		for i := range docs {
			named, inHeadings := docs[i].matches(terms)
			if named+inHeadings >= need {
				add(&docs[i], named >= need)
			}
		}
	}
	return picked, covers, canonical, nil
}

func underRoots(docs []corpusDoc, roots []string, add func(*corpusDoc, bool)) {
	for i := range docs {
		p := docs[i].rec.Path.String()
		for _, r := range roots {
			if r == "" || p == r || strings.HasPrefix(p, r+"/") {
				add(&docs[i], true)
				break
			}
		}
	}
}

func subsystemByKey(ctx context.Context, sr store.SubsystemReader, key store.SnapshotKey, want string) (store.SubsystemRecord, error) {
	page := store.Page{Limit: store.MaxLimit}
	for {
		subs, next, err := sr.Subsystems(ctx, key, page)
		if err != nil {
			return store.SubsystemRecord{}, err
		}
		for i := range subs {
			if subs[i].Key == want {
				return subs[i], nil
			}
		}
		if next == "" {
			return store.SubsystemRecord{}, fmt.Errorf("%w: no subsystem %q in this snapshot", gen.ErrInvalidParams, want)
		}
		page.Cursor = next
	}
}

// avoidReason says why not to build on a document, "" when it is current.
func avoidReason(l labels) string {
	switch {
	case l.label == gen.AuthorityLabelSuperseded || l.final == store.FinalSuperseded:
		return "Superseded: a newer document replaced it."
	case l.final == store.FinalArchived:
		return "Archived: kept for the record, not current."
	case l.label == gen.AuthorityLabelHistorical || l.final == store.FinalHistorical:
		return "Historical: it describes how things were, not how they are."
	}
	return ""
}

// boolInt is 1 for true, 0 for false.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// rivalOf is the document that contests d: the strongest other document of d's topic cluster, nil for none.
func rivalOf(d *corpusDoc, docs []corpusDoc, table map[core.DocUID]*store.DocScoreRecord) *corpusDoc {
	s := table[d.rec.Doc]
	if s == nil || s.TopicCluster == "" {
		return nil
	}
	var best *corpusDoc
	bestA := -1
	for i := range docs {
		o := &docs[i]
		if os := table[o.rec.Doc]; o.rec.Doc != d.rec.Doc && os != nil && os.TopicCluster == s.TopicCluster && os.Authority > bestA {
			best, bestA = o, os.Authority
		}
	}
	return best
}

// plainReason puts the authority engine's term details that use its own vocabulary into plain words.
func plainReason(detail string) string {
	switch {
	case detail == "validity verified_current":
		return "a person verified it is current"
	case strings.HasPrefix(detail, "freshness score "):
		return "it is kept up to date"
	case strings.HasPrefix(detail, "frontmatter status "):
		return "its status says " + strings.TrimPrefix(detail, "frontmatter status ")
	}
	return detail
}

// candidateOf describes one candidate. rival is the path of the document that contests it, "" for none: a candidate
// is said to be contested only by a named document.
func candidateOf(d *corpusDoc, s *store.DocScoreRecord, l labels, rival string) gen.KnowledgeAuthorityCandidate {
	c := gen.KnowledgeAuthorityCandidate{Doc: d.ref(), Label: l.label, Freshness: bandOf(s)}
	parts := []string{}
	if s == nil {
		parts = append(parts, "not scored yet")
	} else {
		c.Score = int64(max(0, min(100, s.Authority)))
		parts = append(parts, "authority "+strconv.Itoa(int(c.Score))+" of 100")
	}
	if l.label != gen.AuthorityLabelUnknown {
		parts = append(parts, strings.ReplaceAll(string(l.label), "_", " "))
	}
	if c.Freshness != gen.FreshnessBandUnknown {
		parts = append(parts, string(c.Freshness))
	}
	if rival != "" && SafePath(rival) {
		parts = append(parts, "contested by "+rival)
	}
	if s != nil {
		if ex := explain(s.Explanation); ex.Authority != nil {
			// The strongest term that raised the score. The base every document starts with is no reason, so with no
			// other raising term the clause is left out.
			best, pts := "", 0.0
			for _, term := range ex.Authority.Terms {
				if term.Name != authority.TermBase && term.Points > pts {
					best, pts = cmp.Or(term.Detail, term.Name), term.Points
				}
			}
			if best = Clean(plainReason(best)); best != "" {
				parts = append(parts, "mostly because: "+best)
			}
		}
	}
	c.Why = strings.Join(parts, "; ")
	return c
}

// authorityMessage says what the answer is, in words that agree with the data beside it. covering is how many
// candidates the request names; contest names the two documents that dispute the answer when res.Contested.
func authorityMessage(res *gen.KnowledgeAuthoritativeResult, unscored bool, covering int, contest [2]string) string {
	switch {
	case unscored:
		return "Plumb has not scored these documents yet, so it cannot say which one to trust. Try again after indexing finishes."
	case res.SourceOfTruth != nil:
		return "Trust " + shown(res.SourceOfTruth.Path) + ": it is the source of truth for this."
	case res.Contested:
		return "Unsure: " + shown(contest[0]) + " and " + shown(contest[1]) + " both cover this and neither clearly wins. Read both."
	case len(res.Candidates) > 0 && covering == 0:
		return "Nothing clearly covers this: the closest documents only mention it under a heading. Read them to check, or ask again with a path or a subsystem."
	case len(res.Candidates) == 1:
		return "One document covers this: " + shown(res.Candidates[0].Doc.Path) + "."
	case covering == 1:
		return "The document that covers this is " + shown(res.Candidates[0].Doc.Path) + "; others only mention it under a heading."
	case len(res.Candidates) > 1:
		return "The strongest current document is " + shown(res.Candidates[0].Doc.Path) + "; none is marked as the source of truth."
	case len(res.Avoid) > 0:
		return "Only out-of-date documents cover this: none is current."
	}
	return noDocumentNamesThis
}

// noDocumentNamesThis is the answer when no document names the topic in its title, file name or headings. It says what
// was looked at, not that nothing covers it: a document can cover a topic in other words (no stemming).
const noDocumentNamesThis = "No document has this in its title, file name or headings. Search the text of the documents, or ask again with a path."

// shown is a repository path fit for a sentence: the path when it is plain, else a neutral name.
func shown(p string) string {
	if SafePath(p) {
		return p
	}
	return "a document with an unusual name"
}

const (
	createOverlap = 0.6 // the overlap that says an existing document covers the new one
	createListed  = 0.4 // the least overlap listed
	createMost    = 5
)

func beforeCreateDocOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeBeforeCreateDocParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	title := words(p.Title)
	summary := slices.DeleteFunc(words(p.Summary), func(w string) bool { return slices.Contains(title, w) })
	if len(title) == 0 {
		return nil, fmt.Errorf("%w: title has no words to compare", gen.ErrInvalidParams)
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	docs, truncated, err := docCorpus(ctx, &t)
	if err != nil {
		return nil, err
	}
	intended, intendedStem := "", ""
	if ip := strings.TrimSpace(p.IntendedPath); ip != "" {
		intended = cleanPaths([]string{ip}, t.WorktreeRoot)[0]
		intendedStem = stem(intended)
	}
	sr, scored := scoresOf(t.Repo)
	type hit struct {
		d   *corpusDoc
		ov  float64
		why string
	}
	var hits []hit
	book := newNameBook(docs)
	repeated := book.sameTitleCount(title) > 1 // a title many documents share ("Overview") is not one subject
	for i := range docs {
		d := &docs[i]
		m := book.match(&book.docs[i], title, summary)
		h := hit{d: d, ov: m.score, why: m.why(d)}
		switch {
		case intended != "" && d.rec.Path.String() == intended:
			h.ov, h.why = 1, "A document already exists at this path."
		case intendedStem != "" && stem(d.rec.Path.String()) == intendedStem:
			h.ov, h.why = max(m.score, createOverlap), "Same name as the planned file: likely a version of the same document."
		case m.sameName && repeated && (intended == "" || path.Dir(intended) != path.Dir(d.rec.Path.String())):
			h.ov, h.why = createGenericTitle, "A document with the same title exists, but several do: this title is not one subject."
		case m.score >= createListed && h.why != "":
		default:
			continue
		}
		hits = append(hits, h)
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		return cmp.Or(cmp.Compare(b.ov, a.ov), strings.Compare(a.d.rec.Path.String(), b.d.rec.Path.String()))
	})
	res := &gen.KnowledgeBeforeCreateResult{Index: Envelope(&t), Trust: gen.TrustNotice, Existing: []gen.KnowledgeOverlapDoc{}}
	for _, h := range hits {
		if len(res.Existing) == createMost {
			break
		}
		l := labels{label: gen.AuthorityLabelUnknown}
		if scored {
			if l, err = labelsOf(ctx, sr, t.Snapshot.Key, h.d.rec.Doc); err != nil {
				return nil, err
			}
		}
		if avoidReason(l) != "" && h.ov < 1 {
			continue // an out-of-date document does not cover the topic; the new one may replace it
		}
		res.Existing = append(res.Existing, gen.KnowledgeOverlapDoc{Doc: h.d.ref(), Overlap: round2(h.ov), Label: l.label, Why: h.why})
	}
	res.Verdict, res.SuggestedPath = gen.KnowledgeCreateVerdictOkNew, intended
	if len(res.Existing) > 0 && res.Existing[0].Overlap >= createOverlap {
		top := res.Existing[0]
		res.Verdict, res.SuggestedPath = gen.KnowledgeCreateVerdictUpdateExisting, top.Doc.Path
		res.Message = "Update " + shown(top.Doc.Path) + " instead: it already covers this."
		if top.Overlap == 1 && strings.HasPrefix(top.Why, "Same title") {
			res.Message = "Update " + shown(top.Doc.Path) + " instead: it has the same title."
		}
		if top.Label == gen.AuthorityLabelSourceOfTruth {
			res.Message = "Update " + shown(top.Doc.Path) + " instead: it is the source of truth for this."
		}
		res.Message += " If a new document is really needed, say why in it and link the old one."
	} else {
		res.Message = "No document covers this yet: creating it is fine."
		if len(res.Existing) > 0 {
			res.Message += " Some documents touch on it; link them if they help."
		}
	}
	if truncated {
		res.Message += " (Only the first " + strconv.Itoa(corpusScanCap) + " documents were compared.)"
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

func round2(x float64) float64 { return float64(int(x*100+0.5)) / 100 }

// contestAbout is the dispute that makes an answer about the document asked for (lead) contested. A dispute between
// two other documents is not one about the answer: only one the asked document is part of counts (each candidate
// still shows its own rival).
func contestAbout(lead string, contest [2]string) [2]string {
	if contest[0] != lead && contest[1] != lead {
		return [2]string{}
	}
	return contest
}
