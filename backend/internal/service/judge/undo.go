package judge

import (
	"context"
	"fmt"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// undoOp is judgments.undo: it restores what the judgment replaced, whatever its kind. There is no undo deadline
// (the demo has none either, APP_DESIGN 4.11), so the result carries no undo_until. A judgment a later one has
// changed, or one already undone, is a conflict.
func undoOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.JudgmentsUndoParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	id, err := ids.Parse(p.JudgmentID)
	if err != nil {
		return nil, fmt.Errorf("%w: judgment_id: %w", gen.ErrInvalidParams, err)
	}
	js, err := judgments(call)
	if err != nil {
		return nil, err
	}
	j, err := js.Judgment(ctx, id)
	if err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, j.Repo.String())
	if err != nil {
		return nil, err
	}
	if err := js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error { return tx.Undo(id) }); err != nil {
		return nil, storeError(err)
	}
	refresh(ctx, call, r)
	return result(id, gen.AppliedJudgment{TargetKind: targetOf(j.Kind), TargetID: id.String(), Effect: "undone"}), nil
}

// targetOf is the protocol's target kind of a judgment kind.
func targetOf(k store.JudgmentKind) gen.JudgmentTarget {
	switch k {
	case store.JudgmentAttention:
		return gen.JudgmentTargetTodayItem
	case store.JudgmentDocOverride:
		return gen.JudgmentTargetDocument
	case store.JudgmentVerification:
		return gen.JudgmentTargetVerification
	case store.JudgmentRefutation:
		return gen.JudgmentTargetRefutation
	case store.JudgmentDecisionWatch:
		return gen.JudgmentTargetWatch
	default:
		return gen.JudgmentTargetFinding
	}
}
