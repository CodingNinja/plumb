package annrules

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/records/ledger"
)

const version = "1"

// Contributions are the constructors service.Register takes.
func Contributions() []func() kit.Contribution {
	op := func(method string, h kit.Handler) func() kit.Contribution {
		return func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: method, Handler: h, Limits: kit.Limits{Default: 1, Max: 1}}
		}
	}
	return []func() kit.Contribution{
		op(gen.MethodAnnotationsList, listOp),
		op(gen.MethodAnnotationsRevoke, revokeOp),
	}
}

// ruleReader is what the ledger offers beyond store.JudgmentStore to list scope rules.
type ruleReader interface {
	ScopeRules(ctx context.Context, id repo.RepoID) ([]ledger.ScopeRule, error)
}

// revoker is the part of a judgment unit that revokes a rule or a refutation.
type revoker interface {
	RevokeScopeRule(id repo.RepoID, ruleID string) (store.JudgmentID, error)
	RevokeRefutation(id repo.RepoID, refutationID string) (store.JudgmentID, error)
}

// L2Refresher is implemented by a repository whose L2 output can be refreshed (the daemon's RepoRuntime.RefreshL2).
type L2Refresher interface {
	RefreshL2(ctx context.Context) (jobID string, err error)
}

func listOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AnnotationsListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	call.Track(r)
	led := call.Runtime.Ledger()
	js, ok := kit.As[store.JudgmentStore](led)
	rr, ok2 := kit.As[ruleReader](led)
	if !ok || !ok2 {
		return nil, errors.New("annrules: the runtime's ledger cannot list rules")
	}
	rules, err := rr.ScopeRules(ctx, r.ID())
	if err != nil {
		return nil, err
	}
	res := &gen.AnnotationsListResult{Rules: []gen.ScopeRuleRow{}, Refutations: []gen.RefutationRow{}}
	for i := range rules {
		res.Rules = append(res.Rules, ruleRow(&rules[i]))
	}
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := js.Refutations(ctx, r.ID(), page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			f := &rows[i]
			res.Refutations = append(res.Refutations, gen.RefutationRow{ID: f.ID.String(), Subject: f.Subject,
				Predicate: f.Predicate, Object: f.Object, Reason: f.Reason, CorrectStatement: f.CorrectStatement, At: f.At})
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	// Newest first, as the result documents.
	for i, j := 0, len(res.Refutations)-1; i < j; i, j = i+1, j-1 {
		res.Refutations[i], res.Refutations[j] = res.Refutations[j], res.Refutations[i]
	}
	for i, j := 0, len(res.Rules)-1; i < j; i, j = i+1, j-1 {
		res.Rules[i], res.Rules[j] = res.Rules[j], res.Rules[i]
	}
	snap, err := kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	res.Meta = meta
	return res, nil
}

// ruleRow is the Settings row of a rule: what it covers in words a person can read ("every finding of rule X",
// "documents with intent Y", "this document"), and the path it covers ("**" when it names no path).
func ruleRow(s *ledger.ScopeRule) gen.ScopeRuleRow {
	var what []string
	switch {
	case s.RuleID != "":
		what = append(what, s.RuleID)
	case s.Category != "":
		what = append(what, s.Category)
	}
	if s.Intent != "" {
		what = append(what, "intent "+s.Intent)
	}
	rule := strings.Join(what, ", ")
	if rule == "" {
		rule = "every finding"
	}
	glob := s.PathGlob
	switch {
	case glob != "":
	case s.DocID != "":
		glob = "this document"
	default:
		glob = "**"
	}
	return gen.ScopeRuleRow{ID: s.ID, Rule: rule, PathGlob: glob, Reason: s.Reason, CreatedAt: s.At}
}

func revokeOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.AnnotationsRevokeParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	pr := call.Principal
	if pr == nil || pr.Kind != gen.PrincipalKindUser {
		return nil, fmt.Errorf("%w: only a user revokes what they decided", dispatch.ErrForbidden)
	}
	who := actor.Actor{Org: actor.OrgID(pr.OrgID), Subject: actor.SubjectID(pr.SubjectID), Kind: actor.Human}
	r, err := call.Runtime.Repo(ctx, p.RepoID)
	if err != nil {
		return nil, err
	}
	js, ok := kit.As[store.JudgmentStore](call.Runtime.Ledger())
	if !ok {
		return nil, errors.New("annrules: the runtime's ledger is not a JudgmentStore")
	}
	err = js.UpdateJudgments(ctx, who, func(tx store.JudgmentTx) error {
		rv, ok := tx.(revoker)
		if !ok {
			return errors.New("annrules: the ledger cannot revoke rules")
		}
		var err error
		if p.Kind == gen.AnnotationRevokeKindRule {
			_, err = rv.RevokeScopeRule(r.ID(), p.ID)
		} else {
			_, err = rv.RevokeRefutation(r.ID(), p.ID)
		}
		return err
	})
	switch {
	case errors.Is(err, store.ErrActorNotAllowed):
		return nil, fmt.Errorf("%w: %w", dispatch.ErrForbidden, err)
	case err != nil:
		return nil, err
	}
	// The revoke is written: the next derivation must stop applying it. A refresh that cannot be queued is logged,
	// not an error of the write (the same rule as the other judgments).
	if h, ok := kit.As[L2Refresher](r); ok {
		if _, err := h.RefreshL2(ctx); err != nil {
			call.Log.WarnContext(ctx, "annrules: L2 refresh not queued", "repo", r.ID().String(), "err", err)
		}
	}
	return &gen.AnnotationsRevokeResult{}, nil
}
