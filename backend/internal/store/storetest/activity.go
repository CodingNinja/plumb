package storetest

import (
	"context"
	"testing"
	"time"

	"plumb.app/backend/internal/store"
)

// ActivityKind names a kind of telemetry row a fixture can seed and count. The suite needs only one kind per
// retention rule: ordinary history (events) and the egress payload copies that always go after 30 days.
type ActivityKind string

// The kinds the suite seeds.
const (
	// ActivityEvent is an ordinary history row (an agent event), kept for the retention.
	ActivityEvent ActivityKind = "event"
	// ActivityEgress is an egress payload copy, kept for 30 days whatever the retention.
	ActivityEgress ActivityKind = "egress"
	// ActivityTranscript is an imported transcript with an event, deleted together once it expires.
	ActivityTranscript ActivityKind = "transcript"
)

// ActivityFixture is one backend's activity log under test.
type ActivityFixture struct {
	// Log is the log under test.
	Log store.ActivityLog
	// Clock is the backend's injected clock; Prune measures age against it.
	Clock *Clock
	// Seed adds one row of kind k per element of at, each stamped with that instant.
	Seed func(ctx context.Context, k ActivityKind, at ...time.Time) error
	// Count returns how many rows of kind k exist.
	Count func(ctx context.Context, k ActivityKind) (int, error)
}

// RunActivityLog runs the store.ActivityLog contract against fresh fixtures from open.
func RunActivityLog(t *testing.T, open func(t *testing.T) ActivityFixture) {
	t.Run("RetentionDefaultsTo90", func(t *testing.T) { activityDefault(t, open(t)) })
	t.Run("SetRetention", func(t *testing.T) { activitySet(t, open(t)) })
	t.Run("InvalidRetention", func(t *testing.T) { activityInvalid(t, open(t)) })
	t.Run("PruneBoundary90", func(t *testing.T) { activityBoundary(t, open(t), 90) })
	t.Run("PruneBoundary30", func(t *testing.T) { activityBoundary(t, open(t), 30) })
	t.Run("PruneBoundary365", func(t *testing.T) { activityBoundary(t, open(t), 365) })
	t.Run("EgressGoesAt30With90", func(t *testing.T) { activityEgress(t, open(t), 90) })
	t.Run("EgressGoesAt30With365", func(t *testing.T) { activityEgress(t, open(t), 365) })
	t.Run("TranscriptsGoWithTheirEvents", func(t *testing.T) { activityTranscripts(t, open(t)) })
	t.Run("PruneIsRepeatable", func(t *testing.T) { activityRepeat(t, open(t)) })
	t.Run("PruneBeyondOneBatch", func(t *testing.T) { activityBig(t, open(t)) })
	t.Run("PruneHonoursCancellation", func(t *testing.T) { activityCancel(t, open(t)) })
}

func day(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func activityCount(t *testing.T, f ActivityFixture, k ActivityKind, want int, what string) {
	t.Helper()
	got, err := f.Count(t.Context(), k)
	NoErr(t, err, "Count "+string(k))
	if got != want {
		t.Fatalf("%s: %d %s rows, want %d", what, got, k, want)
	}
}

func activityDefault(t *testing.T, f ActivityFixture) {
	got, err := f.Log.Retention(t.Context())
	NoErr(t, err, "Retention")
	if got != store.DefaultRetentionDays {
		t.Fatalf("default retention = %d, want %d", got, store.DefaultRetentionDays)
	}
}

func activitySet(t *testing.T, f ActivityFixture) {
	for _, days := range []int{30, 365, 90, 30} {
		NoErr(t, f.Log.SetRetention(t.Context(), days), "SetRetention")
		got, err := f.Log.Retention(t.Context())
		NoErr(t, err, "Retention")
		if got != days {
			t.Fatalf("retention after SetRetention(%d) = %d", days, got)
		}
	}
}

func activityInvalid(t *testing.T, f ActivityFixture) {
	NoErr(t, f.Log.SetRetention(t.Context(), 365), "SetRetention")
	for _, days := range []int{-1, 0, 1, 29, 31, 89, 91, 364, 366, 3650} {
		IsErr(t, f.Log.SetRetention(t.Context(), days), store.ErrInvalidRetention, "SetRetention invalid")
	}
	got, err := f.Log.Retention(t.Context())
	NoErr(t, err, "Retention")
	if got != 365 {
		t.Fatalf("a rejected value changed the retention to %d", got)
	}
}

// activityBoundary seeds events 1 day younger, exactly as old as, and 1 day older than the retention: only the
// oldest goes (a row exactly as old as the retention is kept).
func activityBoundary(t *testing.T, f ActivityFixture, days int) {
	now := f.Clock.Now()
	NoErr(t, f.Log.SetRetention(t.Context(), days), "SetRetention")
	NoErr(t, f.Seed(t.Context(), ActivityEvent, now.Add(-day(days-1)), now.Add(-day(days)), now.Add(-day(days+1))), "Seed")
	res, err := f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	if res.RetentionDays != days || res.Total() != 1 {
		t.Fatalf("Prune = %+v, want one row deleted at %d days", res, days)
	}
	activityCount(t, f, ActivityEvent, 2, "after prune")
	// A day later the boundary row is the one over the line.
	f.Clock.Advance(day(1))
	res, err = f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	if res.Total() != 1 {
		t.Fatalf("second Prune = %+v, want one more row deleted", res)
	}
	activityCount(t, f, ActivityEvent, 1, "after second prune")
}

// activityEgress: egress copies go at 30 days even with a retention of 90 or 365, and an ordinary row of the same
// age stays.
func activityEgress(t *testing.T, f ActivityFixture, days int) {
	now := f.Clock.Now()
	NoErr(t, f.Log.SetRetention(t.Context(), days), "SetRetention")
	NoErr(t, f.Seed(t.Context(), ActivityEgress, now.Add(-day(29)), now.Add(-day(30)), now.Add(-day(31))), "Seed egress")
	NoErr(t, f.Seed(t.Context(), ActivityEvent, now.Add(-day(31))), "Seed event")
	_, err := f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	activityCount(t, f, ActivityEgress, 2, "egress after prune")
	activityCount(t, f, ActivityEvent, 1, "event after prune")
	f.Clock.Advance(day(1)) // the copy that was exactly 30 days old is now 31
	_, err = f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	activityCount(t, f, ActivityEgress, 1, "egress a day later")
	activityCount(t, f, ActivityEvent, 1, "event a day later")
}

func activityTranscripts(t *testing.T, f ActivityFixture) {
	now := f.Clock.Now()
	NoErr(t, f.Seed(t.Context(), ActivityTranscript, now.Add(-day(91)), now.Add(-day(89))), "Seed")
	_, err := f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	activityCount(t, f, ActivityTranscript, 1, "after prune")
}

func activityRepeat(t *testing.T, f ActivityFixture) {
	now := f.Clock.Now()
	NoErr(t, f.Seed(t.Context(), ActivityEvent, now.Add(-day(100)), now.Add(-day(1))), "Seed")
	first, err := f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	second, err := f.Log.Prune(t.Context())
	NoErr(t, err, "Prune again")
	if first.Total() != 1 || second.Total() != 0 || len(second.Deleted) != 0 {
		t.Fatalf("first = %+v, second = %+v, want 1 then nothing", first, second)
	}
}

// activityBig seeds more expired rows than one bounded batch deletes (S10); Prune must still remove them all.
func activityBig(t *testing.T, f ActivityFixture) {
	const expired = 12_000
	old := f.Clock.Now().Add(-day(120))
	ats := make([]time.Time, expired)
	for i := range ats {
		ats[i] = old.Add(time.Duration(i) * time.Second)
	}
	NoErr(t, f.Seed(t.Context(), ActivityEvent, ats...), "Seed expired")
	NoErr(t, f.Seed(t.Context(), ActivityEvent, f.Clock.Now()), "Seed fresh")
	res, err := f.Log.Prune(t.Context())
	NoErr(t, err, "Prune")
	if res.Total() != expired {
		t.Fatalf("Prune deleted %d rows, want %d", res.Total(), expired)
	}
	activityCount(t, f, ActivityEvent, 1, "after prune")
}

func activityCancel(t *testing.T, f ActivityFixture) {
	NoErr(t, f.Seed(t.Context(), ActivityEvent, f.Clock.Now().Add(-day(200))), "Seed")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Log.Prune(ctx); err == nil {
		t.Fatal("Prune with a cancelled context returned no error")
	}
	activityCount(t, f, ActivityEvent, 1, "after cancelled prune")
}
