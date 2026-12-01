// Package storetest holds the backend-independent contract suites of the store interfaces (AM1 §4.5). A backend's
// own test builds a fixture and calls the suite's Run function; any later backend must pass the same suite.
package storetest

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// Clock is a settable clock (S14) for suites: backends under test take it as their injected clock, and the suite
// moves it. It is safe for concurrent use.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock returns a clock standing at start (in UTC).
func NewClock(start time.Time) *Clock { return &Clock{now: start.UTC()} }

// Now returns the clock's current instant.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward by d.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// Epoch is the instant suites start their clocks at: a fixed UTC time with no sub-millisecond part, so values
// survive a store that keeps Unix milliseconds.
var Epoch = time.Date(2026, time.November, 25, 9, 0, 0, 0, time.UTC)

// NoErr fails the test at once if err is not nil.
func NoErr(t testing.TB, err error, what string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

// IsErr fails the test unless errors.Is(err, want).
func IsErr(t testing.TB, err, want error, what string) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("%s: error = %v, want %v", what, err, want)
	}
}
