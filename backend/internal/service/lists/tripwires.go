package lists

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"slices"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// Bounds of a decision's tripwire lookup (S10): a decision shows at most maxTripwires tripwires, each with its first
// maxTripwireHits matches, and the lookup reads at most tripwireFindingCap hit findings of that decision.
const (
	maxTripwires        = 20
	maxTripwireHits     = 5
	tripwireFindingCap  = 400
	tripwireFindingPage = 200
)

// decisionTripwires lists the tripwires a person switched on (or off) for the decision `key`, from the human ledger,
// and where each matched: the findings of rule decision.tripwire_hit@1 whose subject is the decision (the tripwires
// engine writes one per tripwire and file). Dependency and import hits are checked when a change or proposal arrives
// and are not stored, so "no hit" means none in the documents Plumb has read. A repository without a ledger or a
// findings store has no tripwires to show.
func decisionTripwires(ctx context.Context, call *kit.Call, r kit.Repo, snap store.SnapshotKey, key string) ([]gen.DecisionTripwire, error) {
	out := []gen.DecisionTripwire{}
	lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger())
	if !ok {
		return out, nil
	}
	ledger, err := lr.Snapshot(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	for _, t := range ledger.Human().Rows().DecisionTripwires {
		if t.DecisionKey == key && len(out) < maxTripwires {
			out = append(out, gen.DecisionTripwire{ID: t.ID, Kind: t.Kind, Pattern: t.Pattern, Enabled: t.Enabled, Hits: []gen.TripwireHit{}})
		}
	}
	if err := fillTripwireHits(ctx, r, snap, key, out); err != nil {
		return nil, err
	}
	return out, nil
}

// fillTripwireHits fills the hit counts and first hits of out (by tripwire id) from the findings of rule
// decision.tripwire_hit@1 whose subject is the decision `key`. A repository without a findings store leaves them empty.
func fillTripwireHits(ctx context.Context, r kit.Repo, snap store.SnapshotKey, key string, out []gen.DecisionTripwire) error {
	if len(out) == 0 {
		return nil
	}
	fr, ok := kit.As[store.FindingReader](r.Index())
	if !ok {
		return nil
	}
	byID := map[string]*gen.DecisionTripwire{}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	filter := store.FindingFilter{Rules: []string{tripwires.RuleTripwireHit.String()}, SubjectKind: engine.NodeDecision, SubjectID: key}
	seen := 0
	page := store.Page{Limit: tripwireFindingPage}
	for seen < tripwireFindingCap {
		recs, next, err := fr.Findings(ctx, snap, filter, page)
		if err != nil {
			return err
		}
		for i := range recs {
			seen++
			for _, ev := range recs[i].Evidence {
				var d struct {
					Tripwire string    `json:"tripwire"`
					Source   string    `json:"source"`
					Since    string    `json:"since"`    // dg-02: after, uncommitted, unchecked, undated
					AddedAt  time.Time `json:"added_at"` // RFC 3339; zero when absent
				}
				if len(ev.Detail) == 0 || json.Unmarshal(ev.Detail, &d) != nil || ev.Path == "" {
					continue
				}
				t := byID[d.Tripwire]
				if t == nil {
					continue
				}
				t.HitCount++
				t.Hits = append(t.Hits, gen.TripwireHit{Path: ev.Path, Line: int64(ev.StartLine), Source: d.Source, Excerpt: ev.Excerpt,
					Since: d.Since, AddedAt: d.AddedAt})
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	for i := range out {
		slices.SortStableFunc(out[i].Hits, func(a, b gen.TripwireHit) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
		})
		if len(out[i].Hits) > maxTripwireHits {
			out[i].Hits = out[i].Hits[:maxTripwireHits]
		}
	}
	return nil
}
