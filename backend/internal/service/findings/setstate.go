package findings

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// maxCovered bounds how many findings one judgment of a wider extent (document, docs like this) writes: the ledger
// takes one row per finding.
const maxCovered = 1000

// setStateOp is findings.setState: C, V, H, E, X or S on findings, written to the ledger as one judgment that sticks
// until the evidence changes (4.11). Human only. The findings must all be in one repository (one judgment id comes
// back). expected_evidence_hash is checked first: a finding whose evidence changed since the user saw it is a conflict
// and nothing is written.
func setStateOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.FindingsSetStateParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	if !store.FindingState(p.State).Valid() {
		return nil, fmt.Errorf("%w: state %q cannot be set", gen.ErrInvalidParams, p.State)
	}
	var (
		r       kit.Repo
		targets []*located
	)
	for _, id := range p.FindingIds {
		l, err := locate(ctx, call.Runtime, id)
		if err != nil {
			return nil, err
		}
		if r == nil {
			r = l.r
		} else if r.ID() != l.r.ID() {
			return nil, fmt.Errorf("%w: finding_ids span repositories %s and %s", gen.ErrInvalidParams, r.ID(), l.r.ID())
		}
		if want, ok := p.ExpectedEvidenceHash[id]; ok && want != l.rec.EvidenceHash {
			return nil, gen.NewApplicationError(gen.PlumbCodeConflict, "error.finding_changed",
				"Finding changed. Review again.", false, map[string]string{"finding_id": id})
		}
		targets = append(targets, l)
	}
	v, err := loadView(ctx, call.Runtime, r, targets[0].fr, targets[0].snap.Key)
	if err != nil {
		return nil, err
	}
	covered, err := related(ctx, &p, targets, v)
	if err != nil {
		return nil, err
	}
	var writes []store.FindingStateWrite
	var applied []gen.AppliedJudgment
	repoID := r.ID().String()
	seen := map[string]bool{}
	add := func(rec *store.FindingRecord, reason string) {
		if seen[rec.Fingerprint] {
			return
		}
		seen[rec.Fingerprint] = true
		writes = append(writes, store.FindingStateWrite{
			Fingerprint: v.ledgerKey(rec.Fingerprint), State: store.FindingState(p.State), Reason: reason,
			Extent: store.ExtentUntilChanged, EvidenceHash: rec.EvidenceHash,
		})
		applied = append(applied, gen.AppliedJudgment{
			TargetKind: gen.JudgmentTargetFinding, TargetID: makeID(repoID, rec.Fingerprint), State: gen.FindingState(p.State), Effect: "judged",
		})
	}
	for _, l := range targets {
		add(&l.rec, p.Reason)
	}
	for i := range covered {
		add(&covered[i], scopeReason(&p, &covered[i]))
	}
	js, err := judgments(call.Runtime)
	if err != nil {
		return nil, err
	}
	var id ids.ID
	if err := js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		var err error
		id, err = tx.SetFindingStates(r.ID(), writes)
		return err
	}); err != nil {
		return nil, storeError(err)
	}
	applied = append(applied, removedItems(ctx, r, targets, covered, gen.FindingState(p.State))...)
	refresh(ctx, call, r)
	return &gen.JudgmentResult{JudgmentID: id.String(), Applied: applied}, nil
}

// scopeReason is the reason stored with a finding the judgment covers beyond the ones named.
func scopeReason(p *gen.FindingsSetStateParams, rec *store.FindingRecord) string {
	if p.Extent == gen.JudgmentExtentDocsLikeThis {
		return "scope rule: " + rec.Rule.String() + " for docs like this"
	}
	return "scope rule: this document"
}

// related are the other open findings an extent beyond the item covers: those on the same documents, or of the same
// rules in the same snapshot. The ledger has no suppression writer (decisions/mp-13-adapter-findings-today.md), so
// the state asked for is written to each of them.
func related(ctx context.Context, p *gen.FindingsSetStateParams, targets []*located, v *view) ([]store.FindingRecord, error) {
	if p.Extent == gen.JudgmentExtentItem || p.Extent == "" {
		return nil, nil
	}
	named := map[string]bool{}
	docs := map[string]bool{}
	rules := map[string]bool{}
	for _, l := range targets {
		named[l.rec.Fingerprint] = true
		docs[l.rec.Subject.ID] = true
		rules[l.rec.Rule.String()] = true
	}
	t := targets[0]
	var out []store.FindingRecord
	err := eachFinding(ctx, t.fr, t.snap.Key, store.FindingFilter{}, func(rec *store.FindingRecord) error {
		if named[rec.Fingerprint] {
			return nil
		}
		if e := v.effectiveOf(rec); !open(e.State) {
			return nil
		}
		hit := p.Extent == gen.JudgmentExtentDocument && rec.Subject.Kind == engine.NodeDoc && docs[rec.Subject.ID] ||
			p.Extent == gen.JudgmentExtentDocsLikeThis && rules[rec.Rule.String()]
		if !hit {
			return nil
		}
		if len(out) == maxCovered {
			return fmt.Errorf("%w: the extent covers more than %d findings", gen.ErrInvalidParams, maxCovered)
		}
		out = append(out, *rec)
		return nil
	})
	return out, err
}

// removedItems lists the Today items the judgment takes out of the queue: the finding items of the judged findings
// when the new state is closed. They go when the L2 refresh runs; the result says so now.
func removedItems(ctx context.Context, r kit.Repo, targets []*located, covered []store.FindingRecord, state gen.FindingState) []gen.AppliedJudgment {
	if open(state) {
		return nil
	}
	snap, err := defaultSnapshot(ctx, r)
	if err != nil {
		return nil
	}
	fr, err := findingReader(r)
	if err != nil {
		return nil
	}
	queued := map[string]bool{}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		items, next, err := fr.AttentionItems(ctx, snap.Key, page)
		if err != nil {
			return nil
		}
		for i := range items {
			queued[items[i].ItemKey] = true
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	fps := map[string]bool{}
	for _, l := range targets {
		fps[l.rec.Fingerprint] = true
	}
	for i := range covered {
		fps[covered[i].Fingerprint] = true
	}
	var out []gen.AppliedJudgment
	for _, fp := range slices.Sorted(maps.Keys(fps)) {
		if key := findingKeyPrefix + fp; queued[key] {
			out = append(out, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetTodayItem, TargetID: makeID(r.ID().String(), key), Effect: "removed"})
		}
	}
	return out
}
