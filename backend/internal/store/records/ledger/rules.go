package ledger

import (
	"context"
	"fmt"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// JudgmentScopeRuleRevoked and JudgmentRefutationRevoked are the kinds of the judgments that revoke a scope rule
// ("intentional for docs like this") or a refutation. They sit beside store's kinds and are undone by the same
// Undo as every other judgment, which puts the rule or refutation back.
const (
	JudgmentScopeRuleRevoked  store.JudgmentKind = "scope_rule_revoked"
	JudgmentRefutationRevoked store.JudgmentKind = "refutation_revoked"
)

// EntityScopeRule is the change-feed entity kind of a suppressions row; the entity id is the rule's id.
const EntityScopeRule = "scope_rule"

var tSuppression = &table{
	name: "suppressions", entity: EntityScopeRule, idCol: "id",
	cols: []string{
		"id", "repo_id", "rule_id", "category", "doc_id", "path_glob", "intent", "reason", "actor_kind", "at",
		"expires_at", "org_id", "actor_id",
	},
	key: []string{"id"},
}

func init() { tables[tSuppression.name] = tSuppression }

// ScopeRule is one suppressions row as Settings shows it.
type ScopeRule struct {
	ID       string
	RuleID   string // empty when the rule covers a category
	Category string
	DocID    string
	PathGlob string
	Intent   string
	Reason   string
	At       time.Time
}

// ScopeRules returns the repository's scope rules, oldest first. Nothing in the app writes them yet (they arrive
// with the ledger import and a later "intentional for docs like this" action), so the list may be empty.
func (j *Judgments) ScopeRules(ctx context.Context, id repo.RepoID) ([]ScopeRule, error) {
	rows, err := j.db.Readers().QueryContext(ctx, `SELECT id, COALESCE(rule_id,''), COALESCE(category,''),
		COALESCE(doc_id,''), COALESCE(path_glob,''), COALESCE(intent,''), reason, at FROM suppressions
		WHERE repo_id = ? ORDER BY at, id`, id.String())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ScopeRule
	for rows.Next() {
		var (
			r  ScopeRule
			at int64
		)
		if err := rows.Scan(&r.ID, &r.RuleID, &r.Category, &r.DocID, &r.PathGlob, &r.Intent, &r.Reason, &at); err != nil {
			return nil, err
		}
		r.At = tm(at)
		out = append(out, r)
	}
	return out, rows.Err()
}

// RevokeScopeRule deletes the repository's scope rule rid and records the revoke as a judgment, so Undo puts the
// rule back. An unknown id is store.ErrNotFound.
func (u *junit) RevokeScopeRule(id repo.RepoID, rid string) (store.JudgmentID, error) {
	r, err := u.begin(JudgmentScopeRuleRevoked, id, actor.Human)
	if err != nil {
		return store.JudgmentID{}, err
	}
	cur, err := u.load(tSuppression, row{"id": rid})
	if err != nil {
		return store.JudgmentID{}, err
	}
	if cur == nil || cur["repo_id"] != id.String() {
		return store.JudgmentID{}, fmt.Errorf("%w: scope rule %s", store.ErrNotFound, rid)
	}
	if _, err := u.tx.Exec(`DELETE FROM suppressions WHERE id = ?`, rid); err != nil {
		return store.JudgmentID{}, err
	}
	r.Entries = append(r.Entries, entry{Table: tSuppression.name, Before: cur})
	if err := u.emitRow(r, tSuppression, cur, store.OpDelete); err != nil {
		return store.JudgmentID{}, err
	}
	return u.finish(r)
}

// RevokeRefutation marks the repository's refutation rid revoked (the row stays, as the schema keeps revoked_at)
// and records it as a judgment, so Undo clears the mark. An unknown or already revoked id is store.ErrNotFound.
func (u *junit) RevokeRefutation(id repo.RepoID, rid string) (store.JudgmentID, error) {
	r, err := u.begin(JudgmentRefutationRevoked, id, actor.Human)
	if err != nil {
		return store.JudgmentID{}, err
	}
	cur, err := u.load(tRefutation, row{"id": rid})
	if err != nil {
		return store.JudgmentID{}, err
	}
	if cur == nil || cur["repo_id"] != id.String() || cur["revoked_at"] != nil {
		return store.JudgmentID{}, fmt.Errorf("%w: refutation %s", store.ErrNotFound, rid)
	}
	m := row{}
	for k, v := range cur {
		m[k] = v
	}
	m["revoked_at"] = ms(u.at)
	if _, err := u.put(r, tRefutation, m); err != nil {
		return store.JudgmentID{}, err
	}
	return u.finish(r)
}
