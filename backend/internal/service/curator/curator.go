// Package curator is the AI curator job (design/ideas.ai-curator.md, ac-07): it takes the links Plumb is not sure
// of (the attributions attribution.Decide marks "not sure", or shows by a thin margin), asks AI for the right answer
// with quoted evidence, and stores what comes back as suggestions for the "Check Plumb's Guesses" screen. Nothing it
// stores is applied: a person accepts each suggestion, and only that writes the curation file.
//
// AI suggests, evidence decides, a person confirms:
//   - Two tiers, both behind the intelligence router: attribution.triage (fast, the on-device model) goes first, and
//     only what it cannot settle goes on to attribution.review (deep, the stronger provider).
//   - Batches are per system, never per document, so the cost grows with the number of systems.
//   - A suggestion counts only with quotes that pass the evidence validator (intelligence) and only when the shared
//     rule (attribution.Decide, Source AI) lets it through; otherwise it is dropped or stays "not sure".
//   - "Not sure" is a valid answer and is kept as "not sure".
//
// Guardrails: the job's only inputs are a Source of attributions and the router, and its only output is the
// suggestion Store. It holds nothing that can change settings, turn checks off, write the ledger or write the
// curation file. A suggestion that clears a problem by removing the thing ("no summary", "belongs to no system") is
// flagged for the person to look at, never accepted quietly.
package curator

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core/attribution"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/intelligence"
)

// Item is one attribution Plumb made, with what the AI may choose from and look at.
type Item struct {
	// System is the group the item is batched under; zero for links not tied to a system yet.
	System attribution.Ref
	// Guess is Plumb's own attribution (Source heuristic).
	Guess attribution.Attribution
	// Candidates are the answers the AI may pick; Guess.Target is always among them.
	Candidates []attribution.Ref
	// Evidence is what the AI may read and quote.
	Evidence []Excerpt
}

// Excerpt is one piece of repository text an item rests on.
type Excerpt struct {
	Ref  string // "doc:<uid>#S3"
	Hash string // content hash of the source (part of the AI input hash)
	Text string
}

// Source lists a repository's attributions (the engines that make them, ac-03 / ac-06).
type Source interface {
	Attributions(ctx context.Context, repoID string) ([]Item, error)
}

// Router is the part of the intelligence router the job uses (*intelligence.Router).
type Router interface {
	Enqueue(ctx context.Context, in *intelligence.Input, prio intelligence.Priority) (intelligence.Enqueued, error)
	Results(ctx context.Context, repoID string, subj intelligence.Subject) ([]intelligence.SubjectView, error)
}

// Store keeps the suggestions of a repository for the review screen.
type Store interface {
	Save(ctx context.Context, repoID string, s []Suggestion) error
}

// Verdict is what a suggestion proposes.
type Verdict string

// The verdicts.
const (
	// Change: a different answer is right (Target), or none (Target nil; flagged FlagRemoves).
	Change Verdict = "change"
	// Confirm: Plumb's guess is right.
	Confirm Verdict = "confirm"
	// NotSure: the AI looked and the evidence doesn't settle it. It stays "not sure".
	NotSure Verdict = "not_sure"
)

// FlagRemoves marks a suggestion that clears a problem by taking something away; the screen asks the person to look.
const FlagRemoves = "removes"

// Suggestion is one AI answer for the review screen. It is never applied by the job.
type Suggestion struct {
	// ID is stable per link: kind and subject.
	ID      string           `json:"id"`
	Kind    attribution.Kind `json:"kind"`
	System  attribution.Ref  `json:"system"`
	Subject attribution.Ref  `json:"subject"`
	// Shows is what Plumb shows now, in plain words ("Not sure which document describes Weather.").
	Shows string `json:"shows"`
	// Guess is Plumb's own guess, when it had one.
	Guess   *attribution.Ref `json:"guess,omitempty"`
	Verdict Verdict          `json:"verdict"`
	// Target is the AI's answer; nil on NotSure and on a Change to "none".
	Target     *attribution.Ref       `json:"target,omitempty"`
	Confidence float64                `json:"confidence"`
	Evidence   []attribution.Evidence `json:"evidence,omitempty"`
	// Why is the AI's reasoning (plain text), or, for a NotSure, why it is not sure.
	Why   string   `json:"why,omitempty"`
	Flags []string `json:"flags,omitempty"`
	// Note says, in plain words, what a flag means for the person.
	Note string `json:"note,omitempty"`
	// Task, Provider and Model are where the answer came from; MadeBy is always "ai".
	Task      intelligence.TaskID `json:"task"`
	Provider  string              `json:"provider,omitempty"`
	Model     string              `json:"model,omitempty"`
	OnDevice  bool                `json:"on_device"`
	MadeBy    attribution.Source  `json:"made_by"`
	CreatedAt time.Time           `json:"created_at"`
}

// Report is what one Run did, for the activity line ("Plumb checked 12 guesses: 5 suggestions, 3 not sure, 4 still
// with the AI").
type Report struct {
	Items       int // shaky attributions looked at
	Batches     int // AI inputs (triage and review)
	Suggestions int // Change or Confirm suggestions stored
	NotSure     int // answers that stay "not sure"
	Escalated   int // items triage handed to the stronger tier
	Pending     int // items still waiting for an AI answer (run again later)
	Dropped     int // answers the evidence check threw away
	Flagged     int // suggestions flagged FlagRemoves
	// Waiting says why nothing could run ("ai_off", "no_worker"); empty when the AI is available.
	Waiting string
}

// Curator is the job.
type Curator struct {
	src    Source
	router Router
	store  Store
	clock  clock.Clock
	// Priority of the AI jobs; the tasks' default (backfill) when negative.
	Priority intelligence.Priority
	// LowMargin widens "not sure": a shown guess whose margin is under its bar's MinMargin plus this is checked too.
	LowMargin float64
}

// New returns the job. A nil clock is the system clock.
func New(src Source, router Router, store Store, clk clock.Clock) *Curator {
	if clk == nil {
		clk = clock.System{}
	}
	return &Curator{src: src, router: router, store: store, clock: clk, Priority: -1, LowMargin: 0.10}
}

// Run checks a repository's shaky attributions once. AI answers arrive later: Run queues what is not answered yet
// and stores what is, so calling it again (after the AI has run) collects the rest. The stored list is replaced
// with every suggestion settled so far.
func (c *Curator) Run(ctx context.Context, repoID string) (Report, error) {
	var rep Report
	all, err := c.src.Attributions(ctx, repoID)
	if err != nil {
		return rep, err
	}
	items := c.shaky(all)
	rep.Items = len(items)
	var out []Suggestion
	for _, group := range batches(items) {
		triage, err := c.ask(ctx, repoID, intelligence.TaskAttributionTriage, group, &rep)
		if err != nil {
			return rep, err
		}
		if triage == nil {
			rep.Pending += len(group)
			continue
		}
		var rest []Item
		for i, it := range group {
			s, settled := c.suggest(it, triage.answers[i], triage, &rep)
			if settled {
				out = append(out, s)
			} else {
				rest = append(rest, it)
			}
		}
		rep.Escalated += len(rest)
		for _, sub := range batches(rest) {
			review, err := c.ask(ctx, repoID, intelligence.TaskAttributionReview, sub, &rep)
			if err != nil {
				return rep, err
			}
			if review == nil {
				rep.Pending += len(sub)
				continue
			}
			for i, it := range sub {
				a, ok := review.answers[i]
				if !ok {
					continue // dropped by the evidence check, or never answered: it stays as Plumb shows it
				}
				if s, settled := c.suggest(it, a, review, &rep); settled {
					out = append(out, s)
				} else {
					out = append(out, c.notSure(it, a, review, ""))
					rep.NotSure++
				}
			}
		}
	}
	for _, s := range out {
		switch s.Verdict {
		case Change, Confirm:
			rep.Suggestions++
		}
		if slices.Contains(s.Flags, FlagRemoves) {
			rep.Flagged++
		}
	}
	return rep, c.store.Save(ctx, repoID, out)
}

// shaky keeps the attributions worth a second look, in a stable order: a heuristic or AI guess the shared rule
// calls "not sure", or shows by a thin margin. A person's choice is never second-guessed.
func (c *Curator) shaky(all []Item) []Item {
	var out []Item
	for _, it := range all {
		if it.Guess.Source == attribution.Person || len(it.Evidence) == 0 {
			continue
		}
		d := attribution.Decide(it.Guess)
		bar, _ := attribution.BarFor(it.Guess.Kind)
		thin := d.Verdict == attribution.Show && it.Guess.Margin < bar.MinMargin+c.LowMargin
		if d.Verdict != attribution.NotSure && !thin {
			continue
		}
		if t := it.Guess.Target; t.ID != "" && !slices.ContainsFunc(it.Candidates, func(r attribution.Ref) bool { return r.ID == t.ID }) {
			it.Candidates = append([]attribution.Ref{t}, it.Candidates...)
		}
		out = append(out, it)
	}
	slices.SortStableFunc(out, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.System.ID, b.System.ID), cmp.Compare(a.Guess.Kind, b.Guess.Kind), cmp.Compare(a.Guess.Subject.ID, b.Guess.Subject.ID))
	})
	return out
}

// batches splits items (sorted by system) into AI batches: one system per batch, at most AttributionMaxItems items
// and AttributionMaxEvidence evidence each.
func batches(items []Item) [][]Item {
	var out [][]Item
	var cur []Item
	ev := 0
	for _, it := range items {
		n := min(len(it.Evidence), maxExcerpts)
		if len(cur) > 0 && (cur[0].System.ID != it.System.ID || len(cur) >= intelligence.AttributionMaxItems || ev+n > intelligence.AttributionMaxEvidence) {
			out, cur, ev = append(out, cur), nil, 0
		}
		cur = append(cur, it)
		ev += n
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// maxExcerpts is how many excerpts of one item go to the AI.
const maxExcerpts = 6

// answered is one batch's AI result: answers by item position, and where they came from.
type answered struct {
	in      *intelligence.Input
	answers map[int]intelligence.AttributionAnswer
	res     *intelligence.Result
}

// input builds the AI input of one batch.
func input(repoID string, task intelligence.TaskID, group []Item) (*intelligence.Input, error) {
	sys := group[0].System
	p := intelligence.AttributionPayload{Group: sys.Name}
	in := &intelligence.Input{Task: task, RepoID: repoID}
	pos := map[string]int{}
	for _, it := range group {
		item := intelligence.AttributionItem{Kind: string(it.Guess.Kind), SubjectID: it.Guess.Subject.ID,
			Subject: label(it.Guess.Subject), Current: it.Guess.Target.ID}
		for _, c := range it.Candidates {
			item.Candidates = append(item.Candidates, intelligence.AttributionCandidate{ID: c.ID, Name: c.Name})
		}
		for _, e := range it.Evidence[:min(len(it.Evidence), maxExcerpts)] {
			i, ok := pos[e.Ref+"\x1f"+e.Text]
			if !ok {
				i = len(in.Evidence)
				pos[e.Ref+"\x1f"+e.Text] = i
				in.Evidence = append(in.Evidence, intelligence.Evidence{Ref: e.Ref, Hash: e.Hash, Text: e.Text})
			}
			item.Evidence = append(item.Evidence, i)
		}
		p.Items = append(p.Items, item)
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	in.Payload = b
	// The subject is the system (and the batch's first link when a system needs several batches), so each batch
	// keeps its own answer.
	id := sys.ID
	if id == "" {
		id = "unsorted"
	}
	in.Subject = intelligence.Subject{Kind: "system", ID: id + "#" + string(group[0].Guess.Kind) + ":" + group[0].Guess.Subject.ID}
	return in, nil
}

// ask returns the batch's answer when the AI has given one, nil while it is queued or the AI is off. An answer the
// router refused (the output did not match the task at all) counts as answered with nothing, so it is not asked
// again and again.
func (c *Curator) ask(ctx context.Context, repoID string, task intelligence.TaskID, group []Item, rep *Report) (*answered, error) {
	in, err := input(repoID, task, group)
	if err != nil {
		return nil, err
	}
	rep.Batches++
	hash := in.Hash()
	views, err := c.router.Results(ctx, repoID, in.Subject)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.Task != task || v.InputHash != hash {
			continue
		}
		switch {
		case v.Result != nil && v.Result.Status == intelligence.StatusOK:
			return parse(in, v.Result, rep)
		case v.Route == intelligence.RouteQueued:
			return nil, nil
		case v.Route == intelligence.RouteSkipped && v.SkipReason != intelligence.SkipNoWorker && v.SkipReason != intelligence.SkipAIOff:
			return &answered{in: in, answers: map[int]intelligence.AttributionAnswer{}, res: v.Result}, nil
		}
	}
	e, err := c.router.Enqueue(ctx, in, c.Priority)
	if err != nil {
		return nil, err
	}
	switch e.Route {
	case intelligence.RouteCache:
		return parse(in, e.Result, rep)
	case intelligence.RouteSkipped:
		rep.Waiting = e.SkipReason
	}
	return nil, nil
}

// parse reads a stored answer; the answers the evidence check threw away count as dropped.
func parse(in *intelligence.Input, res *intelligence.Result, rep *Report) (*answered, error) {
	rep.Dropped += res.Dropped
	var out intelligence.AttributionReview
	if err := json.Unmarshal(res.Output, &out); err != nil {
		return nil, fmt.Errorf("curator: stored answer: %w", err)
	}
	a := &answered{in: in, answers: map[int]intelligence.AttributionAnswer{}, res: res}
	for _, x := range out.Answers {
		a.answers[x.Item] = x
	}
	return a, nil
}

// suggest turns one validated answer into a suggestion. settled is false when the item must go on (triage) or stay
// "not sure" (review): no answer, "not sure" or "escalate", or an answer the shared rule does not let through.
func (c *Curator) suggest(it Item, a intelligence.AttributionAnswer, from *answered, rep *Report) (Suggestion, bool) {
	if a.Verdict != intelligence.AttributionChange && a.Verdict != intelligence.AttributionConfirm {
		return Suggestion{}, false
	}
	ev := evidence(from.in, a.Quotes)
	if len(ev) == 0 { // the validator keeps none without a quote; this only guards a hand-made answer
		rep.Dropped++
		return Suggestion{}, false
	}
	var target *attribution.Ref
	if a.Target != "" {
		i := slices.IndexFunc(it.Candidates, func(r attribution.Ref) bool { return r.ID == a.Target })
		if i < 0 {
			rep.Dropped++
			return Suggestion{}, false
		}
		t := it.Candidates[i]
		target = &t
	}
	if d := decideAI(it, target, a.Confidence, ev); d.Verdict != attribution.Show {
		return Suggestion{}, false
	}
	s := c.base(it, from)
	s.Verdict, s.Target, s.Confidence, s.Evidence, s.Why = Change, target, a.Confidence, ev, a.Reasoning
	if a.Verdict == intelligence.AttributionConfirm {
		s.Verdict = Confirm
	}
	if target == nil && it.Guess.Target.ID != "" {
		s.Flags = []string{FlagRemoves}
		s.Note = "This would fix the problem by taking something away. Check the quoted words before you accept it."
	}
	return s, true
}

// decideAI is the shared rule for the AI's answer (Source AI, one answer so Margin = Confidence). A "none" answer
// has no target, which the rule reads as "not sure"; its quotes and bar are checked against a stand-in target.
func decideAI(it Item, target *attribution.Ref, conf float64, ev []attribution.Evidence) attribution.Decision {
	t := attribution.Ref{ID: "none", Name: "none"}
	if target != nil {
		t = *target
	}
	return attribution.Decide(attribution.Attribution{Kind: it.Guess.Kind, Subject: it.Guess.Subject, Target: t,
		Confidence: conf, Margin: conf, Evidence: ev, Source: attribution.AI})
}

// notSure is the record of an item the AI looked at and could not settle.
func (c *Curator) notSure(it Item, a intelligence.AttributionAnswer, from *answered, why string) Suggestion {
	s := c.base(it, from)
	s.Verdict = NotSure
	switch {
	case why != "":
		s.Why = why
	case a.Verdict == intelligence.AttributionNotSure:
		s.Why = cmp.Or(a.Reasoning, "The AI looked and the documents don't settle it.")
	default:
		s.Why = "The AI's answer wasn't strong enough to suggest."
		var target *attribution.Ref
		if i := slices.IndexFunc(it.Candidates, func(r attribution.Ref) bool { return r.ID == a.Target }); i >= 0 {
			target = &it.Candidates[i]
		}
		if d := decideAI(it, target, a.Confidence, evidence(from.in, a.Quotes)); d.Why != "" {
			s.Why = d.Why
		}
	}
	return s
}

func (c *Curator) base(it Item, from *answered) Suggestion {
	s := Suggestion{ID: string(it.Guess.Kind) + "|" + it.Guess.Subject.ID, Kind: it.Guess.Kind, System: it.System,
		Subject: it.Guess.Subject, Task: from.in.Task, MadeBy: attribution.AI, CreatedAt: c.clock.Now().UTC()}
	d := attribution.Decide(it.Guess)
	s.Shows = d.Reason
	if d.Verdict == attribution.Show && d.Target != nil {
		s.Shows = label(*d.Target)
	}
	if it.Guess.Target.ID != "" {
		g := it.Guess.Target
		s.Guess = &g
	}
	if from.res != nil {
		s.Provider, s.Model, s.OnDevice = from.res.Provider, from.res.ModelID, from.res.OnDevice
	}
	return s
}

// evidence turns validated quotes into attribution evidence (the quote and the text it is in).
func evidence(in *intelligence.Input, qs []intelligence.AttributionQuote) []attribution.Evidence {
	var out []attribution.Evidence
	for _, q := range qs {
		if q.Evidence < 0 || q.Evidence >= len(in.Evidence) {
			continue
		}
		e := in.Evidence[q.Evidence]
		out = append(out, attribution.Evidence{Ref: e.Ref, Quote: q.Quote, Text: e.Text})
	}
	return out
}

func label(r attribution.Ref) string {
	if n := strings.TrimSpace(r.Name); n != "" {
		return n
	}
	return r.ID
}
