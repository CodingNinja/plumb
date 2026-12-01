package scores

import (
	"encoding/json/v2"
	"math"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// explanation is doc_scores.explanation: the engines' JSON merged by the store under the key of each column group.
type explanation struct {
	Freshness *freshnessJSON `json:"freshness"`
	Validity  *validityJSON  `json:"validity"`
	Authority *authorityJSON `json:"authority"`
}

// freshnessJSON is the §10.6 explanation (engines/freshness).
type freshnessJSON struct {
	Rule     string `json:"rule"`
	Baseline struct {
		Kind   string `json:"kind"`
		Commit string `json:"commit"`
		Date   string `json:"date"`
	} `json:"baseline"`
	Reason  string `json:"reason"`
	Signals []struct {
		ID     string  `json:"id"`
		Points float64 `json:"points"`
		Detail string  `json:"detail"`
		Top    []struct {
			Path   string `json:"path"`
			Symbol string `json:"symbol"`
			Key    string `json:"key"`
		} `json:"top"`
	} `json:"signals"`
	NotConsidered []string `json:"not_considered"`
}

// validityJSON is the explanation of the validity engine (engines/validity).
type validityJSON struct {
	Reason       string `json:"reason"`
	Verification *struct {
		ID     string `json:"id"`
		Commit string `json:"commit"`
		AtMs   int64  `json:"at_ms"`
	} `json:"verification"`
	Mismatches []struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	} `json:"mismatches"`
}

// authorityJSON is the explanation of the authority engine (engines/authority).
type authorityJSON struct {
	Terms []struct {
		Name   string  `json:"name"`
		Points float64 `json:"points"`
		Detail string  `json:"detail"`
	} `json:"terms"`
}

// parseExplanation reads the stored JSON; an unreadable or empty one is no explanation (the columns still stand).
func parseExplanation(s string) explanation {
	var e explanation
	if s == "" || json.Unmarshal([]byte(s), &e) != nil {
		return explanation{}
	}
	return e
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// freshnessOf builds the freshness popover of one document from its stored row. The band is the stored band; the
// score, contributions, baseline and "not considered" list come from the explanation when it holds them.
func freshnessOf(rec *store.DocScoreRecord, ex *freshnessJSON) gen.FreshnessInfo {
	info := gen.FreshnessInfo{
		Band: gen.FreshnessBand(rec.Band), Contributions: []gen.FreshnessContribution{}, Unscored: []gen.UnscoredSignal{},
		NotConsidered: []string{},
	}
	if !info.Band.Known() {
		info.Band = gen.FreshnessBandUnknown
	}
	if ex == nil {
		return info
	}
	info.TopReason = ex.Reason
	var sum, top float64
	for i := range ex.Signals {
		s := &ex.Signals[i]
		sum += s.Points
		sig := gen.FreshnessSignal(s.ID)
		if !sig.Known() || len(info.Contributions) == 10 {
			continue
		}
		c := gen.FreshnessContribution{Signal: sig, Points: s.Points, Detail: s.Detail, Evidence: []gen.EvidenceRef{}}
		for _, t := range s.Top {
			switch {
			case t.Path != "" && len(c.Evidence) < 20:
				c.Evidence = append(c.Evidence, gen.EvidenceRef{Kind: gen.EvidenceKindFile, Label: t.Path, Basis: gen.BasisObserved, Path: t.Path})
			case t.Symbol != "" && len(c.Evidence) < 20:
				c.Evidence = append(c.Evidence, gen.EvidenceRef{Kind: gen.EvidenceKindSymbol, Label: t.Symbol, Basis: gen.BasisObserved, Symbol: t.Symbol})
			}
		}
		info.Contributions = append(info.Contributions, c)
		if s.Points > top && info.TopReason == "" {
			top, info.TopReason = s.Points, s.Detail
		}
	}
	if rec.Freshness != nil && ex.Rule != "" {
		info.Score = &gen.FreshnessScore{Value: int64(*rec.Freshness), Raw: max(0, round2(100-sum)), Rule: ex.Rule}
	}
	if k := gen.BaselineKind(ex.Baseline.Kind); k.Known() {
		b := gen.FreshnessBaseline{Kind: k, Commit: rec.BaselineCommit.String(), AgeDays: int64(math.Round(rec.AgeDays))}
		if rec.BaselineCommit.IsZero() {
			b.Commit = ex.Baseline.Commit
		}
		if t, err := time.Parse(time.DateOnly, ex.Baseline.Date); err == nil {
			b.At = t.UTC()
		}
		info.Baseline = &b
	}
	if ex.NotConsidered != nil {
		info.NotConsidered = ex.NotConsidered
	}
	return info
}

// validityBasis is how the state is known: a judged verification is a human's word, a broken dependency is observed.
func validityBasis(s gen.ValidityState) gen.Basis {
	switch s {
	case gen.ValidityStateVerifiedCurrent, gen.ValidityStateDrifted:
		return gen.BasisJudged
	case gen.ValidityStateEvidenceBroken:
		return gen.BasisObserved
	case gen.ValidityStateSuspectedInaccurate:
		return gen.BasisHypothesis
	default:
		return gen.BasisUnknown
	}
}

// validityOf builds the validity seal from the stored row. The verification stamp is added by the caller.
func validityOf(rec *store.DocScoreRecord, ex *validityJSON) gen.ValidityInfo {
	state := gen.ValidityState(rec.Validity)
	if !state.Known() {
		state = gen.ValidityStateUnknown
	}
	info := gen.ValidityInfo{State: state, Basis: validityBasis(state)}
	if ex != nil {
		info.Reason = ex.Reason
		info.Diverged = int64(len(ex.Mismatches))
	}
	return info
}

// whyOf turns the authority terms into the "why" lines: each line's weight is its share of the points moved.
func whyOf(ex *authorityJSON) []gen.EvidenceLine {
	why := []gen.EvidenceLine{}
	if ex == nil {
		return why
	}
	var total float64
	for _, t := range ex.Terms {
		total += math.Abs(t.Points)
	}
	for _, t := range ex.Terms {
		if len(why) == 20 {
			break
		}
		text := t.Detail
		if text == "" {
			text = t.Name
		}
		l := gen.EvidenceLine{Basis: gen.BasisInferred, Text: text, Evidence: []gen.EvidenceRef{}}
		if total > 0 {
			l.Weight = round2(math.Abs(t.Points) / total)
		}
		why = append(why, l)
	}
	return why
}
