package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
)

// FeedFixture is one backend's change feed under test, with the means to write to it.
type FeedFixture struct {
	// Feed is the feed under test.
	Feed store.ChangeFeed
	// Clock is the backend's injected clock; emitted changes with a zero At are stamped from it.
	Clock *Clock
	// Update runs fn as one unit of work on the feed's database; if fn returns an error, the unit must leave no
	// trace in the feed.
	Update func(ctx context.Context, fn func(store.Emitter) error) error
	// Change returns a valid change (At zero) for this backend's feed: number i of repository repo.
	Change func(repo string, i int) store.Change
	// Rebuild returns a fixture over a fresh database of the same kind: a new feed epoch.
	Rebuild func(t *testing.T) FeedFixture
	// CursorPastHead returns a cursor of the feed's own epoch that points n rows beyond head, a position the
	// feed has not reached.
	CursorPastHead func(head store.Cursor, n int) store.Cursor
}

// RunChangeFeed runs the store.ChangeFeed contract against fresh fixtures from newFeed.
func RunChangeFeed(t *testing.T, newFeed func(t *testing.T) FeedFixture) {
	t.Run("Order", func(t *testing.T) { feedOrder(t, newFeed(t)) })
	t.Run("Resume", func(t *testing.T) { feedResume(t, newFeed(t)) })
	t.Run("Limit", func(t *testing.T) { feedLimit(t, newFeed(t)) })
	t.Run("RolledBackUpdateEmitsNothing", func(t *testing.T) { feedRollback(t, newFeed(t)) })
	t.Run("InvalidCursor", func(t *testing.T) { feedInvalid(t, newFeed(t)) })
	t.Run("ExpiredByAge", func(t *testing.T) { feedExpiredByAge(t, newFeed(t)) })
	t.Run("ExpiredByRows", func(t *testing.T) { feedExpiredByRows(t, newFeed(t)) })
	t.Run("ExpiredPastHead", func(t *testing.T) { feedExpiredPastHead(t, newFeed(t)) })
	t.Run("EpochReset", func(t *testing.T) { feedEpochReset(t, newFeed(t)) })
	t.Run("Wait", func(t *testing.T) { feedWait(t, newFeed(t)) })
}

// emit commits one unit with changes and returns them as the feed should report them (At from the clock).
func emit(t *testing.T, f FeedFixture, changes ...store.Change) []store.Change {
	t.Helper()
	at := f.Clock.Now()
	NoErr(t, f.Update(t.Context(), func(e store.Emitter) error {
		for i := range changes {
			if err := e.Emit(changes[i]); err != nil {
				return err
			}
		}
		return nil
	}), "Update")
	want := make([]store.Change, len(changes))
	for i := range changes {
		want[i] = changes[i]
		want[i].At = at
	}
	return want
}

func batch(f FeedFixture, repo string, from, n int) []store.Change {
	out := make([]store.Change, n)
	for i := range n {
		out[i] = f.Change(repo, from+i)
	}
	return out
}

// sameChanges compares got with want, ignoring Seq but requiring it to increase.
func sameChanges(t *testing.T, got, want []store.Change) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d changes, want %d", len(got), len(want))
	}
	for i := range got {
		if i > 0 && got[i].Seq <= got[i-1].Seq {
			t.Fatalf("change %d: seq %d after %d, want increasing", i, got[i].Seq, got[i-1].Seq)
		}
		g, w := got[i], want[i]
		g.Seq, w.Seq = 0, 0
		if !g.At.Equal(w.At) {
			t.Fatalf("change %d: At = %v, want %v", i, g.At, w.At)
		}
		g.At, w.At = time.Time{}, time.Time{}
		if g != w {
			t.Fatalf("change %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func since(t *testing.T, f FeedFixture, c store.Cursor, limit int) ([]store.Change, store.Cursor) {
	t.Helper()
	got, next, err := f.Feed.Since(t.Context(), store.Page{Cursor: c, Limit: limit})
	NoErr(t, err, "Since")
	return got, next
}

func feedOrder(t *testing.T, f FeedFixture) {
	got, _ := since(t, f, "", 0)
	if len(got) != 0 {
		t.Fatalf("new feed has %d changes", len(got))
	}
	var want []store.Change
	want = append(want, emit(t, f, batch(f, "repo-a", 0, 3)...)...)
	f.Clock.Advance(time.Second)
	want = append(want, emit(t, f, f.Change("repo-b", 0))...)
	f.Clock.Advance(time.Second)
	want = append(want, emit(t, f, batch(f, "repo-a", 3, 2)...)...)
	got, _ = since(t, f, "", 0)
	sameChanges(t, got, want)
}

func feedResume(t *testing.T, f FeedFixture) {
	start, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	want := emit(t, f, batch(f, "repo-a", 0, 5)...)
	first, next := since(t, f, start, 2)
	sameChanges(t, first, want[:2])
	rest, end := since(t, f, next, 0)
	sameChanges(t, rest, want[2:])
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	if end != head {
		t.Fatalf("cursor after the last change = %q, Head = %q", end, head)
	}
	none, again := since(t, f, end, 0)
	if len(none) != 0 || again != end {
		t.Fatalf("Since(head) = %d changes, cursor %q; want none and %q", len(none), again, end)
	}
	more := emit(t, f, f.Change("repo-a", 5))
	got, _ := since(t, f, end, 0)
	sameChanges(t, got, more)
}

func feedLimit(t *testing.T, f FeedFixture) {
	emit(t, f, batch(f, "repo-a", 0, store.MaxLimit+50)...)
	if got, _ := since(t, f, "", 0); len(got) != store.DefaultLimit {
		t.Errorf("limit 0 returned %d changes, want the default %d", len(got), store.DefaultLimit)
	}
	if got, _ := since(t, f, "", -1); len(got) != store.DefaultLimit {
		t.Errorf("limit -1 returned %d changes, want the default %d", len(got), store.DefaultLimit)
	}
	if got, _ := since(t, f, "", 7); len(got) != 7 {
		t.Errorf("limit 7 returned %d changes", len(got))
	}
	if got, _ := since(t, f, "", store.MaxLimit*5); len(got) != store.MaxLimit {
		t.Errorf("limit %d returned %d changes, want the clamp %d", store.MaxLimit*5, len(got), store.MaxLimit)
	}
}

func feedRollback(t *testing.T, f FeedFixture) {
	kept := emit(t, f, f.Change("repo-a", 0))
	before, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	boom := errors.New("unit fails after emitting")
	err = f.Update(t.Context(), func(e store.Emitter) error {
		failed := batch(f, "repo-a", 1, 3)
		for i := range failed {
			if err := e.Emit(failed[i]); err != nil {
				return err
			}
		}
		return boom
	})
	IsErr(t, err, boom, "failing Update")
	after, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	if after != before {
		t.Fatalf("Head moved from %q to %q after a rolled-back Update", before, after)
	}
	got, _ := since(t, f, "", 0)
	sameChanges(t, got, kept)
	next := emit(t, f, f.Change("repo-a", 9))
	got, _ = since(t, f, before, 0)
	sameChanges(t, got, next)
}

func feedInvalid(t *testing.T, f FeedFixture) {
	for _, c := range []store.Cursor{"garbage", "x.y.z", "\x00"} {
		_, _, err := f.Feed.Since(t.Context(), store.Page{Cursor: c})
		IsErr(t, err, store.ErrInvalidCursor, "Since("+string(c)+")")
	}
}

func feedExpiredByAge(t *testing.T, f FeedFixture) {
	start, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	emit(t, f, batch(f, "repo-a", 0, 3)...)
	mid, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	f.Clock.Advance(store.FeedRetention + time.Hour)
	recent := emit(t, f, batch(f, "repo-a", 3, 2)...)
	NoErr(t, f.Feed.Compact(t.Context(), f.Clock.Now().Add(-store.FeedRetention), 0), "Compact")

	_, _, err = f.Feed.Since(t.Context(), store.Page{Cursor: start})
	IsErr(t, err, store.ErrCursorExpired, "Since(cursor before compacted rows)")
	IsErr(t, f.Feed.Wait(t.Context(), start), store.ErrCursorExpired, "Wait(cursor before compacted rows)")
	got, _ := since(t, f, mid, 0)
	sameChanges(t, got, recent)
	got, _ = since(t, f, "", 0)
	sameChanges(t, got, recent)
}

func feedExpiredByRows(t *testing.T, f FeedFixture) {
	start, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	a := emit(t, f, batch(f, "repo-a", 0, 5)...)
	b := emit(t, f, batch(f, "repo-b", 0, 2)...)
	_, afterThird := since(t, f, start, 3)
	_, afterSecond := since(t, f, start, 2)
	// Keep the newest 2 rows per repository: repo-a's first three go, repo-b keeps both.
	NoErr(t, f.Feed.Compact(t.Context(), time.Time{}, 2), "Compact")

	_, _, err = f.Feed.Since(t.Context(), store.Page{Cursor: afterSecond})
	IsErr(t, err, store.ErrCursorExpired, "Since(cursor before a dropped row)")
	got, _ := since(t, f, afterThird, 0)
	sameChanges(t, got, append(append([]store.Change{}, a[3:]...), b...))
}

func feedExpiredPastHead(t *testing.T, f FeedFixture) {
	emit(t, f, batch(f, "repo-a", 0, 2)...)
	head, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	ahead := f.CursorPastHead(head, 3)
	_, _, err = f.Feed.Since(t.Context(), store.Page{Cursor: ahead})
	IsErr(t, err, store.ErrCursorExpired, "Since(cursor past the head)")
	IsErr(t, f.Feed.Wait(t.Context(), ahead), store.ErrCursorExpired, "Wait(cursor past the head)")
}

func feedEpochReset(t *testing.T, f FeedFixture) {
	emit(t, f, batch(f, "repo-a", 0, 2)...)
	old, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")
	fresh := f.Rebuild(t)
	want := emit(t, fresh, batch(fresh, "repo-a", 0, 3)...)
	_, _, err = fresh.Feed.Since(t.Context(), store.Page{Cursor: old})
	IsErr(t, err, store.ErrCursorExpired, "Since(cursor from another epoch)")
	IsErr(t, fresh.Feed.Wait(t.Context(), old), store.ErrCursorExpired, "Wait(cursor from another epoch)")
	got, _ := since(t, fresh, "", 0)
	sameChanges(t, got, want)
}

func feedWait(t *testing.T, f FeedFixture) {
	start, err := f.Feed.Head(t.Context())
	NoErr(t, err, "Head")

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	IsErr(t, f.Feed.Wait(ctx, start), context.DeadlineExceeded, "Wait with nothing new")

	woke := make(chan error, 1)
	go func() { woke <- f.Feed.Wait(t.Context(), start) }()
	select {
	case err := <-woke:
		t.Fatalf("Wait returned %v before any change", err)
	case <-time.After(20 * time.Millisecond):
	}
	emit(t, f, f.Change("repo-a", 0))
	select {
	case err := <-woke:
		NoErr(t, err, "Wait")
	case <-time.After(10 * time.Second):
		t.Fatal("Wait did not wake after a commit")
	}
	NoErr(t, f.Feed.Wait(t.Context(), start), "Wait(cursor behind head)")
}
