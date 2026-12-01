package infra_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/schema/index"
	"plumb.app/backend/internal/store/storetest"
)

// memoryIndex opens an in-memory index DB inside the current synctest bubble, so the lane's 50 ms window runs on
// the bubble's fake time. The clock is clock.System: inside a bubble its time is the fake one.
func memoryIndex(t *testing.T, lane infra.LaneOptions) *infra.DB {
	t.Helper()
	name := strings.NewReplacer("/", "-", " ", "-").Replace(t.Name())
	db, err := infra.OpenDB(t.Context(), name, infra.KindIndex, infra.OpenOptions{
		Memory: true, Clock: clock.System{}, Migrations: index.Migrations(), Lane: lane,
	})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	return db
}

func change(caller, n int) store.Change {
	return store.Change{
		RepoID: "repo", ViewID: "primary", EntityKind: "caller-" + strconv.Itoa(caller), EntityID: strconv.Itoa(n),
		Op: store.OpUpsert,
	}
}

// emitted reads (entity_kind, entity_id) of the change_feed in seq order, through the lane.
func emitted(t *testing.T, db *infra.DB) [][2]string {
	t.Helper()
	var out [][2]string
	err := db.Update(t.Context(), func(tx *infra.Tx) error {
		rows, err := tx.Query("SELECT entity_kind, entity_id FROM change_feed ORDER BY seq")
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r [2]string
			if err := rows.Scan(&r[0], &r[1]); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	storetest.NoErr(t, err, "read change_feed")
	return out
}

func TestTenThousandUpdatesBatchIntoTwentyTransactionsInCallerOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := memoryIndex(t, infra.LaneOptions{})
		const callers, per = 100, 100
		errs := make(chan error, callers*per)
		// Round-robin over callers; synctest.Wait parks each goroutine (accepted, or waiting for room in FIFO
		// order) before the next starts, so the lane accepts units in exactly this order.
		for n := range per {
			for c := range callers {
				go func() { errs <- db.Update(t.Context(), func(tx *infra.Tx) error { return tx.Emit(change(c, n)) }) }()
				synctest.Wait()
			}
		}
		for range callers * per {
			storetest.NoErr(t, <-errs, "Update")
		}
		total := callers * per
		maxTx := int64((total + infra.DefaultMaxUnits - 1) / infra.DefaultMaxUnits)
		if got := db.Lane().Commits(); got > maxTx {
			t.Errorf("%d Updates took %d transactions, want at most %d", total, got, maxTx)
		}
		rows := emitted(t, db)
		if len(rows) != total {
			t.Fatalf("change_feed has %d rows, want %d", len(rows), total)
		}
		next := make(map[string]int, callers)
		for _, r := range rows {
			n, err := strconv.Atoi(r[1])
			storetest.NoErr(t, err, "entity id")
			if n != next[r[0]] {
				t.Fatalf("%s: unit %d applied when %d was next", r[0], n, next[r[0]])
			}
			next[r[0]]++
		}
	})
}

func TestALoneUnitWaitsTheWindowAndAFullBatchDoesNot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := memoryIndex(t, infra.LaneOptions{})
		start := time.Now()
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error { return tx.Emit(change(0, 0)) }), "Update")
		if got := time.Since(start); got != infra.DefaultWindow {
			t.Errorf("a lone unit committed after %v, want the %v window", got, infra.DefaultWindow)
		}

		start = time.Now()
		errs := make(chan error, infra.DefaultMaxUnits)
		for i := range infra.DefaultMaxUnits {
			go func() { errs <- db.Update(t.Context(), func(tx *infra.Tx) error { return tx.Emit(change(1, i)) }) }()
		}
		for range infra.DefaultMaxUnits {
			storetest.NoErr(t, <-errs, "Update")
		}
		if got := time.Since(start); got != 0 {
			t.Errorf("a full batch of %d committed after %v, want at once", infra.DefaultMaxUnits, got)
		}
		if got := db.Lane().Commits(); got != 2 {
			t.Errorf("commits = %d, want 2", got)
		}
	})
}

func TestBackPressureBlocksUntilRoomOrCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const capacity = 3
		db := memoryIndex(t, infra.LaneOptions{MaxUnits: 1, Capacity: capacity})
		release := make(chan struct{})
		started := make(chan struct{})
		blocker := make(chan error, 1)
		go func() {
			blocker <- db.Update(t.Context(), func(*infra.Tx) error {
				close(started)
				<-release
				return nil
			})
		}()
		<-started // the lane is inside a transaction and takes nothing more

		var ran [capacity + 1]atomic.Bool
		results := make([]chan error, capacity+1)
		cancels := make([]context.CancelFunc, capacity+1)
		for i := range capacity + 1 {
			ctx, cancel := context.WithCancel(t.Context())
			cancels[i] = cancel
			results[i] = make(chan error, 1)
			go func() {
				results[i] <- db.Update(ctx, func(tx *infra.Tx) error {
					ran[i].Store(true)
					return tx.Emit(change(2, i))
				})
			}()
			synctest.Wait()
		}
		if got := db.Lane().Queued(); got != capacity {
			t.Fatalf("queued = %d, want the capacity %d", got, capacity)
		}
		select {
		case err := <-results[capacity]:
			t.Fatalf("Update past the capacity returned %v, want it blocked", err)
		default:
		}

		cancels[capacity]() // blocked waiting for room
		cancels[1]()        // accepted, still queued
		synctest.Wait()
		storetest.IsErr(t, <-results[capacity], context.Canceled, "Update cancelled while waiting for room")
		storetest.IsErr(t, <-results[1], context.Canceled, "Update cancelled while queued")

		close(release)
		storetest.NoErr(t, <-blocker, "blocking Update")
		storetest.NoErr(t, <-results[0], "Update 0")
		storetest.NoErr(t, <-results[2], "Update 2")
		for i, want := range []bool{true, false, true, false} {
			if ran[i].Load() != want {
				t.Errorf("unit %d ran = %v, want %v", i, ran[i].Load(), want)
			}
		}
		for _, c := range cancels {
			c()
		}
		if got := emitted(t, db); len(got) != 2 {
			t.Errorf("change_feed has %d rows, want 2", len(got))
		}
	})
}

func TestAFailingUnitDoesNotRollBackItsNeighbours(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := memoryIndex(t, infra.LaneOptions{})
		boom := errors.New("unit 4 fails")
		const units = 10
		results := make([]chan error, units)
		for i := range units {
			results[i] = make(chan error, 1)
			go func() {
				results[i] <- db.Update(t.Context(), func(tx *infra.Tx) error {
					if err := tx.Emit(change(3, i)); err != nil {
						return err
					}
					switch i {
					case 4:
						return boom
					case 6:
						panic("unit 6 panics")
					}
					return nil
				})
			}()
			synctest.Wait()
		}
		for i := range units {
			err := <-results[i]
			switch i {
			case 4:
				storetest.IsErr(t, err, boom, "unit 4")
			case 6:
				storetest.IsErr(t, err, infra.ErrUnitPanicked, "unit 6")
			default:
				storetest.NoErr(t, err, fmt.Sprintf("unit %d", i))
			}
		}
		if got := db.Lane().Commits(); got != 1 {
			t.Errorf("commits = %d, want the 10 units in one transaction", got)
		}
		var ids []string
		for _, r := range emitted(t, db) {
			ids = append(ids, r[1])
		}
		if got, want := strings.Join(ids, ","), "0,1,2,3,5,7,8,9"; got != want {
			t.Errorf("committed units = %s, want %s", got, want)
		}
	})
}

func TestUpdateAfterCloseFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		name := strings.ReplaceAll(t.Name(), "/", "-")
		db, err := infra.OpenDB(t.Context(), name, infra.KindIndex, infra.OpenOptions{
			Memory: true, Clock: clock.System{}, Migrations: index.Migrations(),
		})
		storetest.NoErr(t, err, "OpenDB")
		storetest.NoErr(t, db.Close(), "Close")
		storetest.IsErr(t, db.Update(t.Context(), func(*infra.Tx) error { return nil }), infra.ErrClosed, "Update")
	})
}

func TestTxIsDeadAfterItsUnit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := memoryIndex(t, infra.LaneOptions{})
		var kept *infra.Tx
		storetest.NoErr(t, db.Update(t.Context(), func(tx *infra.Tx) error { kept = tx; return nil }), "Update")
		_, err := kept.Exec("SELECT 1")
		storetest.IsErr(t, err, infra.ErrTxDone, "Exec after the unit")
		storetest.IsErr(t, kept.Emit(change(0, 0)), infra.ErrTxDone, "Emit after the unit")
		var one int
		storetest.IsErr(t, kept.QueryRow("SELECT 1").Scan(&one), infra.ErrTxDone, "QueryRow after the unit")
	})
}

func TestAfterASlowUnitQueuedUnitsStillBatchFully(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := memoryIndex(t, infra.LaneOptions{})
		const n = 1000
		errs := make(chan error, n+1)
		go func() {
			errs <- db.Update(t.Context(), func(tx *infra.Tx) error { time.Sleep(2 * infra.DefaultWindow); return nil })
		}()
		synctest.Wait()
		for i := range n {
			go func() { errs <- db.Update(t.Context(), func(tx *infra.Tx) error { return tx.Emit(change(0, i)) }) }()
		}
		synctest.Wait()
		for range n + 1 {
			storetest.NoErr(t, <-errs, "Update")
		}
		want := int64(1 + (n+infra.DefaultMaxUnits-1)/infra.DefaultMaxUnits)
		if got := db.Lane().Commits(); got > want {
			t.Errorf("%d queued units behind a slow one took %d transactions, want at most %d", n, got, want)
		}
	})
}
