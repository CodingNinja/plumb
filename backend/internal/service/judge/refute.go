package judge

import (
	"context"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// refutationOp is refutations.record: the statement is stored as refuted so agents are not told it again. The
// claim id is stored as given; claims themselves arrive with M5.
func refutationOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.RefutationsRecordParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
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
		id, err = tx.RecordRefutation(r.ID(), &store.RefutationWrite{
			Subject: p.Subject, Predicate: p.Predicate, Object: p.Object, Reason: p.Reason,
			CorrectStatement: p.CorrectStatement, ClaimID: p.ClaimID,
		})
		return err
	})
	if err != nil {
		return nil, storeError(err)
	}
	refresh(ctx, call, r)
	return result(id, gen.AppliedJudgment{TargetKind: gen.JudgmentTargetRefutation, TargetID: id.String(), Effect: "refuted"}), nil
}
