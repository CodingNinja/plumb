package lists

import (
	"context"
	"encoding/json/v2"
	"errors"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// Bounds of the lookups the designed screens need beside a page (S10): a lookup never reads more than this, so a huge
// repository costs a bounded read per call.
const (
	lookupPage    = 200  // rows per store page of a lookup
	lookupPages   = 10   // pages a title lookup reads at most (2,000 systems or decisions)
	memberLimit   = 200  // documents of one system listed
	memberScan    = 1000 // members of one system read to pick them from
	knowledgeCap  = 200  // decisions and ideas listed under one system
	supersedeScan = 5    // pages of decisions scanned for "what did this replace"
	chainLimit    = 10   // longest chain of "replaced by"
)

// wantedSystems is the set of non-empty system keys of n rows.
func wantedSystems(n int, key func(int) string) map[string]bool {
	want := map[string]bool{}
	for i := range n {
		if k := key(i); k != "" {
			want[k] = true
		}
	}
	return want
}

// systemTitles maps each wanted system key to its title. It reads the snapshot's systems in key order and stops when
// every wanted key was found or the bound is reached; a key it did not find has no entry (the row shows no title).
func systemTitles(ctx context.Context, r kit.Repo, snap store.SnapshotKey, want map[string]bool) (map[string]string, error) {
	titles := map[string]string{}
	if len(want) == 0 {
		return titles, nil
	}
	sr, err := subsystemReader(r)
	if err != nil {
		return nil, err
	}
	page := store.Page{Limit: lookupPage}
	for range lookupPages {
		recs, next, err := sr.Subsystems(ctx, snap, page)
		if err != nil {
			return nil, err
		}
		for i := range recs {
			if want[recs[i].Key] {
				titles[recs[i].Key] = recs[i].Title
			}
		}
		if next == "" || len(titles) == len(want) {
			break
		}
		page.Cursor = next
	}
	return titles, nil
}

// decisionTitle is the title of the visible decision key; "" when key is empty or the decision is not visible. seen
// caches the answers of one call.
func decisionTitle(ctx context.Context, dr store.DecisionReader, snap store.SnapshotKey, key string, seen map[string]string) string {
	if key == "" {
		return ""
	}
	if t, ok := seen[key]; ok {
		return t
	}
	seen[key] = ""
	if rec, err := dr.Decision(ctx, snap, key); err == nil {
		seen[key] = rec.Title
	}
	return seen[key]
}

func knowledgeRef(key, title, status string) gen.KnowledgeRef {
	return gen.KnowledgeRef{Key: key, Title: title, Status: status}
}

// assumptions reads the decisions.assumptions column (JSON [{text, evidence_ids, state}]); an empty or unreadable
// value gives none, and an assumption without text is dropped.
func assumptions(raw string) []gen.DecisionAssumption {
	out := []gen.DecisionAssumption{}
	if raw == "" {
		return out
	}
	var in []struct {
		Text   string   `json:"text"`
		Kind   string   `json:"kind"`
		Points []string `json:"points"`
		State  string   `json:"state"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return out
	}
	for _, a := range in {
		if a.Text == "" {
			continue
		}
		if a.State == "" {
			a.State = "unknown"
		}
		if a.Kind == "" {
			a.Kind = "assumption"
		}
		out = append(out, gen.DecisionAssumption{Text: a.Text, Kind: a.Kind, Points: a.Points, State: a.State})
	}
	return out
}

func decisionOptions(in []store.DecisionOption) []gen.DecisionOptionRow {
	out := make([]gen.DecisionOptionRow, len(in))
	for i, o := range in {
		out[i] = gen.DecisionOptionRow{Title: o.Title, Outcome: string(o.Outcome), Pros: o.Pros, Cons: o.Cons, Reason: o.Reason}
	}
	return out
}

// decisionsGetOp: one decision, its options, what it replaced and what replaced it.
func decisionsGetOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DecisionsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	dr, err := decisionReader(r)
	if err != nil {
		return nil, err
	}
	rec, err := dr.Decision(ctx, snap.Key, p.Key)
	if err != nil {
		return nil, err
	}
	titles, err := systemTitles(ctx, r, snap.Key, wantedSystems(1, func(int) string { return rec.Subsystem }))
	if err != nil {
		return nil, err
	}
	supersedes, err := replacedBy(ctx, dr, snap.Key, p.Key)
	if err != nil {
		return nil, err
	}
	wires, err := decisionTripwires(ctx, call, r, snap.Key, p.Key)
	if err != nil {
		return nil, err
	}
	watches, err := decisionWatches(ctx, call, r, snap.Key, p.Key)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.DecisionsGetResult{
		Decision:    decisionRow(&rec, titles[rec.Subsystem]),
		Options:     decisionOptions(rec.Options),
		Assumptions: assumptions(rec.Assumptions),
		Supersedes:  supersedes,
		ReplacedBy:  replacementChain(ctx, dr, snap.Key, &rec),
		Tripwires:   wires,
		Watches:     watches,
		Meta:        meta,
	}, nil
}

// replacedBy lists the visible decisions whose superseded_by is key: what the decision replaced. It reads at most
// supersedeScan pages of decisions (1,000), as the store has no index on the column.
func replacedBy(ctx context.Context, dr store.DecisionReader, snap store.SnapshotKey, key string) ([]gen.KnowledgeRef, error) {
	out := []gen.KnowledgeRef{}
	page := store.Page{Limit: lookupPage}
	for range supersedeScan {
		recs, next, err := dr.Visible(ctx, snap, store.DecisionFilter{}, page)
		if err != nil {
			return nil, err
		}
		for i := range recs {
			if recs[i].SupersededBy == key && recs[i].Key != key {
				out = append(out, knowledgeRef(recs[i].Key, recs[i].Title, string(recs[i].Status)))
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return out, nil
}

// replacementChain follows superseded_by from the decision: what replaced it, then what replaced that, nearest first.
// It stops at a decision that is not visible, at a loop and after chainLimit steps.
func replacementChain(ctx context.Context, dr store.DecisionReader, snap store.SnapshotKey, from *store.DecisionRecord) []gen.KnowledgeRef {
	out := []gen.KnowledgeRef{}
	seen := map[string]bool{from.Key: true}
	next := from.SupersededBy
	for len(out) < chainLimit && next != "" && !seen[next] {
		seen[next] = true
		rec, err := dr.Decision(ctx, snap, next)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				return out
			}
			break
		}
		out = append(out, knowledgeRef(rec.Key, rec.Title, string(rec.Status)))
		next = rec.SupersededBy
	}
	return out
}
