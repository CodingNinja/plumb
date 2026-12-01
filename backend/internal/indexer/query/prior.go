package query

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"

	"plumb.app/backend/internal/engines/prior"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/index"
)

// PriorAlternative is one option of a rejected decision, named so the agent sees what was tried instead.
type PriorAlternative struct {
	Title   string
	Outcome string
	Reason  string
}

// PriorSource says where a prior decision or idea is written down.
type PriorSource struct {
	Path   string
	Line   int
	Commit string
	Date   time.Time
}

// PriorMatch is one prior rejection that a proposal resembles (§10.10, the PriorMatch of check_prior_decisions).
type PriorMatch struct {
	Key string
	// Kind is "decision", "option" (a rejected or deferred option of a decision that otherwise stands; Key is the
	// decision's key) or "idea".
	Kind string
	// Title and Status are the original's: for an option, its own title and outcome (rejected or deferred).
	Title, Status string
	// Score is the normalised similarity, 0..1 (prior.Rank).
	Score float64
	// Tripwire is the pattern that hit, if any.
	Tripwire string
	// Reasoning is the original reasoning, Alternatives its options, RevisitWhen the condition to look again.
	Reasoning    string
	Alternatives []PriorAlternative
	RevisitWhen  string
	Sources      []PriorSource
	// MatchBasis is always prior.MatchBasis: retrieval, never a verdict.
	MatchBasis string
}

// CheckPriorDecisions ranks the proposal text (and the paths it touches) against the prior decisions of the default
// snapshot and returns at most three matches: the rejected, deferred, superseded or reverted decisions, the rejected
// or deferred options of every other decision, and the rejected, abandoned or deferred ideas. It never reads fts
// tables (S2): the bounded corpus is ranked in memory. An empty result means none found.
func (s *Service) CheckPriorDecisions(ctx context.Context, text string, paths []string) ([]PriorMatch, error) {
	x, err := s.d.Files.Index(ctx, s.d.RepoID)
	if err != nil {
		return nil, fmt.Errorf("query: open index: %w", err)
	}
	ds, err := index.NewDecisions(x.DB(), s.d.RepoID.String())
	if err != nil {
		return nil, err
	}
	return checkPrior(ctx, ds, s.d.Default, text, paths)
}

// priorOption is one rejected or deferred option of a decision that stands, ranked on its own.
type priorOption struct {
	decision *store.DecisionRecord
	option   store.DecisionOption
}

// checkPrior is the prior-decision check. A decision that exists only in the repository's documents is a prior
// decision, whatever registered it:
//   - a rejected, deferred, superseded or reverted decision is ranked by its title and text;
//   - every rejected or deferred option of every other decision is ranked on its own, by its name and reason;
//   - an idea is ranked by its title and text, unless it repeats an option of a decision already in the corpus.
//
// Besides the similarity, the proposal (with its dependencies) is checked for the subjects of every rejected or
// deferred option, as the decision watches name them (tripwires.Suggest: a well-known package, an import path, a
// file glob or a distinctive name such as "Dagster" or "TimescaleDB"), leaving out everyday words (prior.Ordinary).
// A proposal that names such a subject reaches that option (or, for a decision turned down as a whole, the
// decision) even when the rest of its words are new.
func checkPrior(ctx context.Context, r store.DecisionReader, key store.SnapshotKey, text string, paths []string) ([]PriorMatch, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	c, err := r.PriorCorpus(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("query: prior corpus: %w", err)
	}
	docs := make([]prior.Doc, 0, len(c.Decisions)+len(c.Weighed)+len(c.Ideas))
	dec := make(map[string]store.DecisionRecord, len(c.Decisions))
	opt := map[string]priorOption{}
	ide := make(map[string]store.IdeaRecord, len(c.Ideas))
	// optionTitles are the option titles of each decision in the corpus, to leave out the ideas that repeat them.
	optionTitles := map[string]map[string]bool{}
	var subjects []tripwires.Tripwire
	watch := func(docKey string, o *store.DecisionOption) {
		for _, s := range tripwires.Suggest(tripwires.Option{DecisionKey: docKey, Title: o.Title, Outcome: string(o.Outcome), SubjectTokens: o.SubjectTokens}) {
			if prior.Ordinary(s.Pattern) {
				continue
			}
			subjects = append(subjects, tripwires.Tripwire{
				ID: docKey + "\x00" + strconv.Itoa(len(subjects)), DecisionKey: docKey, Kind: s.Kind, Pattern: s.Pattern, Enabled: true,
			})
		}
	}
	remember := func(d *store.DecisionRecord) {
		ts := map[string]bool{}
		for _, o := range d.Options {
			ts[titleKey(o.Title)] = true
		}
		optionTitles[d.Key] = ts
	}
	for _, d := range c.Decisions {
		if _, dup := dec[d.Key]; dup {
			continue
		}
		dec[d.Key] = d
		remember(&d)
		var b strings.Builder
		for _, f := range []string{d.Question, d.Context, d.Decision, d.Consequences, d.Rationale} {
			b.WriteString(f + " ")
		}
		for i := range d.Options {
			o := &d.Options[i]
			b.WriteString(o.Title + " " + o.Reason + " " + o.Cons + " ")
			if turnedDown(o.Outcome) {
				watch(d.Key, o)
			}
		}
		docs = append(docs, prior.Doc{Key: d.Key, Title: d.Title, Text: b.String()})
	}
	for i := range c.Weighed {
		d := &c.Weighed[i]
		if _, dup := dec[d.Key]; dup || optionTitles[d.Key] != nil {
			continue
		}
		remember(d)
		for n, o := range d.Options {
			if !turnedDown(o.Outcome) {
				continue
			}
			k := d.Key + "#option-" + strconv.Itoa(n+1)
			opt[k] = priorOption{decision: d, option: o}
			docs = append(docs, prior.Doc{Key: k, Title: o.Title, Text: o.Reason + " " + o.Cons})
			watch(k, &o)
		}
	}
	for _, i := range c.Ideas {
		if _, dup := dec[i.Key]; dup {
			continue
		}
		if _, dup := ide[i.Key]; dup {
			continue
		}
		if optionTitles[i.RelatedDecision][titleKey(i.Title)] {
			continue // the option itself is in the corpus
		}
		ide[i.Key] = i
		docs = append(docs, prior.Doc{Key: i.Key, Title: i.Title, Text: strings.Join([]string{i.Summary, i.Reasoning, i.WhyNot, i.RevisitWhen}, " ")})
	}
	hits := map[string]string{}
	for _, h := range tripwires.Check(subjects, &tripwires.Sources{
		Texts: []tripwires.Text{{Source: tripwires.SourceProposal, Body: text}}, Paths: paths,
	}) {
		if _, ok := hits[h.DecisionKey]; !ok {
			hits[h.DecisionKey] = h.Pattern
		}
	}
	var out []PriorMatch
	for _, rk := range prior.Rank(prior.Query{Text: text, Paths: paths}, docs, hits) {
		m := PriorMatch{Key: rk.Key, Score: rk.Score, Tripwire: rk.Tripwire, MatchBasis: prior.MatchBasis}
		if d, ok := dec[rk.Key]; ok {
			m.Kind, m.Title, m.Status = "decision", d.Title, string(d.Status)
			m.Reasoning = firstNonEmpty(d.Rationale, d.Decision, d.Context)
			for _, o := range d.Options {
				if m.Reasoning == "" || o.Outcome == store.OptionRejected && o.Reason != "" && d.Rationale == "" {
					m.Reasoning = firstNonEmpty(o.Reason, m.Reasoning)
				}
			}
			m.Alternatives = alternativesOf(&d)
			m.Sources = decisionSources(&d)
		} else if o, ok := opt[rk.Key]; ok {
			m.Key, m.Kind, m.Title, m.Status = o.decision.Key, "option", o.option.Title, string(o.option.Outcome)
			m.Reasoning = firstNonEmpty(o.option.Reason, o.option.Cons, o.decision.Rationale, o.decision.Decision)
			m.Alternatives = alternativesOf(o.decision)
			m.Sources = decisionSources(o.decision)
		} else if i, ok := ide[rk.Key]; ok {
			m.Kind, m.Title, m.Status = "idea", i.Title, string(i.Status)
			m.Reasoning = firstNonEmpty(i.WhyNot, i.Reasoning, i.Summary)
			m.RevisitWhen = i.RevisitWhen
			m.Sources = []PriorSource{{Line: i.SourceLine, Commit: commitStr(i.SourceCommit)}}
		}
		out = append(out, m)
	}
	return out, nil
}

// turnedDown reports whether an option outcome makes the option a prior decision: rejected or deferred.
func turnedDown(o store.OptionOutcome) bool {
	return o == store.OptionRejected || o == store.OptionDeferred
}

// titleKey is a title compared without case or surrounding space.
func titleKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func alternativesOf(d *store.DecisionRecord) []PriorAlternative {
	var out []PriorAlternative
	for _, o := range d.Options {
		out = append(out, PriorAlternative{Title: o.Title, Outcome: string(o.Outcome), Reason: o.Reason})
	}
	return out
}

func decisionSources(d *store.DecisionRecord) []PriorSource {
	return []PriorSource{{Path: d.SourcePath, Line: d.SourceLine, Commit: commitStr(d.DecidedCommit), Date: d.DecidedAt}}
}

func commitStr(o core.ObjectID) string {
	if o.IsZero() {
		return ""
	}
	return o.String()
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}
