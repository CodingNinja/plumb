package knowledge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	freshnessDefaultLimit = 20
	historyDefaultLimit   = 20
	// historyScanCap bounds the revisions one get_history call reads while it looks for the since/until window.
	historyScanCap = 10 * store.MaxLimit
)

func checkFreshnessOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeCheckFreshnessParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	res := &gen.KnowledgeFreshnessResult{Index: Envelope(&t), Trust: gen.TrustNotice, Items: []gen.KnowledgeDocFreshness{}, Unknown: []string{}}
	table := map[core.DocUID]*store.DocScoreRecord{}
	if sr, ok := scoresOf(t.Repo); ok {
		if table, err = scoreTable(ctx, sr, t.Snapshot.Key); err != nil {
			return nil, err
		}
	}
	res.NotScored = len(table) == 0
	if len(p.Docs) == 0 && len(p.Paths) == 0 {
		if err := leastFresh(ctx, &t, table, int(p.Limit), res); err != nil {
			return nil, err
		}
	}
	ask := func(doc, path, as string) error {
		rec, err := findDocument(ctx, &t, doc, path)
		switch {
		case errors.Is(err, store.ErrNotFound) || errors.Is(err, gen.ErrInvalidParams):
			res.Unknown = append(res.Unknown, as)
			return nil
		case err != nil:
			return err
		}
		res.Items = append(res.Items, freshnessOf(docRef(ctx, &t, rec.Doc.String(), rec.Path.String()), &rec, table[rec.Doc]))
		return nil
	}
	for _, d := range p.Docs {
		if err := ask(d, "", d); err != nil {
			return nil, err
		}
	}
	for _, pa := range p.Paths {
		if err := ask("", pa, pa); err != nil {
			return nil, err
		}
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// bandOrder ranks bands from least to most fresh; exempt documents are never "least fresh".
var bandOrder = map[gen.FreshnessBand]int{gen.FreshnessBandStale: 0, gen.FreshnessBandDrifting: 1, gen.FreshnessBandUnknown: 2, gen.FreshnessBandFresh: 3}

// leastFresh lists the snapshot's least fresh documents: stale first, then drifting, by score then age.
func leastFresh(ctx context.Context, t *Target, table map[core.DocUID]*store.DocScoreRecord, limit int, res *gen.KnowledgeFreshnessResult) error {
	if limit <= 0 {
		limit = freshnessDefaultLimit
	}
	docs, _, err := docCorpus(ctx, t)
	if err != nil {
		return err
	}
	type row struct {
		d    *corpusDoc
		s    *store.DocScoreRecord
		band gen.FreshnessBand
	}
	var rows []row
	for i := range docs {
		s := table[docs[i].rec.Doc]
		b := bandOf(s)
		if _, ok := bandOrder[b]; ok && s != nil {
			rows = append(rows, row{&docs[i], s, b})
		}
	}
	score := func(s *store.DocScoreRecord) int {
		if s.Freshness == nil {
			return 101
		}
		return *s.Freshness
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(bandOrder[a.band], bandOrder[b.band]), cmp.Compare(score(a.s), score(b.s)),
			cmp.Compare(b.s.AgeDays, a.s.AgeDays), strings.Compare(a.d.rec.Path.String(), b.d.rec.Path.String()))
	})
	for i := range rows[:min(limit, len(rows))] {
		res.Items = append(res.Items, freshnessOf(rows[i].d.ref(), &rows[i].d.rec, rows[i].s))
	}
	return nil
}

func freshnessOf(ref gen.KnowledgeDocRef, rec *store.SnapshotDocumentRecord, s *store.DocScoreRecord) gen.KnowledgeDocFreshness {
	f := gen.KnowledgeDocFreshness{Doc: ref, Band: bandOf(s), Validity: gen.ValidityStateUnknown, Signals: []string{}}
	if !rec.LastChanged.IsZero() {
		f.LastChanged = rec.LastChanged.String()
	}
	if s == nil {
		f.Reason = "Not scored yet: Plumb scores documents after it indexes them. Try again in a minute."
		return f
	}
	f.AgeDays = math.Round(max(0, s.AgeDays)*10) / 10
	if s.Freshness != nil {
		f.Score = int64(max(0, min(100, *s.Freshness)))
	}
	if v := gen.ValidityState(s.Validity); v.Known() {
		f.Validity = v
	}
	ex := explain(s.Explanation)
	reason := ""
	if ex.Freshness != nil {
		reason = Clean(ex.Freshness.Reason)
		sigs := ex.Freshness.Signals
		slices.SortStableFunc(sigs, func(a, b signal) int { return cmp.Compare(math.Abs(b.Points), math.Abs(a.Points)) })
		for _, sg := range sigs {
			if txt := sg.text(); txt != "" && len(f.Signals) < 10 {
				f.Signals = append(f.Signals, txt)
			}
		}
	}
	f.Reason = cmp.Or(reason, bandSentence(f.Band)) + " Last changed " + days(f.AgeDays) + "."
	switch f.Validity {
	case gen.ValidityStateDrifted, gen.ValidityStateEvidenceBroken, gen.ValidityStateSuspectedInaccurate:
		v := "What it describes no longer matches the code."
		if ex.Validity != nil && Clean(ex.Validity.Reason) != "" {
			v = Clean(ex.Validity.Reason)
		}
		f.Reason += " " + v
	}
	return f
}

func bandSentence(b gen.FreshnessBand) string {
	switch b {
	case gen.FreshnessBandFresh:
		return "Up to date with the code it describes."
	case gen.FreshnessBandDrifting:
		return "Getting out of date: the code it describes has changed since."
	case gen.FreshnessBandStale:
		return "Out of date: a lot has changed since it was last updated."
	case gen.FreshnessBandExempt:
		return "Not checked: this kind of document does not go out of date (for example a decision record)."
	}
	return "Freshness unknown."
}

func days(d float64) string {
	// d is an age in days, not a calendar date: 0.7 days ago can be yesterday on the reader's calendar, so the
	// words say how long ago, never which day.
	switch {
	case d < 1:
		return "less than a day ago"
	case d < 2:
		return "a day ago"
	}
	return strconv.Itoa(int(d)) + " days ago"
}

func getHistoryOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeGetHistoryParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if p.Doc == "" && p.Path == "" {
		return nil, fmt.Errorf("%w: give doc or path", gen.ErrInvalidParams)
	}
	if !p.Since.IsZero() && !p.Until.IsZero() && p.Until.Before(p.Since) {
		return nil, fmt.Errorf("%w: until is before since", gen.ErrInvalidParams)
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	rec, err := findDocument(ctx, &t, p.Doc, p.Path)
	if err != nil {
		return nil, err
	}
	limit := int(p.Limit)
	if limit <= 0 {
		limit = historyDefaultLimit
	}
	res := &gen.KnowledgeHistoryResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, Doc: docRef(ctx, &t, rec.Doc.String(), rec.Path.String()), Events: []gen.HistoryCommit{},
	}
	rd := t.Repo.Readers()
	page, scanned := store.Page{Limit: store.MaxLimit}, 0
scan:
	for scanned < historyScanCap {
		revs, next, err := rd.Documents.Revisions(ctx, rec.Doc, page)
		if err != nil {
			return nil, err
		}
		for i := range revs {
			scanned++
			rev := &revs[i]
			at := rev.CommitTime.UTC()
			if !p.Until.IsZero() && at.After(p.Until) {
				continue
			}
			if !p.Since.IsZero() && at.Before(p.Since) {
				break scan // newest first: everything after this is older still
			}
			if len(res.Events) == limit {
				res.More = true
				break scan
			}
			hc, err := historyCommit(ctx, &t, rev)
			if err != nil {
				return nil, err
			}
			res.Events = append(res.Events, hc)
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// historyCommit is one revision as documents.history shows it: commit, time, who (a person, or the agent the
// commit's attribution names), what changed and how many lines. The subject is untrusted repository text.
func historyCommit(ctx context.Context, t *Target, rev *store.RevisionRecord) (gen.HistoryCommit, error) {
	c := rev.Commit.String()
	hc := gen.HistoryCommit{
		Commit: c, Short: c[:min(len(c), 7)], At: rev.CommitTime.UTC(), Change: commitChange(rev.Change), FromPath: rev.OldPath.String(),
		LinesAdded: count(rev.LinesAdded), LinesRemoved: count(rev.LinesDeleted), Actor: gen.ActorInfo{Kind: gen.ActorKindHuman, Name: "unknown"},
	}
	sc, err := t.Repo.Index().Commit(ctx, rev.Commit)
	switch {
	case err == nil:
		hc.Summary = Clean(sc.Commit.Subject)
		if !sc.Commit.CommittedAt.IsZero() {
			hc.At = sc.Commit.CommittedAt.UTC()
		}
		hc.Actor.Name = Clean(cmp.Or(sc.Commit.AuthorName, sc.Commit.AuthorEmail, "unknown"))
		if sc.Commit.AgentKind != "" {
			hc.Actor.Kind, hc.Agent = gen.ActorKindAgent, sc.Commit.AgentKind
		}
	case !errors.Is(err, store.ErrNotFound):
		return hc, err
	}
	return hc, nil
}

func count(n *int) int64 {
	if n == nil {
		return 0
	}
	return int64(*n)
}

func commitChange(c store.RevisionChange) gen.CommitChange {
	switch c {
	case store.RevisionAdded, store.RevisionRestored:
		return gen.CommitChangeAdded
	case store.RevisionRenamed:
		return gen.CommitChangeRenamed
	case store.RevisionDeleted:
		return gen.CommitChangeDeleted
	}
	return gen.CommitChangeModified
}
