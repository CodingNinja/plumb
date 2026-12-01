package ledger_test

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

func openSnapshots(t *testing.T) storetest.LedgerSnapshotFixture {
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
	r, err := recledger.NewSnapshots(db)
	storetest.NoErr(t, err, "NewSnapshots")
	return storetest.LedgerSnapshotFixture{
		Store: l, Feed: feed, IDs: src, Reader: r, DB: db,
	}
}

func TestContractLedgerSnapshot(t *testing.T) {
	t.Parallel()
	storetest.RunLedgerSnapshot(t, openSnapshots)
}
