package freshness

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"plumb.app/backend/internal/engines/engine"
)

// ErrInput reports an input Score cannot score (an unknown dependency kind or tier).
var ErrInput = errors.New("freshness: invalid input")

// scored is one present dependency with its weight and drift.
type scored struct {
	dep    *Dependency
	weight float64
	drift  float64
}

// penalties are the five penalties, unrounded.
type penalties struct {
	churn, missing, links, related, age float64
}

func (p penalties) sum() float64 { return p.churn + p.missing + p.links + p.related + p.age }

// Score computes the freshness of one document (§10.6). It is a pure function of in: the same input gives the
// same Result, byte for byte.
func Score(in *Input) (Result, error) {
	res := Result{Baseline: in.Baseline}
	res.AgeDays, res.FutureCommits = age(in)
	if reason := exemptReason(in); reason != "" {
		res.Band = BandExempt
		return finish(in, &res, &explanation{Band: string(BandExempt), Reason: reason}, nil)
	}
	if len(in.Dependencies) == 0 && in.Links == 0 {
		res.Band = BandUnknown
		return finish(in, &res, &explanation{Band: string(BandUnknown), Reason: "no dependencies and no links"}, nil)
	}
	present, missing, err := split(in.Dependencies)
	if err != nil {
		return Result{}, err
	}
	var sumW, sumWD float64
	for _, s := range present {
		sumW += s.weight
		sumWD += s.weight * s.drift
	}
	churn := 0.0
	if sumW > 0 {
		churn = sumWD / sumW
	}
	related := relatedDocs(in.Linked)
	var missingDirect, missingStructural int
	for _, d := range missing {
		if d.Lockfile || d.Tier != engine.Structural {
			missingDirect++
		} else {
			missingStructural++
		}
	}
	p := penalties{
		churn:   ChurnPoints * churn,
		missing: min(MissingCap, MissingDirectPoints*float64(missingDirect)+MissingStructuralPoints*float64(missingStructural)),
		links:   min(LinksCap, BrokenLinkPoints*float64(in.BrokenLinks)+BrokenAnchorPoints*float64(in.BrokenAnchors)),
		related: min(RelatedCap, RelatedPoints*float64(len(related))),
		age:     AgePoints * (1 - math.Exp2(-res.AgeDays/HalfLife(in.Intent))) * (AgeFloor + AgeChurnShare*churn),
	}
	score := int(math.Round(math.Max(0, math.Min(ScoreMax, ScoreMax-p.sum()))))
	res.Score = &score
	res.Band = band(score)
	e := &explanation{Score: res.Score, Band: string(res.Band)}
	e.Signals = signals(in, &res, &p, churn, present, missing, related)
	var cand *engine.Candidate
	if res.Band == BandStale {
		c, err := candidate(in, &res, e.Signals, present, missing)
		if err != nil {
			return Result{}, err
		}
		cand = &c
	}
	return finish(in, &res, e, cand)
}

// finish fills the parts of the explanation every band shares, encodes it and sets the candidate.
func finish(in *Input, res *Result, e *explanation, cand *engine.Candidate) (Result, error) {
	e.Rule = RuleFreshness.String()
	e.Baseline = baselineJSON(&res.Baseline, res.AgeDays, res.FutureCommits)
	e.NotConsidered = append([]string{notConsideredSemantic}, in.NotConsidered...)
	if in.Validity != nil {
		e.Validity = &validityJSON{State: in.Validity.State, Reason: in.Validity.Reason}
	}
	b, err := encode(e)
	if err != nil {
		return Result{}, err
	}
	res.Explanation = b
	res.Candidate = cand
	return *res, nil
}

// age returns t in days (clamped at 0) and the number of changes ignored for P_age because they are dated more
// than FutureCommitSlackMs after as_of (§10.17).
func age(in *Input) (days float64, future int) {
	if !in.Baseline.HasTime {
		return 0, 0
	}
	limit := in.AsOf + FutureCommitSlackMs
	ref, ok := in.Baseline.AtMs, true
	if ref > limit {
		future, ok = 1, false
		for _, at := range in.EarlierChangesMs {
			if at > limit {
				future++
				continue
			}
			ref, ok = at, true
			break
		}
	}
	if !ok {
		return 0, future
	}
	return math.Max(0, float64(in.AsOf-ref)/MsPerDay), future
}

// exemptReason returns why the document is exempt, or "" when it is scored.
func exemptReason(in *Input) string {
	switch {
	case in.PastSnapshot:
		return "past snapshot"
	case slices.Contains(exemptIntents, in.Intent):
		return "intent " + in.Intent
	case slices.Contains(exemptLifecycles, in.Lifecycle):
		return "lifecycle " + in.Lifecycle
	case slices.Contains(exemptStates, in.HumanState):
		return "marked " + in.HumanState + " by a person"
	default:
		return ""
	}
}

// split separates the present dependencies, with their weight and drift, from the missing ones.
func split(deps []Dependency) (present []scored, missing []*Dependency, err error) {
	for i := range deps {
		d := &deps[i]
		w, err := weight(d)
		if err != nil {
			return nil, nil, err
		}
		if d.Missing {
			missing = append(missing, d)
			continue
		}
		dd, err := drift(d)
		if err != nil {
			return nil, nil, err
		}
		present = append(present, scored{dep: d, weight: w, drift: dd})
	}
	return present, missing, nil
}

func weight(d *Dependency) (float64, error) {
	switch {
	case d.Lockfile:
		return WeightLockfile, nil
	case d.Tier == engine.Direct:
		return WeightDirect, nil
	case d.Tier == engine.Structural:
		return WeightStructural, nil
	default:
		return 0, fmt.Errorf("%w: dependency %s has tier %q (semantic edges are never scored)", ErrInput, d.ID, d.Tier.String())
	}
}

// drift returns δ ∈ [0, 1] of a present dependency (§10.6).
func drift(d *Dependency) (float64, error) {
	switch d.Kind {
	case DepFile:
		return fileDrift(&d.File), nil
	case DepSymbol:
		switch d.Symbol {
		case SymbolSame:
			return 0, nil
		case SymbolBody:
			return DriftSymbolBody, nil
		case SymbolSignature:
			return DriftSymbolSignature, nil
		case SymbolUnextracted:
			return fileDrift(&d.File), nil
		}
	case DepFact, DepConfigKey:
		if d.ValueChanged {
			return DriftValueChanged, nil
		}
		return 0, nil
	}
	return 0, fmt.Errorf("%w: dependency %s has kind %q / symbol change %d", ErrInput, d.ID, d.Kind, d.Symbol)
}

func fileDrift(f *FileChange) float64 {
	if f.Unsized {
		return DriftUnsized
	}
	delta := float64(f.Added + f.Deleted)
	if delta <= 0 {
		return 0
	}
	return math.Min(1, delta/math.Max(FileDriftMinLines, FileDriftBaselineShare*float64(f.BaselineLines)))
}

// relatedDocs returns the linked documents that count for P_related, by path.
func relatedDocs(linked []LinkedDoc) []LinkedDoc {
	var out []LinkedDoc
	for _, l := range linked {
		if l.Superseded || (l.SectionsTotal > 0 && float64(l.SectionsChanged) >= RelatedSectionShare*float64(l.SectionsTotal)) {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(a, b LinkedDoc) int { return cmp.Compare(a.Path, b.Path) })
	return slices.CompactFunc(out, func(a, b LinkedDoc) bool { return a.Path == b.Path })
}

func band(score int) Band {
	switch {
	case score >= FreshMin:
		return BandFresh
	case score >= DriftingMin:
		return BandDrifting
	default:
		return BandStale
	}
}

// topDrifted returns the drifted dependencies the churn signal lists: highest weighted drift first, then drift,
// then label.
func topDrifted(present []scored) []scored {
	var out []scored
	for _, s := range present {
		if s.drift > 0 {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b scored) int {
		return cmp.Or(cmp.Compare(b.weight*b.drift, a.weight*a.drift), cmp.Compare(b.drift, a.drift),
			cmp.Compare(a.dep.Label, b.dep.Label), cmp.Compare(a.dep.ID, b.dep.ID))
	})
	return out
}

// sortedMissing returns the missing dependencies by label, then id.
func sortedMissing(missing []*Dependency) []*Dependency {
	out := slices.Clone(missing)
	slices.SortStableFunc(out, func(a, b *Dependency) int { return cmp.Or(cmp.Compare(a.Label, b.Label), cmp.Compare(a.ID, b.ID)) })
	return out
}
