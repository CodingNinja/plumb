package watch

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func recv(t *testing.T, b *batcher) []Event {
	t.Helper()
	select {
	case batch := <-b.out:
		return batch
	default:
		t.Fatal("no batch ready")
		return nil
	}
}

func noBatch(t *testing.T, b *batcher) {
	t.Helper()
	select {
	case batch := <-b.out:
		t.Fatalf("unexpected batch %v", batch)
	default:
	}
}

func TestBatcherHoldsBatchForLatencyFromFirstEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBatcher(DefaultLatency, []string{"/r"}, 0)
		defer b.close()
		start := time.Now()
		b.push([]Event{{Path: "/r/a", Flags: ItemCreated, ID: 5}})
		time.Sleep(50 * time.Millisecond)
		b.push([]Event{{Path: "/r/b", Flags: ItemCreated, ID: 6}})
		time.Sleep(49 * time.Millisecond)
		synctest.Wait()
		noBatch(t, b)

		batch := <-b.out
		if got := time.Since(start); got != DefaultLatency {
			t.Fatalf("delivered after %v, want %v", got, DefaultLatency)
		}
		if len(batch) != 2 || batch[0].Path != "/r/a" || batch[1].Path != "/r/b" {
			t.Fatalf("batch %v", batch)
		}
		if b.lastID.Load() != 6 {
			t.Fatalf("lastID %d", b.lastID.Load())
		}

		// The next batch's latency starts at its own first event.
		time.Sleep(time.Second)
		next := time.Now()
		b.push([]Event{{Path: "/r/c", Flags: ItemModified}})
		<-b.out
		if got := time.Since(next); got != DefaultLatency {
			t.Fatalf("second batch after %v", got)
		}
	})
}

func TestBatcherZeroLatencyDeliversAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBatcher(0, []string{"/r"}, 9)
		defer b.close()
		start := time.Now()
		b.push([]Event{{Path: "/r/a", Flags: ItemCreated}})
		<-b.out
		if time.Since(start) != 0 {
			t.Fatalf("waited %v", time.Since(start))
		}
		if b.lastID.Load() != 9 {
			t.Fatalf("lastID %d, want the start id 9 kept", b.lastID.Load())
		}
	})
}

func TestBatcherCoalescesSamePathButKeepsRenames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBatcher(DefaultLatency, []string{"/r"}, 0)
		defer b.close()
		b.push([]Event{
			{Path: "/r/a", Flags: ItemCreated | ItemIsFile, ID: 1},
			{Path: "/r/a", Flags: ItemModified | ItemIsFile, ID: 3, FileID: 77},
			{Path: "/r/x", Flags: ItemRenamed, RenameKey: 4},
			{Path: "/r/x", Flags: ItemRenamed, RenameKey: 5},
		})
		b.push([]Event{{Path: "/r/a", Flags: ItemInodeMetaMod, ID: 2}})
		time.Sleep(DefaultLatency)
		synctest.Wait()
		batch := recv(t, b)
		want := []Event{
			{Path: "/r/a", Flags: ItemCreated | ItemModified | ItemInodeMetaMod | ItemIsFile, ID: 3, FileID: 77},
			{Path: "/r/x", Flags: ItemRenamed, RenameKey: 4},
			{Path: "/r/x", Flags: ItemRenamed, RenameKey: 5},
		}
		if !slices.Equal(batch, want) {
			t.Fatalf("got  %v\nwant %v", batch, want)
		}
	})
}

func TestBatcherSlowConsumerMergesWithoutBlockingTheSource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBatcher(DefaultLatency, []string{"/r"}, 0)
		defer b.close()
		b.push([]Event{{Path: "/r/a", Flags: ItemCreated}})
		time.Sleep(time.Second) // ready long ago; nobody reads
		pushed := make(chan struct{})
		go func() {
			b.push([]Event{{Path: "/r/a", Flags: ItemModified}, {Path: "/r/b", Flags: ItemCreated}})
			close(pushed)
		}()
		synctest.Wait()
		select {
		case <-pushed:
		default:
			t.Fatal("push blocked on a slow consumer")
		}
		batch := recv(t, b)
		if len(batch) != 2 || batch[0].Flags != ItemCreated|ItemModified {
			t.Fatalf("batch %v", batch)
		}
	})
}

func TestBatcherOverflowCollapsesToRescan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		roots := []string{"/r", "/g"}
		b := newBatcherLimit(DefaultLatency, roots, 0, 3)
		defer b.close()
		for _, p := range []string{"/r/1", "/r/2", "/r/3", "/r/4", "/r/5"} {
			b.push([]Event{{Path: p, Flags: ItemCreated}})
		}
		time.Sleep(DefaultLatency)
		synctest.Wait()
		batch := recv(t, b)
		want := rootsEvents(roots, MustScanSubDirs|UserDropped)
		if !slices.Equal(batch, want) {
			t.Fatalf("got %v want %v", batch, want)
		}
		// After delivery the batcher starts fresh.
		b.push([]Event{{Path: "/r/6", Flags: ItemCreated}})
		time.Sleep(DefaultLatency)
		synctest.Wait()
		if got := recv(t, b); len(got) != 1 || got[0].Path != "/r/6" {
			t.Fatalf("after overflow: %v", got)
		}
	})
}

func TestBatcherCloseDropsPendingAndRefusesPushes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBatcher(DefaultLatency, []string{"/r"}, 0)
		b.push([]Event{{Path: "/r/a", Flags: ItemCreated}})
		b.close()
		b.close()
		if _, ok := <-b.out; ok {
			t.Fatal("out not closed")
		}
		if b.push([]Event{{Path: "/r/b"}}) {
			t.Fatal("push after close reported success")
		}
		if !b.push(nil) {
			t.Fatal("an empty push is a no-op success")
		}
	})
}

func TestStreamClosesWhenContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		b := newBatcher(DefaultLatency, []string{"/r"}, 3)
		stopped := 0
		s := newStream(ctx, b, []string{"vol"}, func() { stopped++ })
		if r := s.Resume(); r.EventID != 3 || !slices.Equal(r.Volumes, []string{"vol"}) {
			t.Fatalf("resume %+v", r)
		}
		cancel()
		synctest.Wait()
		if _, ok := <-s.Events(); ok {
			t.Fatal("events not closed after cancel")
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if stopped != 1 {
			t.Fatalf("stop ran %d times", stopped)
		}
	})
}
