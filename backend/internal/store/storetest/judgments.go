package storetest

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// JudgmentFixture is one backend's judgment store under test. Ledger registers repositories and Feed is the change
// feed of the same database.
type JudgmentFixture struct {
	Ledger    store.LedgerStore
	Judgments store.JudgmentStore
	Feed      store.ChangeFeed
	IDs       ids.Source
}

var (
	jdPhone = actor.Actor{Org: actor.LocalOrg, Subject: "device:phone", Kind: actor.Companion}
	jdAgent = actor.Actor{Org: actor.LocalOrg, Subject: "agent:claude", Kind: actor.Agent}
)

// RunJudgments runs the store.JudgmentStore contract (AM1 §5.6, never-break rules 5, 8 and 10) against fresh fixtures
// from open.
func RunJudgments(t *testing.T, open func(t *testing.T) JudgmentFixture) {
	t.Helper()
	cases := []struct {
		name string
		run  func(*testing.T, JudgmentFixture, repo.RepoID)
	}{
		{"finding states round trip", jdFindingRoundTrip},
		{"undo restores and conflicts", jdUndo},
		{"undo of a removed row set and unknown ids", jdUndoOthers},
		{"agent and device cannot judge", jdActorRules},
		{"verification with lockfile", jdVerification},
		{"refutation", jdRefutation},
		{"attention and document override", jdAttentionOverride},
		{"repository watching", jdWatching},
		{"feed rows", jdFeed},
		{"paging", jdPaging},
		{"failed unit leaves nothing", jdRollback},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := open(t)
			r := ledgerRepo(LedgerFixture{IDs: f.IDs}, 1)
			NoErr(t, f.Ledger.Update(t.Context(), ledgerOwner, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) }), "insert repo")
			c.run(t, f, r.ID)
		})
	}
}

func jdDo(t *testing.T, f JudgmentFixture, who actor.Actor, fn func(store.JudgmentTx) error) error {
	t.Helper()
	return f.Judgments.UpdateJudgments(t.Context(), who, fn)
}

func jdMust(t *testing.T, f JudgmentFixture, who actor.Actor, fn func(tx store.JudgmentTx) (store.JudgmentID, error)) store.JudgmentID {
	t.Helper()
	var id store.JudgmentID
	NoErr(t, jdDo(t, f, who, func(tx store.JudgmentTx) (err error) { id, err = fn(tx); return }), "judgment")
	return id
}

func jdSet(t *testing.T, f JudgmentFixture, who actor.Actor, r repo.RepoID, fp string, st store.FindingState) store.JudgmentID {
	t.Helper()
	return jdMust(t, f, who, func(tx store.JudgmentTx) (store.JudgmentID, error) {
		return tx.SetFindingStates(r, []store.FindingStateWrite{{Fingerprint: fp, State: st, Reason: "why", EvidenceHash: "ev-" + fp}})
	})
}

func jdStates(t *testing.T, f JudgmentFixture, r repo.RepoID) []store.FindingStateRecord {
	t.Helper()
	got, next, err := f.Judgments.FindingStates(t.Context(), r, store.Page{})
	NoErr(t, err, "FindingStates")
	if next != "" {
		t.Fatalf("unexpected next cursor %q", next)
	}
	return got
}

func jdFindingRoundTrip(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	id := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) {
		return tx.SetFindingStates(r, []store.FindingStateWrite{
			{Fingerprint: "fp-a", State: store.FindingDismissed, Reason: "noise", Extent: store.ExtentAlways, EvidenceHash: "h1"},
			{Fingerprint: "fp-b", State: store.FindingConfirmed, EvidenceHash: "h2"},
		})
	})
	got := jdStates(t, f, r)
	if len(got) != 2 {
		t.Fatalf("states = %+v", got)
	}
	a, b := got[0], got[1]
	if a.Fingerprint != "fp-a" || a.State != store.FindingDismissed || a.Reason != "noise" || a.Extent != store.ExtentAlways ||
		a.EvidenceHash != "h1" || a.Attested || a.Actor != ledgerOwner || !a.At.Equal(Epoch) {
		t.Errorf("fp-a = %+v", a)
	}
	if b.State != store.FindingConfirmed || b.Extent != store.ExtentUntilChanged || b.Reason != "" {
		t.Errorf("fp-b = %+v", b)
	}
	j, err := f.Judgments.Judgment(t.Context(), id)
	NoErr(t, err, "Judgment")
	if j.ID != id || j.Repo != r || j.Kind != store.JudgmentFindingStates || j.Basis != store.BasisJudged ||
		j.Actor != ledgerOwner || j.Rows != 2 || j.Undone {
		t.Errorf("judgment = %+v", j)
	}
	// Writers do not overwrite each other: a companion row sits next to the human row.
	jdSet(t, f, jdPhone, r, "fp-a", store.FindingHistorical)
	got = jdStates(t, f, r)
	if len(got) != 3 || got[0].Actor.Kind != actor.Companion || got[1].Actor.Kind != actor.Human {
		t.Errorf("after the companion's write: %+v", got)
	}
}

func jdUndo(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	j1 := jdSet(t, f, ledgerOwner, r, "fp", store.FindingConfirmed)
	j2 := jdSet(t, f, ledgerOwner, r, "fp", store.FindingDismissed)
	err := jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(j1) })
	IsErr(t, err, store.ErrConflict, "undo of a replaced judgment")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(j2) }), "undo j2")
	if got := jdStates(t, f, r); len(got) != 1 || got[0].State != store.FindingConfirmed {
		t.Fatalf("after undoing j2: %+v", got)
	}
	j, err := f.Judgments.Judgment(t.Context(), j2)
	NoErr(t, err, "Judgment")
	if !j.Undone || j.UndoneAt.IsZero() {
		t.Errorf("j2 not marked undone: %+v", j)
	}
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(j2) }), store.ErrConflict, "second undo")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(j1) }), "undo j1")
	if got := jdStates(t, f, r); len(got) != 0 {
		t.Errorf("after undoing j1: %+v", got)
	}
}

func jdUndoOthers(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(f.IDs.New()) }), store.ErrNotFound, "unknown id")
	_, err := f.Judgments.Judgment(t.Context(), f.IDs.New())
	IsErr(t, err, store.ErrNotFound, "Judgment unknown")
	// An agent's attestation can be undone by a human; a human's judgment cannot be undone by an agent.
	att := jdSet(t, f, jdAgent, r, "fp-x", store.FindingConfirmed)
	hum := jdSet(t, f, ledgerOwner, r, "fp-y", store.FindingConfirmed)
	IsErr(t, jdDo(t, f, jdAgent, func(tx store.JudgmentTx) error { return tx.Undo(hum) }), store.ErrActorNotAllowed, "agent undoes human")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(att) }), "human undoes agent")
	// Two judgments in one unit: the later one is undone first, then the earlier.
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error {
		a, err := tx.SetFindingStates(r, []store.FindingStateWrite{{Fingerprint: "fp-z", State: store.FindingSuspected, EvidenceHash: "h"}})
		if err != nil {
			return err
		}
		b, err := tx.SetFindingStates(r, []store.FindingStateWrite{{Fingerprint: "fp-z", State: store.FindingHistorical, EvidenceHash: "h"}})
		if err != nil {
			return err
		}
		if err := tx.Undo(a); !isConflict(err) {
			return fmt.Errorf("undo of the replaced one: %w", err)
		}
		if err := tx.Undo(b); err != nil {
			return err
		}
		return tx.Undo(a)
	}), "undo inside the unit")
	if got := jdStates(t, f, r); len(got) != 1 || got[0].Fingerprint != "fp-y" {
		t.Errorf("states = %+v", got)
	}
}

func isConflict(err error) bool { return errors.Is(err, store.ErrConflict) }

func jdActorRules(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	doc := diDoc(1)
	for _, who := range []actor.Actor{jdAgent, jdPhone} {
		IsErr(t, jdDo(t, f, who, func(tx store.JudgmentTx) error {
			_, err := tx.OverrideDoc(r, doc, &store.DocOverride{AuthorityPin: store.PinSourceOfTruth})
			return err
		}), store.ErrActorNotAllowed, string(who.Kind)+" override")
		IsErr(t, jdDo(t, f, who, func(tx store.JudgmentTx) error {
			_, err := tx.RecordRefutation(r, &store.RefutationWrite{Subject: "a", Predicate: "b", Object: "c", Reason: "no"})
			return err
		}), store.ErrActorNotAllowed, string(who.Kind)+" refutation")
		IsErr(t, jdDo(t, f, who, func(tx store.JudgmentTx) error { return tx.SetRepositoryWatching(r, true) }),
			store.ErrActorNotAllowed, string(who.Kind)+" watching")
	}
	IsErr(t, jdDo(t, f, jdPhone, func(tx store.JudgmentTx) error {
		_, err := tx.RecordVerification(r, jdVerif())
		return err
	}), store.ErrActorNotAllowed, "companion verification")
	IsErr(t, jdDo(t, f, jdAgent, func(tx store.JudgmentTx) error {
		_, err := tx.MarkAttention(r, []string{"item"}, store.MarkDone, time.Time{})
		return err
	}), store.ErrActorNotAllowed, "agent attention")
	// A device needs a reason to dismiss, and cannot pin "fine as is" regardless of changes.
	for _, w := range []store.FindingStateWrite{
		{Fingerprint: "fp", State: store.FindingDismissed, EvidenceHash: "h"},
		{Fingerprint: "fp", State: store.FindingVerifiedCorrect, Extent: store.ExtentAlways, EvidenceHash: "h"},
	} {
		IsErr(t, jdDo(t, f, jdPhone, func(tx store.JudgmentTx) error {
			_, err := tx.SetFindingStates(r, []store.FindingStateWrite{w})
			return err
		}), store.ErrInvalidJudgment, "companion "+string(w.State))
	}
	// An agent's finding state is attested and never judged.
	id := jdSet(t, f, jdAgent, r, "fp", store.FindingConfirmed)
	j, err := f.Judgments.Judgment(t.Context(), id)
	NoErr(t, err, "Judgment")
	if j.Basis != store.BasisAttested || j.Actor != jdAgent {
		t.Errorf("agent judgment = %+v", j)
	}
	if got := jdStates(t, f, r); len(got) != 1 || !got[0].Attested || got[0].Actor.Kind != actor.Agent {
		t.Errorf("agent row = %+v", got)
	}
	cp := jdSet(t, f, jdPhone, r, "fp2", store.FindingHistorical)
	if j, err = f.Judgments.Judgment(t.Context(), cp); err != nil || j.Basis != store.BasisDevice {
		t.Errorf("device judgment = %+v, %v", j, err)
	}
	// Refused writes left no feed rows: only the two accepted finding writes did (a judgment row and a state row each).
	rows, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: head, Limit: store.MaxLimit})
	NoErr(t, err, "Since")
	if len(rows) != 4 {
		t.Errorf("feed rows after refusals = %d, want 4", len(rows))
	}
	// Another organisation's repository is refused.
	other := actor.Actor{Org: "other", Subject: "user:other", Kind: actor.Human}
	IsErr(t, jdDo(t, f, other, func(tx store.JudgmentTx) error {
		_, err := tx.SetFindingStates(r, []store.FindingStateWrite{{Fingerprint: "x", State: store.FindingConfirmed, EvidenceHash: "h"}})
		return err
	}), store.ErrActorNotAllowed, "foreign org")
}

func jdVerif() *store.VerificationWrite {
	const n = 1
	return &store.VerificationWrite{
		Doc: diDoc(n), CommitOID: fmt.Sprintf("%040x", n+100), DocContentOID: fmt.Sprintf("%040x", n+200), Note: "checked",
		Deps: []store.VerificationDependency{
			{Kind: "file", Path: "src/a.go", ContentOID: "abc", Tier: "exact"},
			{Kind: "symbol", SymbolKey: "pkg.Fn", SymbolSignatureHash: "sig", SymbolBodyHash: "body", Tier: "structural"},
		},
	}
}

func jdVerification(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	v := jdVerif()
	id := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) { return tx.RecordVerification(r, v) })
	att := jdMust(t, f, jdAgent, func(tx store.JudgmentTx) (store.JudgmentID, error) { return tx.RecordVerification(r, jdVerif()) })
	got, _, err := f.Judgments.Verifications(t.Context(), r, diDoc(1), store.Page{})
	NoErr(t, err, "Verifications")
	if len(got) != 2 || got[0].ID != att || got[1].ID != id {
		t.Fatalf("verifications = %+v", got)
	}
	h := got[1]
	if h.Basis != store.BasisJudged || h.Actor != ledgerOwner || h.CommitOID != v.CommitOID || h.DocContentOID != v.DocContentOID ||
		h.Note != "checked" || h.WorktreeDirty || len(h.Deps) != 2 || h.Deps[0] != v.Deps[0] || h.Deps[1] != v.Deps[1] {
		t.Errorf("human verification = %+v", h)
	}
	if got[0].Basis != store.BasisAttested {
		t.Errorf("agent verification basis = %s", got[0].Basis)
	}
	if other, _, err := f.Judgments.Verifications(t.Context(), r, diDoc(2), store.Page{}); err != nil || len(other) != 0 {
		t.Errorf("other document: %+v, %v", other, err)
	}
	bad := jdVerif()
	bad.Deps[0].Kind = "bogus"
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { _, err := tx.RecordVerification(r, bad); return err }),
		store.ErrInvalidJudgment, "unknown dependency kind")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(id) }), "undo")
	got, _, err = f.Judgments.Verifications(t.Context(), r, diDoc(1), store.Page{})
	NoErr(t, err, "Verifications")
	if len(got) != 1 || got[0].ID != att {
		t.Errorf("after undo: %+v", got)
	}
}

func jdRefutation(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	w := &store.RefutationWrite{Subject: "Binnacle  MCU", Predicate: "is", Object: "STM32", Reason: "image is not identity", CorrectStatement: "UNKNOWN", ClaimID: "claim-1"}
	id := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) { return tx.RecordRefutation(r, w) })
	got, _, err := f.Judgments.Refutations(t.Context(), r, store.Page{})
	NoErr(t, err, "Refutations")
	if len(got) != 1 {
		t.Fatalf("refutations = %+v", got)
	}
	g := got[0]
	if g.ID != id || g.Subject != w.Subject || g.Reason != w.Reason || g.CorrectStatement != "UNKNOWN" || g.ClaimID != "claim-1" ||
		g.Actor != ledgerOwner || len(g.PatternKey) != 64 {
		t.Errorf("refutation = %+v", g)
	}
	// The pattern key is over the normalised text.
	id2 := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) {
		return tx.RecordRefutation(r, &store.RefutationWrite{Subject: "binnacle mcu", Predicate: "IS", Object: "stm32", Reason: "again"})
	})
	got, _, err = f.Judgments.Refutations(t.Context(), r, store.Page{})
	NoErr(t, err, "Refutations")
	if len(got) != 2 || got[1].ID != id2 || got[0].PatternKey != got[1].PatternKey {
		t.Errorf("normalised keys differ: %+v", got)
	}
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error {
		_, err := tx.RecordRefutation(r, &store.RefutationWrite{Subject: "a", Predicate: "b", Object: "c"})
		return err
	}), store.ErrInvalidJudgment, "no reason")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(id) }), "undo")
	if got, _, err = f.Judgments.Refutations(t.Context(), r, store.Page{}); err != nil || len(got) != 1 || got[0].ID != id2 {
		t.Errorf("after undo: %+v, %v", got, err)
	}
}

func jdAttentionOverride(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	att := jdMust(t, f, jdPhone, func(tx store.JudgmentTx) (store.JudgmentID, error) {
		return tx.MarkAttention(r, []string{"item-2", "item-1", "item-1"}, store.MarkSnoozed, Epoch.Add(time.Hour))
	})
	j, err := f.Judgments.Judgment(t.Context(), att)
	NoErr(t, err, "Judgment")
	if j.Kind != store.JudgmentAttention || j.Rows != 2 {
		t.Errorf("attention judgment = %+v", j)
	}
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error {
		_, err := tx.MarkAttention(r, []string{"x"}, "bogus", time.Time{})
		return err
	}), store.ErrInvalidJudgment, "unknown mark")
	doc := diDoc(7)
	_, err = f.Judgments.DocOverride(t.Context(), r, doc)
	IsErr(t, err, store.ErrNotFound, "no override yet")
	want := store.DocOverride{Intent: "spec", Lifecycle: "current", AuthorityPin: store.PinSourceOfTruth, Supersedes: diDoc(8), Note: "n"}
	o1 := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) { return tx.OverrideDoc(r, doc, &want) })
	got, err := f.Judgments.DocOverride(t.Context(), r, doc)
	NoErr(t, err, "DocOverride")
	if got != want {
		t.Errorf("override = %+v, want %+v", got, want)
	}
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error {
		_, err := tx.OverrideDoc(r, doc, &store.DocOverride{AuthorityPin: "bogus"})
		return err
	}), store.ErrInvalidJudgment, "unknown pin")
	o2 := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) {
		return tx.OverrideDoc(r, doc, &store.DocOverride{AuthorityPin: store.PinHistorical})
	})
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(o1) }), store.ErrConflict, "undo replaced override")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(o2) }), "undo o2")
	if got, err = f.Judgments.DocOverride(t.Context(), r, doc); err != nil || got != want {
		t.Errorf("after undo = %+v, %v", got, err)
	}
	NoErr(t, jdDo(t, f, jdPhone, func(tx store.JudgmentTx) error { return tx.Undo(att) }), "undo attention")
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(o1) }), "undo o1")
	_, err = f.Judgments.DocOverride(t.Context(), r, doc)
	IsErr(t, err, store.ErrNotFound, "override removed")
	rows, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: head, Limit: store.MaxLimit})
	NoErr(t, err, "Since")
	del := 0
	for i := range rows {
		if rows[i].Op == store.OpDelete {
			del++
		}
	}
	if del != 3 {
		t.Errorf("delete feed rows = %d, want 3 (two marks and one override)", del)
	}
}

func jdWatching(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	s, err := f.Judgments.RepositorySettings(t.Context(), r)
	NoErr(t, err, "RepositorySettings")
	if s.WatchingPaused {
		t.Fatal("watching starts paused")
	}
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	set := func(p bool) {
		NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.SetRepositoryWatching(r, p) }), "SetRepositoryWatching")
	}
	set(true)
	set(true)
	if s, err = f.Judgments.RepositorySettings(t.Context(), r); err != nil || !s.WatchingPaused {
		t.Fatalf("after pause: %+v, %v", s, err)
	}
	set(false)
	if s, err = f.Judgments.RepositorySettings(t.Context(), r); err != nil || s.WatchingPaused {
		t.Fatalf("after resume: %+v, %v", s, err)
	}
	rows, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: head, Limit: store.MaxLimit})
	NoErr(t, err, "Since")
	if len(rows) != 2 || rows[0].EntityKind != "repository" || rows[0].EntityID != r.String() {
		t.Errorf("feed rows = %+v, want 2 repository rows (a repeat emits none)", rows)
	}
	IsErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.SetRepositoryWatching(f.IDs.New(), true) }), store.ErrNotFound, "unknown repo")
	_, err = f.Judgments.RepositorySettings(t.Context(), f.IDs.New())
	IsErr(t, err, store.ErrNotFound, "settings of unknown repo")
}

func jdFeed(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	id := jdSet(t, f, ledgerOwner, r, "fp", store.FindingConfirmed)
	vid := jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) { return tx.RecordVerification(r, jdVerif()) })
	NoErr(t, jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error { return tx.Undo(id) }), "undo")
	rows, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: head, Limit: store.MaxLimit})
	NoErr(t, err, "Since")
	type fr struct {
		kind, id string
		op       store.ChangeOp
	}
	want := []fr{
		{store.EntityFindingState, "fp", store.OpUpsert},
		{store.EntityJudgment, id.String(), store.OpUpsert},
		{store.EntityVerification, vid.String(), store.OpUpsert},
		{store.EntityJudgment, vid.String(), store.OpUpsert},
		{store.EntityFindingState, "fp", store.OpDelete},
		{store.EntityJudgment, id.String(), store.OpUpsert},
	}
	if len(rows) != len(want) {
		t.Fatalf("feed rows = %+v, want %d", rows, len(want))
	}
	for i := range rows {
		c := &rows[i]
		if (fr{c.EntityKind, c.EntityID, c.Op}) != want[i] || c.OrgID != string(ledgerOwner.Org) || c.RepoID != r.String() ||
			c.ActorID != string(ledgerOwner.Subject) {
			t.Errorf("feed row %d = %+v, want %+v", i, *c, want[i])
		}
	}
}

func jdPaging(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	for i := range 5 {
		jdSet(t, f, ledgerOwner, r, fmt.Sprintf("fp-%d", i), store.FindingConfirmed)
		jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) {
			return tx.RecordRefutation(r, &store.RefutationWrite{Subject: fmt.Sprint("s", i), Predicate: "p", Object: "o", Reason: "r"})
		})
		jdMust(t, f, ledgerOwner, func(tx store.JudgmentTx) (store.JudgmentID, error) { return tx.RecordVerification(r, jdVerif()) })
	}
	var fps []string
	var cur store.Cursor
	for range 10 {
		got, next, err := f.Judgments.FindingStates(t.Context(), r, store.Page{Cursor: cur, Limit: 2})
		NoErr(t, err, "FindingStates")
		for i := range got {
			fps = append(fps, got[i].Fingerprint)
		}
		if next == "" {
			break
		}
		cur = next
	}
	if fmt.Sprint(fps) != "[fp-0 fp-1 fp-2 fp-3 fp-4]" {
		t.Errorf("finding pages = %v", fps)
	}
	var rs, vs []string
	cur = ""
	for range 10 {
		got, next, err := f.Judgments.Refutations(t.Context(), r, store.Page{Cursor: cur, Limit: 2})
		NoErr(t, err, "Refutations")
		for i := range got {
			rs = append(rs, got[i].Subject)
		}
		if next == "" {
			break
		}
		cur = next
	}
	if fmt.Sprint(rs) != "[s0 s1 s2 s3 s4]" {
		t.Errorf("refutation pages = %v", rs)
	}
	cur = ""
	for range 10 {
		got, next, err := f.Judgments.Verifications(t.Context(), r, diDoc(1), store.Page{Cursor: cur, Limit: 2})
		NoErr(t, err, "Verifications")
		for i := range got {
			vs = append(vs, got[i].ID.String())
		}
		if next == "" {
			break
		}
		cur = next
	}
	if len(vs) != 5 {
		t.Errorf("verification pages = %v", vs)
	}
	for i := 1; i < len(vs); i++ {
		if vs[i-1] <= vs[i] {
			t.Errorf("verifications not newest first: %v", vs)
			break
		}
	}
	_, _, err := f.Judgments.FindingStates(t.Context(), r, store.Page{Cursor: "junk"})
	IsErr(t, err, store.ErrInvalidCursor, "bad cursor")
	_, _, err = f.Judgments.Refutations(t.Context(), r, store.Page{Cursor: "jf1.AAAA"})
	IsErr(t, err, store.ErrInvalidCursor, "cursor of another list")
}

func jdRollback(t *testing.T, f JudgmentFixture, r repo.RepoID) {
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	boom := errors.New("boom")
	err = jdDo(t, f, ledgerOwner, func(tx store.JudgmentTx) error {
		if _, err := tx.SetFindingStates(r, []store.FindingStateWrite{{Fingerprint: "fp", State: store.FindingConfirmed, EvidenceHash: "h"}}); err != nil {
			return err
		}
		return boom
	})
	IsErr(t, err, boom, "unit error")
	if got := jdStates(t, f, r); len(got) != 0 {
		t.Errorf("rolled back unit left %+v", got)
	}
	if rows, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: head, Limit: store.MaxLimit}); err != nil || len(rows) != 0 {
		t.Errorf("rolled back unit left feed rows %+v, %v", rows, err)
	}
	if err := jdDo(t, f, actor.Actor{Kind: actor.Human}, func(store.JudgmentTx) error { return nil }); err == nil {
		t.Error("UpdateJudgments accepted an actor without org and subject")
	}
}
