package knowledge

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/prior"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	findDefaultLimit = 10
	// findScanCap bounds the decisions one find_decisions call reads (S10): ten pages of the store maximum. A larger
	// repository is searched in key order up to this many, and total says how many matched among them.
	findScanCap = 10 * store.MaxLimit
)

func findDecisionsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeFindDecisionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	// include_options wins over omit_options; the generated bool cannot tell false from absent, so read it raw.
	var inc struct {
		IncludeOptions *bool `json:"include_options"`
	}
	if err := decode(&inc); err == nil && inc.IncludeOptions != nil {
		p.OmitOptions = !*inc.IncludeOptions
	}
	f := store.DecisionFilter{Subsystem: strings.TrimSpace(p.Subsystem)}
	for _, s := range p.Status {
		st := store.DecisionStatus(strings.ToLower(strings.TrimSpace(s)))
		if !st.Valid() {
			return nil, fmt.Errorf("%w: status %q is not one of proposed, accepted, rejected, deferred, superseded, reverted, unknown", gen.ErrInvalidParams, s)
		}
		f.Statuses = append(f.Statuses, st)
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	dr, ok := decisionsOf(t.Repo)
	if !ok {
		return nil, notBuilt("decisions")
	}
	rows, err := visibleDecisions(ctx, dr, t.Snapshot.Key, f, len(prior.Tokens(p.Query)) > 0)
	if err != nil {
		return nil, err
	}
	rows = rankDecisions(rows, p.Query)
	limit := int(p.Limit)
	if limit <= 0 {
		limit = findDefaultLimit
	}
	res := &gen.KnowledgeFindDecisionsResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, Total: int64(len(rows)), Decisions: []gen.KnowledgeDecision{},
	}
	for i := range rows[:min(limit, len(rows))] {
		d := decisionOf(&rows[i])
		if !p.OmitOptions {
			opts, err := dr.Options(ctx, t.Snapshot.Key, rows[i].Key)
			if err != nil {
				return nil, err
			}
			d.Options = optionsOf(opts)
		}
		res.Decisions = append(res.Decisions, d)
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// optionReader is a decision reader that loads a page's options in one query (the index store does).
type optionReader interface {
	VisibleWithOptions(ctx context.Context, key store.SnapshotKey, f store.DecisionFilter, p store.Page) ([]store.DecisionRecord, store.Cursor, error)
}

// visibleDecisions reads the snapshot's decisions that pass f, one row per key (the first content that defines it),
// at most findScanCap. withOptions also reads each decision's options, so a search reaches the words of its options.
func visibleDecisions(ctx context.Context, dr store.DecisionReader, key store.SnapshotKey, f store.DecisionFilter, withOptions bool) ([]store.DecisionRecord, error) {
	visible := dr.Visible
	if or, ok := dr.(optionReader); ok && withOptions {
		visible = or.VisibleWithOptions
	}
	var out []store.DecisionRecord
	page := store.Page{Limit: store.MaxLimit}
	for len(out) < findScanCap {
		rows, next, err := visible(ctx, key, f, page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if len(out) > 0 && out[len(out)-1].Key == rows[i].Key {
				continue
			}
			if _, ok := dr.(optionReader); withOptions && !ok {
				if rows[i].Options, err = dr.Options(ctx, key, rows[i].Key); err != nil {
					return nil, err
				}
			}
			out = append(out, rows[i])
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return out, nil
}

// rankDecisions keeps the decisions that share a word with query, the most shared words first (a title word counts
// twice; a word of the decision's text, or of one of its options' titles and reasons, once), then by key. An empty
// query keeps them all in key order. Deterministic, no AI.
func rankDecisions(rows []store.DecisionRecord, query string) []store.DecisionRecord {
	terms := prior.Tokens(query)
	if len(terms) == 0 {
		return rows
	}
	type scored struct {
		row   store.DecisionRecord
		score int
	}
	var hits []scored
	for i := range rows {
		d := &rows[i]
		title := set(prior.Tokens(d.Title))
		text := []string{d.Question, d.Context, d.Decision, d.Rationale, d.Consequences, d.SourcePath}
		for _, o := range d.Options {
			text = append(text, o.Title, o.Reason, o.Pros, o.Cons)
		}
		body := set(prior.Tokens(strings.Join(text, " ")))
		n := 0
		for _, w := range terms {
			if title[w] {
				n += 2
			} else if body[w] {
				n++
			}
		}
		if n > 0 {
			hits = append(hits, scored{*d, n})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	out := make([]store.DecisionRecord, len(hits))
	for i := range hits {
		out[i] = hits[i].row
	}
	return out
}

func set(words []string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

func decisionOf(d *store.DecisionRecord) gen.KnowledgeDecision {
	out := gen.KnowledgeDecision{
		Key: d.Key, Title: Clean(d.Title), Status: string(d.Status), Basis: gen.Basis(d.Basis),
		Statement: Clean(d.Decision), RationaleQuote: Clean(d.Rationale), Subsystem: d.Subsystem, SupersededBy: d.SupersededBy,
		Sources: []gen.KnowledgeSource{sourceOf(d)},
	}
	if out.Basis == "" {
		out.Basis = gen.BasisObserved
	}
	if !d.DecidedAt.IsZero() {
		out.DecidedAt = d.DecidedAt.UTC()
	}
	return out
}

func sourceOf(d *store.DecisionRecord) gen.KnowledgeSource {
	s := gen.KnowledgeSource{Line: int64(d.SourceLine)}
	if SafePath(d.SourcePath) {
		s.Path = d.SourcePath
	}
	if !d.DecidedCommit.IsZero() {
		s.Commit = d.DecidedCommit.String()
	}
	if !d.DecidedAt.IsZero() {
		s.Date = d.DecidedAt.UTC()
	}
	return s
}

func optionsOf(opts []store.DecisionOption) []gen.KnowledgeDecisionOption {
	var out []gen.KnowledgeDecisionOption
	for _, o := range opts {
		if t := Clean(o.Title); t != "" {
			out = append(out, gen.KnowledgeDecisionOption{Title: t, Outcome: cmp.Or(string(o.Outcome), "unknown"), Reason: Clean(o.Reason)})
		}
	}
	return out
}

// notBuilt is the error of an op whose store this plumbd has not built yet: it says so, never an empty answer.
func notBuilt(what string) error {
	return gen.NewApplicationError(gen.PlumbCodeUnavailable, "error.not_built",
		"This Plumb has no "+what+" for the repository yet: the index that holds them is not built. Re-index, or update Plumb.", true, nil)
}
