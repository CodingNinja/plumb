package lists

import (
	"context"
	"errors"

	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// maxWatches is how many watches decisions.get shows for one decision (the protocol's maxItems).
const maxWatches = 20

// suggestedWatches reads the watches Plumb suggested for the decisions `keys` in the snapshot, by decision key, in
// their derived order. They were worked out while indexing (decisions/dw-01-watches.md), so this is one indexed read.
// A repository without an index database, or a snapshot not derived yet, has none.
func suggestedWatches(ctx context.Context, r kit.Repo, snap store.SnapshotKey, keys []string) (map[string][]tripwires.SuggestedWatch, error) {
	out := map[string][]tripwires.SuggestedWatch{}
	v := viewReader(r)
	if v == nil || len(keys) == 0 {
		return out, nil
	}
	for len(keys) > 0 {
		n := min(len(keys), store.MaxDecisionWatchKeys)
		recs, err := v.DecisionWatches(ctx, snap, keys[:n])
		keys = keys[n:]
		if errors.Is(err, store.ErrNotFound) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		for i := range recs {
			w := &recs[i]
			out[w.DecisionKey] = append(out[w.DecisionKey], tripwires.SuggestedWatch{
				ID: w.ID, DecisionKey: w.DecisionKey, Kind: w.Kind, Pattern: w.Pattern, Text: w.Text, Ordinal: w.Ordinal,
			})
		}
	}
	return out, nil
}

// watchOverrides reads the person's watch rows of the human ledger by decision key (only the decisions in `only`
// when it is not nil). A runtime without a readable ledger has none.
func watchOverrides(ctx context.Context, call *kit.Call, r kit.Repo, only map[string]bool) (map[string][]tripwires.Override, error) {
	out := map[string][]tripwires.Override{}
	lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger())
	if !ok {
		return out, nil
	}
	ledger, err := lr.Snapshot(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	for _, t := range ledger.Human().Rows().DecisionTripwires {
		if only == nil || only[t.DecisionKey] {
			out[t.DecisionKey] = append(out[t.DecisionKey], tripwires.Override{
				ID: t.ID, DecisionKey: t.DecisionKey, Kind: t.Kind, Pattern: t.Pattern, Enabled: t.Enabled, At: t.At,
			})
		}
	}
	return out, nil
}

// decisionWatches lists the effective watches of the decision `key`: the suggested ones (on unless a person
// switched them off) and the person's own, each with where it matched. Watches that are off have no hits.
func decisionWatches(ctx context.Context, call *kit.Call, r kit.Repo, snap store.SnapshotKey, key string) ([]gen.DecisionWatch, error) {
	out := []gen.DecisionWatch{}
	sug, err := suggestedWatches(ctx, r, snap, []string{key})
	if err != nil {
		return nil, err
	}
	over, err := watchOverrides(ctx, call, r, map[string]bool{key: true})
	if err != nil {
		return nil, err
	}
	ws := tripwires.Effective(sug[key], over[key])
	if len(ws) > maxWatches {
		ws = ws[:maxWatches]
	}
	on := make([]gen.DecisionTripwire, 0, len(ws))
	for _, w := range ws {
		if w.On {
			on = append(on, gen.DecisionTripwire{ID: w.ID, Kind: w.Kind, Pattern: w.Pattern, Enabled: true, Hits: []gen.TripwireHit{}})
		}
	}
	if err := fillTripwireHits(ctx, r, snap, key, on); err != nil {
		return nil, err
	}
	hits := make(map[string]*gen.DecisionTripwire, len(on))
	for i := range on {
		hits[on[i].ID] = &on[i]
	}
	for _, w := range ws {
		dw := gen.DecisionWatch{
			ID: w.ID, Text: w.Text, Kind: w.Kind, Pattern: w.Pattern, Source: gen.DecisionWatchSource(w.Source), On: w.On,
			Hits: []gen.TripwireHit{},
		}
		if t := hits[w.ID]; t != nil {
			dw.HitCount, dw.Hits = t.HitCount, t.Hits
		}
		out = append(out, dw)
	}
	return out, nil
}

// effectiveWatchCounts counts, per decision of `keys`, the watches that are on (suggested ones a person has not
// switched off, and the person's own). It is two reads for the whole page, never one per row.
func effectiveWatchCounts(ctx context.Context, call *kit.Call, r kit.Repo, snap store.SnapshotKey, keys []string) (map[string]int64, error) {
	only := make(map[string]bool, len(keys))
	for _, k := range keys {
		only[k] = true
	}
	sug, err := suggestedWatches(ctx, r, snap, keys)
	if err != nil {
		return nil, err
	}
	over, err := watchOverrides(ctx, call, r, only)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for k := range only {
		for _, w := range tripwires.Effective(sug[k], over[k]) {
			if w.On {
				out[k]++
			}
		}
	}
	return out, nil
}
