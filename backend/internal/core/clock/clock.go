// Package clock is the only place Plumb code reads the wall clock (AM1 §12 S14).
// Everything else receives a Clock as a dependency. Engines never take one: they get as_of as an input.
package clock

import "time"

// Clock reports the current instant. Implementations must be safe for concurrent use.
type Clock interface {
	Now() time.Time
}

// System is the real wall clock, always in UTC.
type System struct{}

// Now returns the current UTC time.
func (System) Now() time.Time { return time.Now().UTC() }

// Fixed always returns the same instant; for tests that need a constant time outside a synctest bubble.
type Fixed time.Time

// Now returns the fixed instant.
func (f Fixed) Now() time.Time { return time.Time(f) }
