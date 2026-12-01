package proposals

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// maxPendingScan bounds the pending proposals one count reads (the rate limit keeps far fewer in 30 days).
const maxPendingScan = 2000

// review is one human review call: the repository and the ledger.
type review struct {
	call *kit.Call
	r    kit.Repo
	l    ledgerDB
}

func openReview(ctx context.Context, call *kit.Call, repoID string) (*review, error) {
	r, err := call.Runtime.Repo(ctx, repoID)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	l, err := ledgerOf(call)
	if err != nil {
		return nil, err
	}
	return &review{call: call, r: r, l: l}, nil
}

func (v *review) meta(ctx context.Context) (gen.ResultMeta, error) {
	snap, err := kit.ResolveScope(ctx, v.r, gen.Scope{RepoID: v.r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return gen.ResultMeta{}, err
	}
	return kit.MetaOf(ctx, v.r, &snap)
}

// wire is r as the app shows it; withPatch adds the diff to copy.
func (v *review) wire(r *row, withPatch bool) gen.Proposal {
	f := fitOf(r)
	status, note := effective(r, &f, v.call.Runtime.Clock().Now())
	pl := r.Payload
	out := gen.Proposal{
		ProposalID: r.ID, Kind: r.Kind, Status: status, StatusNote: note, Title: pl.Title,
		Rationale: pl.Rationale, Body: pl.Body, Path: r.TargetPath, RelatedPaths: pl.RelatedPaths,
		ClientName: r.ClientName, SessionID: r.SessionID, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt,
		DecisionReason: r.Reason, AppliesCleanly: f.applies, AuthorityWarnings: nonNil(r.AuthorityWarnings),
		PriorMatches: nonNil(r.PriorMatches), RefutedMatches: nonNil(pl.RefutedMatches),
		CanApply:  status == gen.ProposalStatusPending && r.Kind == gen.ProposalKindChange && f.applies,
		CanAccept: status == gen.ProposalStatusPending && r.Kind != gen.ProposalKindChange,
		CanUndo:   v.canUndo(r),
	}
	out.Options, out.ChosenOptionID, out.OwnWords = wireOptions(pl.Options), pl.ChosenOptionID, ownWordsOf(pl)
	if withPatch && r.Kind == gen.ProposalKindChange {
		if pl.NewContent != nil {
			out.Patch = unifiedDiff(r.TargetPath, string(f.current), *pl.NewContent)
		} else {
			out.Patch = pl.Patch
		}
	}
	return out
}

func listOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	pg, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	v, err := openReview(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	created, after, err := decodeCursor(pg.Cursor)
	if err != nil {
		return nil, err
	}
	res := &gen.ProposalsListResult{Proposals: []gen.Proposal{}}
	limit := pg.Limit
	var last *row
	// Read stored rows in batches and keep those whose effective status the filter wants, until the page is full.
	for scanned := 0; len(res.Proposals) < limit && scanned < maxPendingScan; {
		rows, err := v.l.page(ctx, v.r.ID().String(), created, after, limit+1)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			scanned++
			w := v.wire(r, false)
			if len(p.Statuses) == 0 || slices.Contains(p.Statuses, w.Status) {
				if len(res.Proposals) == limit {
					res.NextCursor = call.Next(encodeCursor(last))
					break
				}
				res.Proposals = append(res.Proposals, w)
			}
			last = r
			created, after = ms(r.CreatedAt), r.ID
		}
		if len(rows) <= limit || res.NextCursor != "" {
			break
		}
		if scanned >= maxPendingScan && last != nil {
			res.NextCursor = call.Next(encodeCursor(last)) // more may follow: the client reads on
		}
	}
	if res.Pending, err = v.pending(ctx); err != nil {
		return nil, err
	}
	if res.Meta, err = v.meta(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

// pending counts the proposals that wait for review now (effective status pending).
func (v *review) pending(ctx context.Context) (int64, error) {
	var n int64
	var created int64
	var after string
	for scanned := 0; scanned < maxPendingScan; {
		rows, err := v.l.page(ctx, v.r.ID().String(), created, after, 200)
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			scanned++
			created, after = ms(r.CreatedAt), r.ID
			if r.Status != gen.ProposalStatusPending {
				continue
			}
			if now := v.call.Runtime.Clock().Now(); now.Sub(r.CreatedAt) > expireAfter {
				return n, nil // older ones are expired too
			}
			f := fitOf(r)
			if s, _ := effective(r, &f, v.call.Runtime.Clock().Now()); s == gen.ProposalStatusPending {
				n++
			}
		}
		if len(rows) < 200 {
			break
		}
	}
	return n, nil
}

func encodeCursor(r *row) store.Cursor {
	if r == nil {
		return ""
	}
	return store.Cursor(strconv.FormatInt(ms(r.CreatedAt), 10) + "/" + r.ID)
}

func decodeCursor(c store.Cursor) (int64, string, error) {
	if c == "" {
		return 0, "", nil
	}
	a, b, ok := strings.Cut(string(c), "/")
	n, err := strconv.ParseInt(a, 10, 64)
	if !ok || err != nil || b == "" {
		return 0, "", fmt.Errorf("%w: proposals cursor", store.ErrInvalidCursor)
	}
	return n, b, nil
}

func getOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsGetParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	v, err := openReview(ctx, call, p.RepoID)
	if err != nil {
		return nil, err
	}
	r, err := v.row(ctx, p.ProposalID)
	if err != nil {
		return nil, err
	}
	res := &gen.ProposalResult{Proposal: v.wire(r, true)}
	if res.Meta, err = v.meta(ctx); err != nil {
		return nil, err
	}
	return res, nil
}

func (v *review) row(ctx context.Context, id string) (*row, error) {
	r, err := v.l.get(ctx, v.r.ID().String(), id)
	if errors.Is(err, errNotFound) {
		return nil, fmt.Errorf("%w: proposal %s", store.ErrNotFound, id)
	}
	return r, err
}

// humanActor is the store actor of a user principal; only a person reviews (agents propose, never change truth).
func humanActor(p *gen.Principal) (actor.Actor, error) {
	if p == nil || p.Kind != gen.PrincipalKindUser {
		return actor.Actor{}, fmt.Errorf("%w: only a person reviews proposals", dispatch.ErrForbidden)
	}
	return actor.Actor{Org: actor.OrgID(p.OrgID), Subject: actor.SubjectID(p.SubjectID), Kind: actor.Human}, nil
}

// reviewable are the stored statuses a person may still decide on.
var reviewable = []gen.ProposalStatus{gen.ProposalStatusPending, gen.ProposalStatusDeferred}

// start opens the review of one proposal by a person.
func start(ctx context.Context, call *kit.Call, repoID, id string) (*review, *row, actor.Actor, error) {
	who, err := humanActor(call.Principal)
	if err != nil {
		return nil, nil, actor.Actor{}, err
	}
	v, err := openReview(ctx, call, repoID)
	if err != nil {
		return nil, nil, actor.Actor{}, err
	}
	r, err := v.row(ctx, id)
	if err != nil {
		return nil, nil, actor.Actor{}, err
	}
	return v, r, who, nil
}

func conflict(msg string) error {
	return gen.NewApplicationError(gen.PlumbCodeConflict, "error.proposal_conflict", msg, false, nil)
}

func decideErr(err error) error {
	if errors.Is(err, errConflict) {
		return conflict("Someone already reviewed this proposal: " + strings.TrimPrefix(err.Error(), errConflict.Error()+": ") + ".")
	}
	return err
}

func (v *review) done(r *row, applied string) *gen.ProposalReviewResult {
	return &gen.ProposalReviewResult{Proposal: v.wire(r, false), AppliedPath: applied}
}

func rejectOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsRejectParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	v, r, who, err := start(ctx, call, p.RepoID, p.ProposalID)
	if err != nil {
		return nil, err
	}
	if err := v.l.decide(ctx, r, gen.ProposalStatusRejected, reviewable, string(who.Subject), strings.TrimSpace(p.Reason), "",
		call.Runtime.Clock().Now(), nil); err != nil {
		return nil, decideErr(err)
	}
	return v.done(r, ""), nil
}

func deferOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsDeferParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	v, r, who, err := start(ctx, call, p.RepoID, p.ProposalID)
	if err != nil {
		return nil, err
	}
	if err := v.l.decide(ctx, r, gen.ProposalStatusDeferred, []gen.ProposalStatus{gen.ProposalStatusPending},
		string(who.Subject), strings.TrimSpace(p.Reason), "", call.Runtime.Clock().Now(), nil); err != nil {
		return nil, decideErr(err)
	}
	return v.done(r, ""), nil
}

// l2Refresher is implemented by a repository whose L2 output can be refreshed after a judgment (the daemon's
// RepoRuntime.RefreshL2), so an accepted decision or supersede shows without waiting for the next pass.
type l2Refresher interface {
	RefreshL2(ctx context.Context) (jobID string, err error)
}

func (v *review) refresh(ctx context.Context) {
	if h, ok := kit.As[l2Refresher](v.r); ok {
		if _, err := h.RefreshL2(ctx); err != nil {
			v.call.Log.WarnContext(ctx, "proposals: L2 refresh not queued", "repo", v.r.ID().String(), "err", err)
		}
	}
}

func acceptOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsAcceptParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	v, r, who, err := start(ctx, call, p.RepoID, p.ProposalID)
	if err != nil {
		return nil, err
	}
	now := call.Runtime.Clock().Now()
	if s, _ := effective(r, &fit{}, now); s == gen.ProposalStatusExpired {
		return nil, conflict("This proposal expired: nobody reviewed it within 30 days. Ask the agent to send it again.")
	}
	var extra func(*infra.Tx) error
	if (p.OptionID != "" || p.OwnWords != "") && r.Kind != gen.ProposalKindDecision {
		return nil, fmt.Errorf("%w: option_id: only a proposed decision has options to choose from", gen.ErrInvalidParams)
	}
	switch r.Kind {
	case gen.ProposalKindChange:
		return nil, fmt.Errorf("%w: a change is applied, not accepted: use proposals.apply, or copy its patch", gen.ErrInvalidParams)
	case gen.ProposalKindDecision, gen.ProposalKindIdea:
		key := r.Payload.DecisionKey
		if key == "" {
			key = "agent-" + shortID(r.ID)
		}
		answered, err := r.Payload.choose(p.OptionID, p.OwnWords)
		if err != nil {
			return nil, err
		}
		extra = func(tx *infra.Tx) error {
			if answered != "" {
				if err := v.l.saveAnswer(tx, r); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`INSERT INTO accepted_registrations (repo_id, key, proposal_id, accepted_status, actor_id,
				at, org_id) VALUES (?, ?, ?, 'accepted', ?, ?, ?) ON CONFLICT (repo_id, key) DO UPDATE SET
				proposal_id = excluded.proposal_id, accepted_status = excluded.accepted_status, actor_id = excluded.actor_id,
				at = excluded.at`, r.RepoID, key, r.ID, string(who.Subject), ms(now), r.OrgID); err != nil {
				return err
			}
			return tx.Emit(store.Change{
				OrgID: r.OrgID, RepoID: r.RepoID, EntityKind: "accepted_registration",
				EntityID: key, Op: store.OpUpsert, ActorID: string(who.Subject),
			})
		}
	case gen.ProposalKindSupersede:
		if err := v.supersede(ctx, r, who); err != nil {
			return nil, err
		}
	}
	if err := v.l.decide(ctx, r, gen.ProposalStatusAccepted, reviewable, string(who.Subject), "", "", now, extra); err != nil {
		return nil, decideErr(err)
	}
	if r.Kind != gen.ProposalKindSessionReport {
		v.refresh(ctx)
	}
	return v.done(r, ""), nil
}

// supersede writes the accepting person's doc override: the old document is superseded by the new one and no
// longer authoritative (APP_DESIGN 12.6). The agent stays recorded as the proposer in proposals.
func (v *review) supersede(ctx context.Context, r *row, who actor.Actor) error {
	oldDoc, err := core.ParseDocUID(r.Payload.OldDoc)
	if err != nil {
		return fmt.Errorf("proposals: stored old document id: %w", err)
	}
	newDoc, err := core.ParseDocUID(r.Payload.NewDoc)
	if err != nil {
		return fmt.Errorf("proposals: stored new document id: %w", err)
	}
	js, ok := kit.As[store.JudgmentStore](v.call.Runtime.Ledger())
	if !ok {
		return errors.New("proposals: the runtime's ledger is not a JudgmentStore")
	}
	cur, err := js.DocOverride(ctx, v.r.ID(), oldDoc)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	next := cur
	next.SupersededBy, next.AuthorityPin = newDoc, store.PinNotAuthoritative
	if r.Payload.Rationale != "" {
		next.Note = clip(r.Payload.Rationale, 500)
	}
	return js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		_, err := tx.OverrideDoc(v.r.ID(), oldDoc, &next)
		return err
	})
}

func applyOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsApplyParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	v, r, who, err := start(ctx, call, p.RepoID, p.ProposalID)
	if err != nil {
		return nil, err
	}
	if r.Kind != gen.ProposalKindChange {
		return nil, fmt.Errorf("%w: only a proposed change is applied; accept a %s instead", gen.ErrInvalidParams, strings.ReplaceAll(string(r.Kind), "_", " "))
	}
	if !slices.Contains(reviewable, r.Status) {
		return nil, conflict("Someone already reviewed this proposal: it is " + strings.ReplaceAll(string(r.Status), "_", " ") + ".")
	}
	unlock := lockFile(r.Payload.Worktree + "/" + r.TargetPath)
	defer unlock()
	f := fitOf(r)
	now := call.Runtime.Clock().Now()
	merge := &gen.ProposalMerge{Outcome: gen.ProposalMergeOutcomeClean}
	if f.err == nil && !f.done && !f.applies {
		// The file moved since the proposal: merge the change into it when the edits do not overlap.
		if !v.mergeInto(ctx, r, &f, merge) {
			return nil, conflict("Outdated: the file changed where this change was meant to go, so nothing was written. Ask the agent to propose it again.")
		}
	} else if f.applies && !f.done && r.BaseBlob != "" && f.exists && blobID(f.current, r.BaseBlob) != r.BaseBlob {
		merge = &gen.ProposalMerge{Outcome: gen.ProposalMergeOutcomeMerged, Note: "Plumb applied your proposal around the lines that changed since."}
	}
	if s, note := effective(&row{Kind: r.Kind, Status: gen.ProposalStatusPending, CreatedAt: r.CreatedAt}, &f, now); s != gen.ProposalStatusPending {
		return nil, conflict(note)
	}
	abs, err := fileAt(r.Payload.Worktree, r.TargetPath)
	if err != nil {
		return nil, err
	}
	pre := ""
	if f.exists {
		pre = sha256Hex(f.current)
	}
	if err := writeAtomic(abs, f.result); err != nil {
		return nil, fmt.Errorf("proposals: write %s: %w", r.TargetPath, err)
	}
	if err := v.l.decide(ctx, r, gen.ProposalStatusApplied, reviewable, string(who.Subject), "", pre, now, nil); err != nil {
		return nil, decideErr(err)
	}
	res := v.done(r, abs)
	if merge.Note == "" {
		merge.Note = "Applied as written."
	}
	res.Merge = merge
	return res, nil
}
