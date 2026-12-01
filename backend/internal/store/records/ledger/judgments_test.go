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

func openJudgments(t *testing.T) storetest.JudgmentFixture {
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
	feed, err := infra.NewChangeFeed(t.Context(), db, src)
	storetest.NoErr(t, err, "NewChangeFeed")
	return storetest.JudgmentFixture{Ledger: j, Judgments: j, Feed: feed, IDs: src}
}

func TestContractJudgmentStore(t *testing.T) {
	t.Parallel()
	storetest.RunJudgments(t, openJudgments)
}
