package host

import (
	"time"

	"plumb.app/backend/internal/core/clock"
)

// OffsetClock is the demo clock: it reads start when it is made and then advances with base, so the demo world's
// "now" is its as_of plus the time the daemon has run (S14: everything reads time from it).
type OffsetClock struct {
	base   clock.Clock
	start  time.Time
	origin time.Time
}

// NewOffsetClock returns a clock that reads start now and advances with base.
func NewOffsetClock(base clock.Clock, start time.Time) *OffsetClock {
	return &OffsetClock{base: base, start: start.UTC(), origin: base.Now()}
}

// Now implements clock.Clock.
func (c *OffsetClock) Now() time.Time { return c.start.Add(c.base.Now().Sub(c.origin)).UTC() }
