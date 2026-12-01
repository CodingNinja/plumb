package judge

import (
	"context"
	"time"

	"plumb.app/backend/internal/engines/judged"
)

// Model is one judge: the on-device model, or a stronger one.
type Model interface {
	// ID names the model for provenance ("fm-26.4").
	ID() string
	// OnDevice reports that the model runs on this Mac, so no repository text leaves it.
	OnDevice() bool
	// Ready reports whether the model can answer now; reason is a judged.Wait* word when it can't.
	Ready(ctx context.Context) (ok bool, reason string)
	// Judge answers for one candidate (Instructions says what to answer).
	Judge(ctx context.Context, c *Candidate) (Answer, error)
}

// Policy is what a repository allows.
type Policy struct {
	// Off is true when AI checking is off: nothing is judged and candidates of untrusted rules wait.
	Off bool
	// Hosted allows a model that does not run on this Mac. It stays false until the PO answers the consent
	// question (design/ideas.finding-quality.md).
	Hosted bool
}

// Stage runs the judge over one run's candidates.
type Stage struct {
	Store Store
	// OnDevice is the default judge; Strong (optional) takes judged.StrongRules' candidates when allowed and ready.
	OnDevice, Strong Model
	Policy           Policy
	// Key is the per-rule precision; nil means judged.AnswerKey.
	Key map[string]judged.Precision
	// Now is the clock for JudgedAt; nil means time.Now.
	Now func() time.Time
}

// Item is one candidate after the stage.
type Item struct {
	Candidate Candidate
	Hash      string
	// Verdict is nil until a model has judged the candidate.
	Verdict *Verdict
	State   judged.State
	// Label and Help are the plain words shown with the candidate (judged.Label, judged.Help); Help is the
	// verdict's why when there is one.
	Label, Help string
}

// Report is the stage's output for one run: every item (the audit), and the reason the waiting ones wait.
type Report struct {
	Items []Item
	// WaitReason is a judged.Wait* word when any item waits, else "".
	WaitReason string
}

// Run judges cands. A candidate whose content hash has a stored verdict is never sent to a model again. The rest go
// to the chosen model when it is ready; when none is, a candidate of a rule trusted at 90% precision shows
// unchecked and the others wait. A model error leaves the candidate waiting (nothing is stored, so the next run
// asks again). Only a store error stops the run.
func (s *Stage) Run(ctx context.Context, cands []Candidate) (Report, error) {
	key := s.Key
	if key == nil {
		key = judged.AnswerKey
	}
	now := s.Now
	if now == nil {
		now = time.Now
	}
	ready := map[Model]readiness{}
	isReady := func(m Model) readiness {
		r, seen := ready[m]
		if !seen {
			r.ok, r.reason = m.Ready(ctx)
			if !r.ok && r.reason == "" {
				r.reason = judged.WaitModelNotReady
			}
			ready[m] = r
		}
		return r
	}
	var rep Report
	for i := range cands {
		c := &cands[i]
		it := Item{Candidate: *c, Hash: c.Hash()}
		v, found, err := s.Store.Get(ctx, it.Hash)
		if err != nil {
			return Report{}, err
		}
		if !found {
			m, reason := s.pick(c, isReady)
			if m != nil {
				a, jerr := m.Judge(ctx, c)
				if jerr == nil {
					checked, notes := Check(a, c)
					v = Verdict{Answer: checked, Hash: it.Hash, Rule: c.Rule, Model: m.ID(), OnDevice: m.OnDevice(),
						PromptVersion: PromptVersion, JudgedAt: now().UTC(), Notes: notes}
					if err := s.Store.Put(ctx, v); err != nil {
						return Report{}, err
					}
					found = true
				} else {
					reason = judged.WaitFailed
				}
			}
			if !found && rep.WaitReason == "" && !judged.TrustedRule(key, c.Rule) {
				rep.WaitReason = reason
			}
		}
		if found {
			it.Verdict = &v
			it.State = judged.StateFor(v.Outcome, true, false)
		} else {
			it.State = judged.StateFor("", false, judged.TrustedRule(key, c.Rule))
		}
		it.Label, it.Help = judged.Label(it.State), judged.Help(it.State)
		if it.Verdict != nil && it.Verdict.Why != "" {
			it.Help = it.Verdict.Why
		}
		rep.Items = append(rep.Items, it)
	}
	return rep, nil
}

// pick chooses the model for c: the strong one for judged.StrongRules when it is allowed (on this Mac, or hosted
// allowed) and ready, else the on-device one when ready. A model that is not on this Mac is never used while
// hosted is off. When none can run, reason says why.
func (s *Stage) pick(c *Candidate, ready func(Model) readiness) (Model, string) {
	if s.Policy.Off {
		return nil, judged.WaitAIOff
	}
	allowed := func(m Model) bool { return m != nil && (m.OnDevice() || s.Policy.Hosted) }
	if judged.NeedsStrongModel(c.Rule) && allowed(s.Strong) && ready(s.Strong).ok {
		return s.Strong, ""
	}
	if !allowed(s.OnDevice) {
		return nil, judged.WaitNoModel
	}
	if r := ready(s.OnDevice); !r.ok {
		return nil, r.reason
	}
	return s.OnDevice, ""
}

type readiness struct {
	ok     bool
	reason string
}

// Briefing is what may reach the Briefing: confirmed findings and those of trusted rules not yet checked.
func (r *Report) Briefing() []Item { return r.filter(judged.OnBriefing) }

// List is what the findings list shows: the Briefing's items and the "not sure" ones.
func (r *Report) List() []Item { return r.filter(judged.InList) }

// Audit is every item, the rejected and the waiting ones included.
func (r *Report) Audit() []Item { return r.Items }

// Waiting counts the items that wait for a verdict.
func (r *Report) Waiting() int {
	return len(r.filter(func(s judged.State) bool { return s == judged.Waiting }))
}

// Status is the plain sentence about what is still waiting ("" when nothing waits).
func (r *Report) Status() string { return judged.WaitingSentence(r.Waiting(), r.WaitReason) }

// NothingNeedsYou reports whether the app may say nothing needs the person: nothing to show and nothing waiting.
func (r *Report) NothingNeedsYou() bool { return len(r.List()) == 0 && r.Waiting() == 0 }

func (r *Report) filter(keep func(judged.State) bool) []Item {
	var out []Item
	for _, it := range r.Items {
		if keep(it.State) {
			out = append(out, it)
		}
	}
	return out
}
