package judge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// setWatchOp is decisions.setWatch (decisions/dw-01-watches.md): a person switches a decision's watch on or off, or
// adds a watch of their own from a phrase. It writes only the person's override to the ledger (decision_tripwires:
// the row of a suggested watch, with its stable id, holds only the person's on/off choice); the suggested watches
// themselves stay in the index, derived at index time. The L2 pass is queued so the next checks use the new set.
func setWatchOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DecisionsSetWatchParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	if (p.WatchID == "") == (p.Phrase == "") {
		return nil, fmt.Errorf("%w: give either watch_id (a watch to switch) or phrase (a new watch), not both and not neither", gen.ErrInvalidParams)
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	_, snap, err := call.Scope(ctx, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	dr, ok := kit.As[store.DecisionReader](r.Index())
	if !ok {
		return nil, errors.New("judge: the repository's index does not read decisions")
	}
	if _, err := dr.Decision(ctx, snap.Key, p.Key); err != nil {
		return nil, err // an unknown or invisible decision is not_found
	}
	suggested, err := suggestedOf(ctx, r, snap.Key, p.Key)
	if err != nil {
		return nil, err
	}
	rows, err := watchRowsOf(ctx, call, r, p.Key)
	if err != nil {
		return nil, err
	}
	w, err := resolveWatch(r.ID().String(), &p, suggested, rows)
	if err != nil {
		return nil, err
	}
	js, err := judgments(call)
	if err != nil {
		return nil, err
	}
	var id store.JudgmentID
	err = js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		var err error
		id, err = tx.SetDecisionWatch(r.ID(), &store.DecisionWatchWrite{
			ID: w.ID, DecisionKey: p.Key, Kind: w.Kind, Pattern: w.Pattern, Enabled: p.On,
		})
		return err
	})
	if err != nil {
		return nil, storeError(err)
	}
	refresh(ctx, call, r)
	effect := "switched_off"
	if p.On {
		effect = "switched_on"
	}
	res := result(id, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetWatch, TargetID: w.ID, Effect: effect})
	return &gen.DecisionsSetWatchResult{Judgment: *res, Watch: gen.DecisionWatch{
		ID: w.ID, Text: w.Text, Kind: w.Kind, Pattern: w.Pattern, Source: gen.DecisionWatchSource(w.Source), On: p.On,
		Hits: []gen.TripwireHit{},
	}}, nil
}

// resolveWatch finds the watch the call names: by id among the suggested watches and the person's rows, or from the
// phrase (a person's own watch, or the suggested one that has the same words). An unknown id is not_found; a phrase
// that cannot be watched, or too many watches of the person's own, is invalid_params.
func resolveWatch(repoID string, p *gen.DecisionsSetWatchParams, suggested []tripwires.SuggestedWatch, rows []tripwires.Override) (tripwires.Watch, error) {
	isSuggested := map[string]bool{}
	for _, s := range suggested {
		isSuggested[s.ID] = true
	}
	source := func(id string) string {
		if isSuggested[id] {
			return tripwires.WatchSuggested
		}
		return tripwires.WatchPerson
	}
	if p.WatchID != "" {
		for _, s := range suggested {
			if s.ID == p.WatchID {
				return tripwires.Watch{ID: s.ID, DecisionKey: p.Key, Kind: s.Kind, Pattern: s.Pattern, Text: s.Text, Source: tripwires.WatchSuggested}, nil
			}
		}
		for _, o := range rows {
			if o.ID == p.WatchID {
				return tripwires.Watch{ID: o.ID, DecisionKey: p.Key, Kind: o.Kind, Pattern: o.Pattern,
					Text: tripwires.WatchText(o.Kind, o.Pattern), Source: source(o.ID)}, nil
			}
		}
		return tripwires.Watch{}, fmt.Errorf("%w: watch %s is not one of this decision's watches", store.ErrNotFound, p.WatchID)
	}
	kind, pattern, err := tripwires.FromPhrase(p.Phrase)
	if err != nil {
		return tripwires.Watch{}, fmt.Errorf("%w: phrase: it needs %d to %d characters", gen.ErrInvalidParams, tripwires.MinPhraseLen, tripwires.MaxPatternLen)
	}
	id := tripwires.WatchID(repoID, p.Key, kind, pattern)
	if !isSuggested[id] {
		own, known := 0, false
		for _, o := range rows {
			if !isSuggested[o.ID] {
				own++
				known = known || o.ID == id
			}
		}
		if !known && own >= tripwires.MaxPersonPerDecision {
			return tripwires.Watch{}, fmt.Errorf("%w: phrase: a decision can have %d watches of your own; remove one first", gen.ErrInvalidParams, tripwires.MaxPersonPerDecision)
		}
	}
	return tripwires.Watch{ID: id, DecisionKey: p.Key, Kind: kind, Pattern: strings.TrimSpace(pattern),
		Text: tripwires.WatchText(kind, pattern), Source: source(id)}, nil
}

// suggestedOf reads the suggested watches of one decision from the index (derived while indexing); none when the
// repository serves no index database or the snapshot was not derived yet.
func suggestedOf(ctx context.Context, r kit.Repo, snap store.SnapshotKey, key string) ([]tripwires.SuggestedWatch, error) {
	f, ok := r.(interface{ IndexFile() *files.IndexFile })
	if !ok {
		return nil, nil
	}
	v, err := recindex.NewViews(f.IndexFile().DB(), r.ID().String())
	if err != nil {
		return nil, err
	}
	recs, err := v.DecisionWatches(ctx, snap, []string{key})
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]tripwires.SuggestedWatch, len(recs))
	for i := range recs {
		out[i] = tripwires.SuggestedWatch{ID: recs[i].ID, DecisionKey: key, Kind: recs[i].Kind, Pattern: recs[i].Pattern,
			Text: recs[i].Text, Ordinal: recs[i].Ordinal}
	}
	return out, nil
}

// watchRowsOf reads the person's watch rows of one decision from the human ledger.
func watchRowsOf(ctx context.Context, call *kit.Call, r kit.Repo, key string) ([]tripwires.Override, error) {
	lr, ok := kit.As[store.LedgerSnapshotReader](call.Runtime.Ledger())
	if !ok {
		return nil, nil
	}
	ledger, err := lr.Snapshot(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	var out []tripwires.Override
	for _, t := range ledger.Human().Rows().DecisionTripwires {
		if t.DecisionKey == key {
			out = append(out, tripwires.Override{ID: t.ID, DecisionKey: key, Kind: t.Kind, Pattern: t.Pattern, Enabled: t.Enabled, At: t.At})
		}
	}
	return out, nil
}
