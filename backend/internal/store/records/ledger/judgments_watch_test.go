package ledger_test

import (
	stdctx "context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

type watchFixture struct {
	j     *recledger.Judgments
	snaps *recledger.Snapshots
	repos [2]repo.RepoID
}

func openWatchFixture(t *testing.T) *watchFixture {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	src := ids.NewV7(clk, rand.Reader)
	l, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	j, err := recledger.NewJudgments(l, clk, src)
	storetest.NoErr(t, err, "NewJudgments")
	snaps, err := recledger.NewSnapshots(db)
	storetest.NoErr(t, err, "NewSnapshots")
	f := &watchFixture{j: j, snaps: snaps}
	owner := actor.LocalOwner()
	for i := range f.repos {
		r := store.Repository{
			ID: src.New(), DisplayName: "repo", RootPath: "/work/repo-" + string(rune('a'+i)), OrgID: owner.Org,
			Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)},
			AddedAt: storetest.Epoch, QuietStartUntil: storetest.Epoch.Add(7 * 24 * time.Hour),
		}
		storetest.NoErr(t, l.Update(t.Context(), owner, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) }), "InsertRepository")
		f.repos[i] = r.ID
	}
	return f
}

func (f *watchFixture) set(who actor.Actor, r repo.RepoID, w store.DecisionWatchWrite) (store.JudgmentID, error) {
	var id store.JudgmentID
	err := f.j.UpdateJudgments(stdctx.Background(), who, func(tx store.JudgmentTx) (err error) {
		id, err = tx.SetDecisionWatch(r, &w)
		return err
	})
	return id, err
}

func (f *watchFixture) undo(t *testing.T, id store.JudgmentID) {
	t.Helper()
	storetest.NoErr(t, f.j.UpdateJudgments(stdctx.Background(), actor.LocalOwner(), func(tx store.JudgmentTx) error { return tx.Undo(id) }), "undo")
}

func (f *watchFixture) watches(t *testing.T, r repo.RepoID) []ledgerview.DecisionTripwire {
	t.Helper()
	s, err := f.snaps.Snapshot(stdctx.Background(), r)
	storetest.NoErr(t, err, "Snapshot")
	return s.Human().Rows().DecisionTripwires
}

func watch(id, pattern string, on bool) store.DecisionWatchWrite {
	return store.DecisionWatchWrite{ID: id, DecisionKey: "adr:1", Kind: "keyword", Pattern: pattern, Enabled: on}
}

// dw-01: a person's switch for a decision watch is one ledger row per watch id: written by a human, replaced by the
// next switch, undoable, and never touching another repository's rows.
func TestSetDecisionWatchWritesReplacesAndUndoes(t *testing.T) {
	t.Parallel()
	f := openWatchFixture(t)
	r := f.repos[0]
	owner := actor.LocalOwner()

	first, err := f.set(owner, r, watch("w_1", "binnacle", true))
	storetest.NoErr(t, err, "first watch")
	got := f.watches(t, r)
	if len(got) != 1 || got[0].ID != "w_1" || got[0].DecisionKey != "adr:1" || got[0].Kind != "keyword" ||
		got[0].Pattern != "binnacle" || !got[0].Enabled || got[0].ActorID == "" {
		t.Fatalf("after the first write: %+v", got)
	}
	off, err := f.set(owner, r, watch("w_1", "binnacle", false))
	storetest.NoErr(t, err, "switch off")
	if got := f.watches(t, r); len(got) != 1 || got[0].Enabled {
		t.Fatalf("after switching off: %+v (one row per watch id)", got)
	}

	// Undo the switch-off: the watch is on again; then undo the creation: the row is gone.
	f.undo(t, off)
	if got := f.watches(t, r); len(got) != 1 || !got[0].Enabled {
		t.Fatalf("after undoing the switch-off: %+v", got)
	}
	f.undo(t, first)
	if got := f.watches(t, r); len(got) != 0 {
		t.Fatalf("after undoing the creation: %+v", got)
	}
}

func TestSetDecisionWatchIsHumanOnly(t *testing.T) {
	t.Parallel()
	f := openWatchFixture(t)
	for _, who := range []actor.Actor{
		{Org: actor.LocalOrg, Subject: "agent:claude", Kind: actor.Agent},
		{Org: actor.LocalOrg, Subject: "device:phone", Kind: actor.Companion},
	} {
		_, err := f.set(who, f.repos[0], watch("w_1", "binnacle", true))
		if !errors.Is(err, store.ErrActorNotAllowed) {
			t.Errorf("%s: err = %v, want ErrActorNotAllowed", who.Kind, err)
		}
	}
	if got := f.watches(t, f.repos[0]); len(got) != 0 {
		t.Errorf("a refused write stored %+v", got)
	}
}

func TestSetDecisionWatchRefusesBadInput(t *testing.T) {
	t.Parallel()
	f := openWatchFixture(t)
	owner := actor.LocalOwner()
	cases := map[string]store.DecisionWatchWrite{
		"unknown kind": {ID: "w", DecisionKey: "d", Kind: "regex", Pattern: "x", Enabled: true},
		"no id":        {DecisionKey: "d", Kind: "keyword", Pattern: "x", Enabled: true},
		"no decision":  {ID: "w", Kind: "keyword", Pattern: "x", Enabled: true},
		"blank phrase": {ID: "w", DecisionKey: "d", Kind: "keyword", Pattern: "   ", Enabled: true},
	}
	for name, w := range cases {
		if _, err := f.set(owner, f.repos[0], w); !errors.Is(err, store.ErrInvalidJudgment) {
			t.Errorf("%s: err = %v, want ErrInvalidJudgment", name, err)
		}
	}
	if got := f.watches(t, f.repos[0]); len(got) != 0 {
		t.Errorf("refused writes stored %+v", got)
	}
}

// The watch id is global in the ledger: another repository's row with the same id is never replaced.
func TestSetDecisionWatchRefusesAnotherRepositorysId(t *testing.T) {
	t.Parallel()
	f := openWatchFixture(t)
	owner := actor.LocalOwner()
	_, err := f.set(owner, f.repos[0], watch("w_same", "binnacle", true))
	storetest.NoErr(t, err, "write in the first repository")
	_, err = f.set(owner, f.repos[1], watch("w_same", "other", true))
	if !errors.Is(err, store.ErrInvalidJudgment) {
		t.Fatalf("err = %v, want ErrInvalidJudgment", err)
	}
	if got := f.watches(t, f.repos[0]); len(got) != 1 || got[0].Pattern != "binnacle" {
		t.Errorf("the first repository's watch changed: %+v", got)
	}
	if got := f.watches(t, f.repos[1]); len(got) != 0 {
		t.Errorf("the second repository got %+v", got)
	}
}
