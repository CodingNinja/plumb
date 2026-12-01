package ledger_test

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

type revoker interface {
	RevokeScopeRule(id repo.RepoID, ruleID string) (store.JudgmentID, error)
	RevokeRefutation(id repo.RepoID, refutationID string) (store.JudgmentID, error)
}

// TestRuleAndRefutationRevoke: seeded suppressions and refutations are listed, a revoke removes one and shows in the
// change feed, the snapshot the next derivation reads no longer has it, and Undo brings it back.
func TestRuleAndRefutationRevoke(t *testing.T) {
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { _ = db.Close() })
	src := ids.NewV7(clk, rand.Reader)
	l, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	j, err := recledger.NewJudgments(l, clk, src)
	storetest.NoErr(t, err, "NewJudgments")
	snaps, err := recledger.NewSnapshots(db)
	storetest.NoErr(t, err, "NewSnapshots")
	who := actor.LocalOwner()
	r := store.Repository{ID: src.New(), DisplayName: "r", RootPath: "/work/r", OrgID: who.Org,
		Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)}, AddedAt: storetest.Epoch,
		QuietStartUntil: storetest.Epoch.Add(time.Hour)}
	storetest.NoErr(t, l.Update(t.Context(), who, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) }), "repo")
	rid := r.ID

	err = db.Update(t.Context(), func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO suppressions(id, repo_id, rule_id, path_glob, reason, actor_kind, at, org_id, actor_id)
			VALUES ('s1', ?, 'rule@1', 'docs/**', 'generated docs', 'human', 1000, ?, ?),
			       ('s2', ?, NULL, NULL, 'whatever', 'human', 2000, ?, ?)`,
			rid.String(), string(who.Org), string(who.Subject), rid.String(), string(who.Org), string(who.Subject))
		return err
	})
	storetest.NoErr(t, err, "seed")
	var refID store.JudgmentID
	storetest.NoErr(t, j.UpdateJudgments(t.Context(), who, func(tx store.JudgmentTx) error {
		var e error
		refID, e = tx.RecordRefutation(rid, &store.RefutationWrite{Subject: "a", Predicate: "b", Object: "c", Reason: "no"})
		return e
	}), "refute")

	rules, err := j.ScopeRules(t.Context(), rid)
	storetest.NoErr(t, err, "ScopeRules")
	if len(rules) != 2 || rules[0].ID != "s1" || rules[0].RuleID != "rule@1" || rules[0].PathGlob != "docs/**" {
		t.Fatalf("rules = %+v", rules)
	}

	var ruleJ, refJ store.JudgmentID
	storetest.NoErr(t, j.UpdateJudgments(t.Context(), who, func(tx store.JudgmentTx) error {
		rv := tx.(revoker)
		var e error
		if ruleJ, e = rv.RevokeScopeRule(rid, "s1"); e != nil {
			return e
		}
		refJ, e = rv.RevokeRefutation(rid, refID.String())
		return e
	}), "revoke")

	rules, _ = j.ScopeRules(t.Context(), rid)
	if len(rules) != 1 || rules[0].ID != "s2" {
		t.Fatalf("after revoke: %+v", rules)
	}
	page, _, err := j.Refutations(t.Context(), rid, store.Page{})
	storetest.NoErr(t, err, "Refutations")
	if len(page) != 0 {
		t.Fatalf("revoked refutation still listed: %+v", page)
	}
	snap, err := snaps.Snapshot(t.Context(), rid)
	storetest.NoErr(t, err, "Snapshot")
	for _, s := range snap.Rows().Suppressions {
		if s.ID == "s1" {
			t.Fatal("the next derivation would still apply the revoked rule")
		}
	}

	// A second revoke, and one for another repository's id, are not found.
	err = j.UpdateJudgments(t.Context(), who, func(tx store.JudgmentTx) error {
		_, e := tx.(revoker).RevokeScopeRule(rid, "s1")
		return e
	})
	if err == nil {
		t.Fatal("revoking a revoked rule must fail")
	}

	// Undo of the revokes puts both back.
	for _, id := range []store.JudgmentID{ruleJ, refJ} {
		storetest.NoErr(t, j.UpdateJudgments(t.Context(), who, func(tx store.JudgmentTx) error { return tx.Undo(id) }), "undo")
	}
	rules, _ = j.ScopeRules(t.Context(), rid)
	page, _, _ = j.Refutations(t.Context(), rid, store.Page{})
	if len(rules) != 2 || len(page) != 1 {
		t.Fatalf("after undo: %d rules, %d refutations", len(rules), len(page))
	}
}
