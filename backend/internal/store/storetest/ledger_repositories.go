package storetest

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// LedgerFixture is one backend's ledger under test.
type LedgerFixture struct {
	// Store is the interface under test.
	Store store.LedgerStore
	// Feed is the change feed of the same database; every LedgerTx mutation must show up in it.
	Feed store.ChangeFeed
	// IDs makes repository ids.
	IDs ids.Source
}

// RunLedgerRepositories runs the repository methods of the store.LedgerStore contract against fresh fixtures from
// open.
func RunLedgerRepositories(t *testing.T, open func(t *testing.T) LedgerFixture) {
	t.Helper()
	cases := []struct {
		name string
		run  func(*testing.T, LedgerFixture)
	}{
		{"insert and read back", ledgerInsertRead},
		{"duplicate id", ledgerDuplicate},
		{"org must match the actor", ledgerOrgMismatch},
		{"update location", ledgerUpdateLocation},
		{"touch opened", ledgerTouch},
		{"delete", ledgerDelete},
		{"unknown id", ledgerUnknown},
		{"failed unit leaves nothing", ledgerRollback},
		{"invalid actor", ledgerBadActor},
		{"paging", ledgerPaging},
		{"feed rows carry the actor", ledgerFeedActors},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, open(t)) })
	}
}

var ledgerOwner = actor.LocalOwner()

func ledgerRepo(f LedgerFixture, n int) store.Repository {
	added := Epoch.Add(time.Duration(n) * time.Minute)
	return store.Repository{
		ID: f.IDs.New(), DisplayName: fmt.Sprintf("repo-%d", n), RootPath: fmt.Sprintf("/work/repo-%d", n),
		OrgID: ledgerOwner.Org, Locator: repo.Locator{Kind: repo.LocatorFileID, Data: []byte(`{"v":1}`)},
		AddedAt: added, QuietStartUntil: added.Add(7 * 24 * time.Hour),
	}
}

func ledgerAdd(t *testing.T, f LedgerFixture, who actor.Actor, rs ...store.Repository) {
	t.Helper()
	NoErr(t, f.Store.Update(t.Context(), who, func(tx store.LedgerTx) error {
		for i := range rs {
			if err := tx.InsertRepository(&rs[i]); err != nil {
				return err
			}
		}
		return nil
	}), "insert")
}

func ledgerUpdate(t *testing.T, f LedgerFixture, what string, fn func(store.LedgerTx) error) {
	t.Helper()
	NoErr(t, f.Store.Update(t.Context(), ledgerOwner, fn), what)
}

// ledgerFeed returns a function that reads every feed row written after the call to ledgerFeed.
func ledgerFeed(t *testing.T, f LedgerFixture) func() []store.Change {
	t.Helper()
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	return func() []store.Change {
		t.Helper()
		var out []store.Change
		cur := head
		for {
			got, next, err := f.Feed.Since(t.Context(), store.Page{Cursor: cur, Limit: store.MaxLimit})
			NoErr(t, err, "Since")
			out = append(out, got...)
			if len(got) < store.MaxLimit {
				return out
			}
			cur = next
		}
	}
}

func ledgerWantFeed(t *testing.T, got []store.Change, id repo.RepoID, ops ...store.ChangeOp) {
	t.Helper()
	var have []store.ChangeOp
	for i := range got {
		c := &got[i]
		if c.EntityKind != "repository" || c.EntityID != id.String() || c.RepoID != id.String() {
			t.Errorf("unexpected feed row %+v", *c)
			continue
		}
		have = append(have, c.Op)
	}
	if !slices.Equal(have, ops) {
		t.Errorf("feed ops for %s = %v, want %v", id, have, ops)
	}
}

func ledgerSameRepo(t *testing.T, got, want *store.Repository) {
	t.Helper()
	if got.ID != want.ID || got.DisplayName != want.DisplayName || got.RootPath != want.RootPath ||
		got.OrgID != want.OrgID || got.Locator.Kind != want.Locator.Kind ||
		!bytes.Equal(got.Locator.Data, want.Locator.Data) || got.IsConfidential != want.IsConfidential ||
		!got.AddedAt.Equal(want.AddedAt) || !got.LastOpenedAt.Equal(want.LastOpenedAt) ||
		!got.QuietStartUntil.Equal(want.QuietStartUntil) {
		t.Fatalf("repository read back as %+v, want %+v", got, want)
	}
}

func ledgerInsertRead(t *testing.T, f LedgerFixture) {
	feed := ledgerFeed(t, f)
	plain := ledgerRepo(f, 1)
	plain.Locator = repo.Locator{} // no locator stored
	full := ledgerRepo(f, 2)
	full.IsConfidential = true
	full.LastOpenedAt = Epoch.Add(time.Hour)
	pathOnly := ledgerRepo(f, 3)
	pathOnly.Locator = repo.Locator{Kind: repo.LocatorPathOnly}
	ledgerAdd(t, f, ledgerOwner, plain, full, pathOnly)
	all := []store.Repository{plain, full, pathOnly}
	for i := range all {
		want := &all[i]
		got, err := f.Store.Repository(t.Context(), want.ID)
		NoErr(t, err, "Repository")
		ledgerSameRepo(t, &got, want)
	}
	rows := feed()
	if len(rows) != 3 {
		t.Fatalf("feed has %d rows, want 3", len(rows))
	}
	for i := range all {
		ledgerWantFeed(t, rows[i:i+1], all[i].ID, store.OpUpsert)
	}
}

func ledgerDuplicate(t *testing.T, f LedgerFixture) {
	r := ledgerRepo(f, 1)
	ledgerAdd(t, f, ledgerOwner, r)
	feed := ledgerFeed(t, f)
	err := f.Store.Update(t.Context(), ledgerOwner, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) })
	IsErr(t, err, store.ErrRepositoryExists, "second insert")
	if n := len(feed()); n != 0 {
		t.Fatalf("a refused insert left %d feed rows", n)
	}
}

func ledgerOrgMismatch(t *testing.T, f LedgerFixture) {
	r := ledgerRepo(f, 1)
	r.OrgID = "someone-else"
	err := f.Store.Update(t.Context(), ledgerOwner, func(tx store.LedgerTx) error { return tx.InsertRepository(&r) })
	if err == nil {
		t.Fatal("an insert for another org succeeded")
	}
	r.OrgID = ""
	ledgerAdd(t, f, ledgerOwner, r)
	got, err := f.Store.Repository(t.Context(), r.ID)
	NoErr(t, err, "Repository")
	if got.OrgID != ledgerOwner.Org {
		t.Fatalf("org = %q, want the actor's %q", got.OrgID, ledgerOwner.Org)
	}
}

func ledgerUpdateLocation(t *testing.T, f LedgerFixture) {
	r := ledgerRepo(f, 1)
	ledgerAdd(t, f, ledgerOwner, r)
	feed := ledgerFeed(t, f)
	loc := repo.Locator{Kind: repo.LocatorBookmark, Data: []byte("bookmark-data")}
	ledgerUpdate(t, f, "relocate", func(tx store.LedgerTx) error { return tx.UpdateRepositoryLocation(r.ID, "/moved/repo-1", loc) })
	got, err := f.Store.Repository(t.Context(), r.ID)
	NoErr(t, err, "Repository")
	want := r
	want.RootPath, want.Locator = "/moved/repo-1", loc
	ledgerSameRepo(t, &got, &want)
	ledgerWantFeed(t, feed(), r.ID, store.OpUpsert)

	// The same location again changes nothing and so emits nothing.
	ledgerUpdate(t, f, "relocate again", func(tx store.LedgerTx) error { return tx.UpdateRepositoryLocation(r.ID, "/moved/repo-1", loc) })
	ledgerWantFeed(t, feed(), r.ID, store.OpUpsert)

	// A new locator for the same path is a change.
	loc2 := repo.Locator{Kind: repo.LocatorBookmark, Data: []byte("fresh")}
	ledgerUpdate(t, f, "refresh locator", func(tx store.LedgerTx) error { return tx.UpdateRepositoryLocation(r.ID, "/moved/repo-1", loc2) })
	ledgerWantFeed(t, feed(), r.ID, store.OpUpsert, store.OpUpsert)
}

func ledgerTouch(t *testing.T, f LedgerFixture) {
	r := ledgerRepo(f, 1)
	ledgerAdd(t, f, ledgerOwner, r)
	feed := ledgerFeed(t, f)
	at := Epoch.Add(3 * time.Hour)
	ledgerUpdate(t, f, "touch", func(tx store.LedgerTx) error { return tx.TouchOpened(r.ID, at) })
	got, err := f.Store.Repository(t.Context(), r.ID)
	NoErr(t, err, "Repository")
	if !got.LastOpenedAt.Equal(at) {
		t.Fatalf("last opened = %v, want %v", got.LastOpenedAt, at)
	}
	ledgerWantFeed(t, feed(), r.ID, store.OpUpsert)
}

func ledgerDelete(t *testing.T, f LedgerFixture) {
	keep, drop := ledgerRepo(f, 1), ledgerRepo(f, 2)
	ledgerAdd(t, f, ledgerOwner, keep, drop)
	feed := ledgerFeed(t, f)
	ledgerUpdate(t, f, "delete", func(tx store.LedgerTx) error { return tx.DeleteRepository(drop.ID) })
	_, err := f.Store.Repository(t.Context(), drop.ID)
	IsErr(t, err, store.ErrNotFound, "read deleted")
	if _, err := f.Store.Repository(t.Context(), keep.ID); err != nil {
		t.Fatalf("the other repository: %v", err)
	}
	ledgerWantFeed(t, feed(), drop.ID, store.OpDelete)
}

func ledgerUnknown(t *testing.T, f LedgerFixture) {
	id := f.IDs.New()
	_, err := f.Store.Repository(t.Context(), id)
	IsErr(t, err, store.ErrNotFound, "Repository")
	for name, fn := range map[string]func(store.LedgerTx) error{
		"update": func(tx store.LedgerTx) error { return tx.UpdateRepositoryLocation(id, "/x", repo.Locator{}) },
		"touch":  func(tx store.LedgerTx) error { return tx.TouchOpened(id, Epoch) },
		"delete": func(tx store.LedgerTx) error { return tx.DeleteRepository(id) },
	} {
		IsErr(t, f.Store.Update(t.Context(), ledgerOwner, fn), store.ErrNotFound, name)
	}
}

func ledgerRollback(t *testing.T, f LedgerFixture) {
	feed := ledgerFeed(t, f)
	r := ledgerRepo(f, 1)
	boom := errors.New("boom")
	err := f.Store.Update(t.Context(), ledgerOwner, func(tx store.LedgerTx) error {
		if err := tx.InsertRepository(&r); err != nil {
			return err
		}
		return boom
	})
	IsErr(t, err, boom, "failed unit")
	_, err = f.Store.Repository(t.Context(), r.ID)
	IsErr(t, err, store.ErrNotFound, "row of a failed unit")
	if n := len(feed()); n != 0 {
		t.Fatalf("a failed unit left %d feed rows", n)
	}
}

func ledgerBadActor(t *testing.T, f LedgerFixture) {
	for _, who := range []actor.Actor{{}, {Org: "o", Subject: "s"}, {Org: "o", Subject: "s", Kind: "robot"}, {Subject: "s", Kind: actor.Human}} {
		err := f.Store.Update(t.Context(), who, func(store.LedgerTx) error { return nil })
		if err == nil {
			t.Errorf("Update accepted the actor %+v", who)
		}
	}
}

func ledgerPaging(t *testing.T, f LedgerFixture) {
	const n = 250
	rs := make([]store.Repository, n)
	for i := range rs {
		rs[i] = ledgerRepo(f, i/5) // five repositories share each added_at: the id breaks the tie
	}
	// Insert in reverse so the order cannot come from insertion.
	rev := slices.Clone(rs)
	slices.Reverse(rev)
	ledgerAdd(t, f, ledgerOwner, rev...)
	want := slices.Clone(rs)
	slices.SortFunc(want, func(a, b store.Repository) int {
		if c := a.AddedAt.Compare(b.AddedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})

	for _, limit := range []int{100, 7} {
		got := idxAll(t, limit, func(p store.Page) ([]store.Repository, store.Cursor, error) {
			return f.Store.Repositories(t.Context(), p)
		})
		if len(got) != n {
			t.Fatalf("limit %d listed %d repositories, want %d", limit, len(got), n)
		}
		for i := range got {
			if got[i].ID != want[i].ID {
				t.Fatalf("limit %d: item %d is %s, want %s", limit, i, got[i].ID, want[i].ID)
			}
		}
	}
	// Zero limit means the default; an oversized one is clamped.
	first, _, err := f.Store.Repositories(t.Context(), store.Page{})
	NoErr(t, err, "default page")
	if len(first) != store.DefaultLimit {
		t.Fatalf("default page has %d items, want %d", len(first), store.DefaultLimit)
	}
	_, _, err = f.Store.Repositories(t.Context(), store.Page{Cursor: "garbage", Limit: 10})
	IsErr(t, err, store.ErrInvalidCursor, "garbage cursor")

	// A page that ends exactly at the end has no next cursor.
	last, next, err := f.Store.Repositories(t.Context(), store.Page{Limit: n})
	NoErr(t, err, "whole list")
	if len(last) != n || next != "" {
		t.Fatalf("whole list: %d items, cursor %q", len(last), next)
	}
}

func ledgerFeedActors(t *testing.T, f LedgerFixture) {
	feed := ledgerFeed(t, f)
	alice := actor.Actor{Org: "org-a", Subject: "user:alice", Kind: actor.Human}
	bot := actor.Actor{Org: "org-b", Subject: "agent:bot", Kind: actor.Agent}
	ra, rb := ledgerRepo(f, 1), ledgerRepo(f, 2)
	ra.OrgID, rb.OrgID = alice.Org, bot.Org
	ledgerAdd(t, f, alice, ra)
	ledgerAdd(t, f, bot, rb)
	NoErr(t, f.Store.Update(t.Context(), bot, func(tx store.LedgerTx) error { return tx.TouchOpened(rb.ID, Epoch) }), "touch")
	NoErr(t, f.Store.Update(t.Context(), alice, func(tx store.LedgerTx) error { return tx.DeleteRepository(ra.ID) }), "delete")
	rows := feed()
	if len(rows) != 4 {
		t.Fatalf("feed has %d rows, want 4", len(rows))
	}
	for i, w := range []actor.Actor{alice, bot, bot, alice} {
		if rows[i].OrgID != string(w.Org) || rows[i].ActorID != string(w.Subject) {
			t.Errorf("feed row %d = org %q actor %q, want %q %q", i, rows[i].OrgID, rows[i].ActorID, w.Org, w.Subject)
		}
	}
}
