package infra_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

// TestContractChangeFeed runs the backend-independent ChangeFeed suite against both SQLite feeds.
func TestContractChangeFeed(t *testing.T) {
	t.Parallel()
	t.Run("index", func(t *testing.T) {
		t.Parallel()
		storetest.RunChangeFeed(t, func(t *testing.T) storetest.FeedFixture { return sqliteFeed(t, infra.KindIndex) })
	})
	t.Run("ledger", func(t *testing.T) {
		t.Parallel()
		storetest.RunChangeFeed(t, func(t *testing.T) storetest.FeedFixture { return sqliteFeed(t, infra.KindLedger) })
	})
}

func feedOptions(k infra.Kind, clk *storetest.Clock) infra.OpenOptions {
	opts := infra.OpenOptions{Clock: clk}
	if k == infra.KindLedger {
		opts.Migrator = ledger.Migrate
	} else {
		opts.Migrations = index.Migrations()
	}
	return opts
}

func sqliteFeed(t *testing.T, k infra.Kind) storetest.FeedFixture {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "feed.sqlite"), k, feedOptions(k, clk))
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	feed, err := infra.NewChangeFeed(t.Context(), db, ids.NewV7(clk, rand.Reader))
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.FeedFixture{
		Feed:  feed,
		Clock: clk,
		Update: func(ctx context.Context, fn func(store.Emitter) error) error {
			return db.Update(ctx, func(tx *infra.Tx) error { return fn(tx) })
		},
		Change: func(repo string, i int) store.Change {
			c := store.Change{RepoID: repo, EntityKind: "document", EntityID: fmt.Sprintf("doc-%d", i), Op: store.OpUpsert}
			if k == infra.KindLedger {
				c.OrgID = "org-1"
				if i%4 != 3 {
					c.ActorID = fmt.Sprintf("actor-%d", i%3) // every fourth row is a system write
				}
			} else {
				c.ViewID, c.ContentHash = "primary", fmt.Sprintf("hash-%d", i)
			}
			if i%5 == 4 {
				c.Op, c.ContentHash = store.OpDelete, ""
			}
			return c
		},
		Rebuild: func(t *testing.T) storetest.FeedFixture { return sqliteFeed(t, k) },
		CursorPastHead: func(head store.Cursor, n int) store.Cursor {
			i := strings.LastIndex(string(head), ".")
			seq, err := strconv.ParseInt(string(head)[i+1:], 10, 64)
			storetest.NoErr(t, err, "parse head cursor")
			return store.Cursor(string(head)[:i+1] + strconv.FormatInt(seq+int64(n), 10))
		},
	}
}

func TestEmitRejectsChangesTheFeedCannotKeep(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		kind infra.Kind
		c    store.Change
	}{
		{"index without view", infra.KindIndex, store.Change{RepoID: "r", EntityKind: "k", EntityID: "e", Op: store.OpUpsert}},
		{"index with org", infra.KindIndex, store.Change{OrgID: "o", RepoID: "r", ViewID: "primary", EntityKind: "k", EntityID: "e", Op: store.OpUpsert}},
		{"index with actor", infra.KindIndex, store.Change{RepoID: "r", ViewID: "primary", ActorID: "a", EntityKind: "k", EntityID: "e", Op: store.OpUpsert}},
		{"ledger without org", infra.KindLedger, store.Change{EntityKind: "k", EntityID: "e", Op: store.OpUpsert}},
		{"ledger with view", infra.KindLedger, store.Change{OrgID: "o", ViewID: "primary", EntityKind: "k", EntityID: "e", Op: store.OpUpsert}},
		{"ledger with content hash", infra.KindLedger, store.Change{OrgID: "o", ContentHash: "h", EntityKind: "k", EntityID: "e", Op: store.OpUpsert}},
		{"bad op", infra.KindLedger, store.Change{OrgID: "o", EntityKind: "k", EntityID: "e", Op: "rename"}},
		{"no entity", infra.KindIndex, store.Change{RepoID: "r", ViewID: "primary", Op: store.OpUpsert}},
	}
	dbs := map[infra.Kind]*infra.DB{}
	for _, k := range []infra.Kind{infra.KindIndex, infra.KindLedger} {
		clk := storetest.NewClock(storetest.Epoch)
		db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "x.sqlite"), k, feedOptions(k, clk))
		storetest.NoErr(t, err, "OpenDB")
		t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
		dbs[k] = db
	}
	for _, tc := range cases {
		err := dbs[tc.kind].Update(t.Context(), func(tx *infra.Tx) error { return tx.Emit(tc.c) })
		storetest.IsErr(t, err, infra.ErrBadChange, tc.name)
	}
	cache, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "cache.sqlite"), infra.KindCache,
		infra.OpenOptions{Clock: storetest.NewClock(storetest.Epoch)})
	storetest.NoErr(t, err, "OpenDB cache")
	defer func() { storetest.NoErr(t, cache.Close(), "Close") }()
	err = cache.Update(t.Context(), func(tx *infra.Tx) error {
		return tx.Emit(store.Change{RepoID: "r", ViewID: "primary", EntityKind: "k", EntityID: "e", Op: store.OpUpsert})
	})
	storetest.IsErr(t, err, infra.ErrNoFeed, "cache Emit")
	_, err = infra.NewChangeFeed(t.Context(), cache, ids.NewV7(storetest.NewClock(storetest.Epoch), rand.Reader))
	storetest.IsErr(t, err, infra.ErrNoFeed, "cache NewChangeFeed")
}

func TestChangeFeedKeepsItsEpochAcrossOpens(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "index.sqlite")
	clk := storetest.NewClock(storetest.Epoch)
	epoch := func() string {
		db, err := infra.OpenDB(t.Context(), path, infra.KindIndex, feedOptions(infra.KindIndex, clk))
		storetest.NoErr(t, err, "OpenDB")
		defer func() { storetest.NoErr(t, db.Close(), "Close") }()
		feed, err := infra.NewChangeFeed(t.Context(), db, ids.NewV7(clk, rand.Reader))
		storetest.NoErr(t, err, "NewChangeFeed")
		return feed.Epoch()
	}
	if a, b := epoch(), epoch(); a != b || a == "" {
		t.Fatalf("epoch changed across opens of one file: %q then %q", a, b)
	}
}

func TestLedgerFeedKeepsOrgLevelRows(t *testing.T) {
	t.Parallel()
	f := sqliteFeed(t, infra.KindLedger)
	c := store.Change{OrgID: "org-1", EntityKind: "consents", EntityID: "c-1", Op: store.OpUpsert}
	storetest.NoErr(t, f.Update(t.Context(), func(e store.Emitter) error { return e.Emit(c) }), "Update")
	got, _, err := f.Feed.Since(t.Context(), store.Page{})
	storetest.NoErr(t, err, "Since")
	c.Seq, c.At = got[0].Seq, storetest.Epoch
	if len(got) != 1 || got[0] != c {
		t.Fatalf("Since = %+v, want [%+v]", got, c)
	}
}

func TestCompactDeletesInBoundedChunks(t *testing.T) {
	t.Parallel()
	f := sqliteFeed(t, infra.KindIndex)
	const total, keep = 12000, 100
	for start := 0; start < total; start += 400 {
		storetest.NoErr(t, f.Update(t.Context(), func(e store.Emitter) error {
			for i := start; i < start+400; i++ {
				if err := e.Emit(f.Change("repo-a", i)); err != nil {
					return err
				}
			}
			return nil
		}), "emit")
	}
	storetest.NoErr(t, f.Feed.Compact(t.Context(), f.Clock.Now().Add(-time.Hour), keep), "Compact")
	got, _, err := f.Feed.Since(t.Context(), store.Page{Limit: 1000})
	storetest.NoErr(t, err, "Since")
	if len(got) != keep {
		t.Errorf("%d rows kept, want %d", len(got), keep)
	}
}
