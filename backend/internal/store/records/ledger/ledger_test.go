package ledger_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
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

// open returns a fixture over a fresh ledger database. The clock is the suites' settable one.
func open(t *testing.T) storetest.LedgerFixture {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	src := ids.NewV7(clk, rand.Reader)
	l, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.LedgerFixture{Store: l, Feed: feed, IDs: src}
}

func TestContractLedgerRepositories(t *testing.T) {
	t.Parallel()
	storetest.RunLedgerRepositories(t, open)
}

// Removing a repository keeps its tombstone (an-05); registering the same id again takes the tombstone away. The
// listing is per org and newest removal first.
func TestRemoveKeepsTombstoneAndReAddClearsIt(t *testing.T) {
	t.Parallel()
	f := open(t)
	l := f.Store.(*recledger.Ledger)
	ctx := t.Context()
	owner := actor.LocalOwner()
	other := actor.Actor{Org: "org-other", Subject: "user:bo", Kind: actor.Human}
	mk := func(n int, org actor.OrgID) store.Repository {
		at := storetest.Epoch.Add(time.Duration(n) * time.Minute)
		return store.Repository{
			ID: f.IDs.New(), DisplayName: fmt.Sprintf("repo-%d", n), RootPath: fmt.Sprintf("/work/repo-%d", n), OrgID: org,
			Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)}, AddedAt: at, QuietStartUntil: at.Add(time.Hour),
		}
	}
	a, b, c := mk(1, owner.Org), mk(2, owner.Org), mk(3, other.Org)
	for _, w := range []struct {
		who actor.Actor
		r   *store.Repository
	}{{owner, &a}, {owner, &b}, {other, &c}} {
		storetest.NoErr(t, l.Update(ctx, w.who, func(tx store.LedgerTx) error { return tx.InsertRepository(w.r) }), "insert")
	}
	gone, err := l.RemovedRepositories(ctx, owner.Org)
	storetest.NoErr(t, err, "RemovedRepositories")
	if len(gone) != 0 {
		t.Fatalf("tombstones before any remove: %v", gone)
	}
	for _, w := range []struct {
		who actor.Actor
		id  repo.RepoID
	}{{owner, a.ID}, {owner, b.ID}, {other, c.ID}} {
		storetest.NoErr(t, l.Update(ctx, w.who, func(tx store.LedgerTx) error { return tx.DeleteRepository(w.id) }), "delete")
	}
	gone, err = l.RemovedRepositories(ctx, owner.Org)
	storetest.NoErr(t, err, "RemovedRepositories")
	if len(gone) != 2 || gone[0].ID != b.ID || gone[1].ID != a.ID {
		t.Fatalf("tombstones = %v, want b then a", gone)
	}
	g := gone[1]
	if g.RootPath != a.RootPath || g.DisplayName != a.DisplayName || g.OrgID != owner.Org || !g.AddedAt.Equal(a.AddedAt) ||
		g.Locator.Kind != a.Locator.Kind || !bytes.Equal(g.Locator.Data, a.Locator.Data) {
		t.Fatalf("tombstone %+v does not keep the identity of %+v", g, a)
	}
	// The same id registered again is live, and no longer a tombstone.
	back := a
	back.AddedAt = storetest.Epoch.Add(time.Hour)
	back.QuietStartUntil = back.AddedAt.Add(time.Hour)
	storetest.NoErr(t, l.Update(ctx, owner, func(tx store.LedgerTx) error { return tx.InsertRepository(&back) }), "re-insert")
	if _, err := l.Repository(ctx, a.ID); err != nil {
		t.Fatalf("re-added repository: %v", err)
	}
	gone, err = l.RemovedRepositories(ctx, owner.Org)
	storetest.NoErr(t, err, "RemovedRepositories")
	if len(gone) != 1 || gone[0].ID != b.ID {
		t.Fatalf("tombstones after the re-add = %v, want only b", gone)
	}
	// Removing it a second time keeps one tombstone, now the newest.
	storetest.NoErr(t, l.Update(ctx, owner, func(tx store.LedgerTx) error { return tx.DeleteRepository(a.ID) }), "delete again")
	gone, err = l.RemovedRepositories(ctx, owner.Org)
	storetest.NoErr(t, err, "RemovedRepositories")
	if len(gone) != 2 || gone[0].ID != a.ID || gone[1].ID != b.ID {
		t.Fatalf("tombstones after a second remove = %v, want a then b", gone)
	}
	// An unknown id still fails and leaves no tombstone.
	storetest.IsErr(t, l.Update(ctx, owner, func(tx store.LedgerTx) error { return tx.DeleteRepository(f.IDs.New()) }),
		store.ErrNotFound, "delete unknown")
	if gone, _ = l.RemovedRepositories(ctx, owner.Org); len(gone) != 2 {
		t.Fatalf("an unknown delete left a tombstone: %v", gone)
	}
	theirs, err := l.RemovedRepositories(ctx, other.Org)
	storetest.NoErr(t, err, "RemovedRepositories other")
	if len(theirs) != 1 || theirs[0].ID != c.ID {
		t.Fatalf("other org's tombstones = %v", theirs)
	}
}
