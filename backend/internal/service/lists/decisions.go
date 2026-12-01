package lists

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func decisionsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DecisionsListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	f := store.DecisionFilter{}
	for _, s := range p.Statuses {
		st := store.DecisionStatus(s)
		if !st.Valid() {
			return nil, fmt.Errorf("%w: statuses: unknown decision status %q", gen.ErrInvalidParams, s)
		}
		f.Statuses = append(f.Statuses, st)
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	dr, err := decisionReader(r)
	if err != nil {
		return nil, err
	}
	recs, next, err := dr.Visible(ctx, snap.Key, f, page)
	if err != nil {
		return nil, err
	}
	titles, err := systemTitles(ctx, r, snap.Key, wantedSystems(len(recs), func(i int) string { return recs[i].Subsystem }))
	if err != nil {
		return nil, err
	}
	rows := make([]gen.DecisionRow, len(recs))
	for i := range recs {
		rows[i] = decisionRow(&recs[i], titles[recs[i].Subsystem])
	}
	addReplacerTitles(ctx, dr, snap.Key, recs, rows)
	addAssumptionCounts(recs, rows)
	addTripwireCounts(ctx, call, r, snap.Key, rows)
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.DecisionsListResult{Decisions: rows, NextCursor: call.Next(next), Meta: meta}, nil
}

func decisionRow(d *store.DecisionRecord, systemTitle string) gen.DecisionRow {
	return gen.DecisionRow{
		SourceDocUID: d.SourceDocID, SubsystemTitle: systemTitle,
		Key: d.Key, Title: d.Title, Status: string(d.Status), SourceKind: string(d.SourceKind), Basis: gen.Basis(d.Basis),
		Question: d.Question, DecidedAt: d.DecidedAt, DecidedCommit: d.DecidedCommit.String(),
		SourcePath: d.SourcePath, SourceLine: int64(d.SourceLine),
		Context: d.Context, Decision: d.Decision, Consequences: d.Consequences, Rationale: d.Rationale,
		SupersededBy: d.SupersededBy, Subsystem: d.Subsystem,
	}
}

// maxReplacerLookups bounds the decisions read one by one to name the decision that replaced another when the
// replacing one is not on the page.
const maxReplacerLookups = 50

// addReplacerTitles fills SupersededByTitle of the replaced decisions: from the page when the replacing decision is on
// it, else one read each (at most maxReplacerLookups). A replacer that is not in the snapshot leaves the title absent,
// and the client then says only that it was replaced.
func addReplacerTitles(ctx context.Context, dr store.DecisionReader, snap store.SnapshotKey, recs []store.DecisionRecord, rows []gen.DecisionRow) {
	titles := make(map[string]string, len(recs))
	for i := range recs {
		titles[recs[i].Key] = recs[i].Title
	}
	lookups := 0
	for i := range rows {
		key := rows[i].SupersededBy
		if key == "" {
			continue
		}
		t, known := titles[key]
		if !known && lookups < maxReplacerLookups {
			lookups++
			if d, err := dr.Decision(ctx, snap, key); err == nil {
				t = d.Title
			} else if !errors.Is(err, store.ErrNotFound) {
				continue
			}
			titles[key] = t
		}
		rows[i].SupersededByTitle = t
	}
}

// addAssumptionCounts fills AssumptionsHeld and AssumptionsChanged from the assumptions Plumb checked while deriving.
func addAssumptionCounts(recs []store.DecisionRecord, rows []gen.DecisionRow) {
	for i := range recs {
		if recs[i].Assumptions == "" {
			continue
		}
		for _, a := range assumptions(recs[i].Assumptions) {
			switch a.State {
			case "holds":
				rows[i].AssumptionsHeld++
			case "changed":
				rows[i].AssumptionsChanged++
			}
		}
	}
}

// Bounds of the per-row tripwire count (S10): at most tripwireCountCap hit findings are read, in pages.
const tripwireCountCap = 2000

// addTripwireCounts fills TripwiresSet (the watches that are on for each decision: those Plumb suggested that a person
// has not switched off, and those a person added; decisions/dw-01-watches.md)
// and TripwireHits (how many findings of rule decision.tripwire_hit@1 name each as their subject; the tripwires engine
// writes one per enabled tripwire and file). One pass over the ledger rows and one over the hit findings of the
// snapshot, never one query per row. When either cannot be read the counts stay absent, which the card shows as
// "nothing watches this yet" rather than as a claim (the page of the decision still lists what exists).
func addTripwireCounts(ctx context.Context, call *kit.Call, r kit.Repo, snap store.SnapshotKey, rows []gen.DecisionRow) {
	if len(rows) == 0 {
		return
	}
	onPage := make(map[string]bool, len(rows))
	for i := range rows {
		onPage[rows[i].Key] = true
	}
	keys := make([]string, 0, len(onPage))
	for k := range onPage {
		keys = append(keys, k)
	}
	set, err := effectiveWatchCounts(ctx, call, r, snap, keys)
	if err != nil {
		set = map[string]int64{}
	}
	hits := map[string]int64{}
	if len(set) > 0 {
		if fr, ok := kit.As[store.FindingReader](r.Index()); ok {
			filter := store.FindingFilter{Rules: []string{tripwires.RuleTripwireHit.String()}}
			page := store.Page{Limit: tripwireFindingPage}
			complete := false
			for seen := 0; seen < tripwireCountCap; {
				recs, next, err := fr.Findings(ctx, snap, filter, page)
				if err != nil {
					break
				}
				for i := range recs {
					seen++
					if recs[i].Subject.Kind == engine.NodeDecision && set[recs[i].Subject.ID] > 0 {
						hits[recs[i].Subject.ID]++
					}
				}
				if next == "" {
					complete = true
					break
				}
				page.Cursor = next
			}
			if !complete {
				// The scan stopped early (many watches are on, so many hit findings): a decision with no hit counted
				// yet is asked for itself, one read each for the page, so "Still holds" is never claimed for a
				// decision that has a hit. Its count then says "at least one".
				for k := range set {
					if hits[k] > 0 {
						continue
					}
					one := store.FindingFilter{Rules: filter.Rules, SubjectKind: engine.NodeDecision, SubjectID: k}
					if recs, _, err := fr.Findings(ctx, snap, one, store.Page{Limit: 1}); err == nil && len(recs) > 0 {
						hits[k] = 1
					}
				}
			}
		}
	}
	for i := range rows {
		rows[i].TripwiresSet = set[rows[i].Key]
		rows[i].TripwireHits = hits[rows[i].Key]
	}
}
