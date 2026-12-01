package ledger_test

import (
	"maps"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

func openBudget(t *testing.T, path string) (*recledger.AttentionBudget, func()) {
	t.Helper()
	db, err := infra.OpenDB(t.Context(), path, infra.KindLedger,
		infra.OpenOptions{Clock: storetest.NewClock(storetest.Epoch), Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	l, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	b, err := recledger.NewAttentionBudget(l)
	storetest.NoErr(t, err, "NewAttentionBudget")
	return b, func() { storetest.NoErr(t, db.Close(), "Close") }
}

// The budget counts real-time notifications per repository per local day, keeps the daily summary apart from them,
// and survives closing and reopening the ledger (a daemon restart must not reset the caps).
func TestAttentionBudgetCountsPersistAcrossRestart(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "ledger.sqlite")
	b, closeDB := openBudget(t, path)
	for _, w := range []struct{ repo, day string }{
		{"r1", "2026-03-08"}, {"r1", "2026-03-08"}, {"r2", "2026-03-08"}, {"r1", "2026-03-09"},
	} {
		storetest.NoErr(t, b.AddRealtime(ctx, w.repo, w.day), "AddRealtime")
	}
	storetest.NoErr(t, b.MarkSummaryDone(ctx, "2026-03-08"), "MarkSummaryDone")
	closeDB()

	b, closeDB = openBudget(t, path)
	defer closeDB()
	got, err := b.Realtime(ctx, "2026-03-08")
	storetest.NoErr(t, err, "Realtime")
	if want := map[string]int{"r1": 2, "r2": 1}; !maps.Equal(got, want) {
		t.Fatalf("Realtime(2026-03-08) = %v, want %v (the summary row must not count)", got, want)
	}
	got, err = b.Realtime(ctx, "2026-03-10")
	storetest.NoErr(t, err, "Realtime")
	if len(got) != 0 {
		t.Fatalf("Realtime of an untouched day = %v, want empty", got)
	}
	done, err := b.SummaryDone(ctx, "2026-03-08")
	storetest.NoErr(t, err, "SummaryDone")
	if !done {
		t.Fatal("SummaryDone(2026-03-08) = false after MarkSummaryDone and a restart")
	}
	done, err = b.SummaryDone(ctx, "2026-03-09")
	storetest.NoErr(t, err, "SummaryDone")
	if done {
		t.Fatal("SummaryDone(2026-03-09) = true, but no summary was settled that day")
	}
}

func TestAttentionBudgetRejectsBadInput(t *testing.T) {
	t.Parallel()
	b, closeDB := openBudget(t, filepath.Join(t.TempDir(), "ledger.sqlite"))
	defer closeDB()
	if err := b.AddRealtime(t.Context(), "", "2026-03-08"); err == nil {
		t.Error("AddRealtime with no repository: want an error")
	}
	if err := b.AddRealtime(t.Context(), "r1", "8 March"); err == nil {
		t.Error("AddRealtime with a malformed day: want an error")
	}
}
