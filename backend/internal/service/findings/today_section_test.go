package findings

import (
	"testing"
	"time"

	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
)

// An item the attention engine filed under later is shown under later, not needs you; a person's kept or flagged
// mark still wins, and a resolving mark still resolves it (gf-06).
func TestSectionOfHonoursTheEnginesLaterList(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000).UTC()
	mark := func(m store.AttentionMark, until int64) *ledgerview.AttentionMark {
		return &ledgerview.AttentionMark{Mark: string(m), Until: until, At: now.UnixMilli() - 1000}
	}
	cases := []struct {
		name string
		m    *ledgerview.AttentionMark
		list string
		want gen.TodaySection
	}{
		{"no mark, engine says later", &ledgerview.AttentionMark{}, attention.ListLater, gen.TodaySectionLater},
		{"no mark, engine says needs you", &ledgerview.AttentionMark{}, attention.ListNeedsYou, gen.TodaySectionNeedsYou},
		{"no mark, no list (old item)", &ledgerview.AttentionMark{}, "", gen.TodaySectionNeedsYou},
		{"kept beats later", mark(store.MarkKept, 0), attention.ListLater, gen.TodaySectionNeedsYou},
		{"flagged beats later", mark(store.MarkFlaggedForMac, 0), attention.ListLater, gen.TodaySectionNeedsYou},
		{"done is resolved", mark(store.MarkDone, 0), attention.ListLater, gen.TodaySectionResolved},
		{"snooze still running is later", mark(store.MarkSnoozed, now.UnixMilli()+1000), attention.ListNeedsYou, gen.TodaySectionLater},
		{"snooze run out follows the engine", mark(store.MarkSnoozed, now.UnixMilli()-1000), attention.ListNeedsYou, gen.TodaySectionNeedsYou},
	}
	for _, c := range cases {
		if got, _ := sectionOf(c.m, now, c.list); got != c.want {
			t.Errorf("%s: section %q, want %q", c.name, got, c.want)
		}
	}
}
