package store

// Cursor is an opaque position in a list (S9). Callers pass back what a previous page returned and never build or
// parse one; the empty cursor means the start.
type Cursor string

// The limits every list method keeps (S10).
const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

// Page asks for one page of a list.
type Page struct {
	Cursor Cursor
	Limit  int
}

// Normalize returns p with its limit made usable: 0 or less means DefaultLimit, and more than MaxLimit is clamped to
// MaxLimit.
func (p Page) Normalize() Page {
	switch {
	case p.Limit <= 0:
		p.Limit = DefaultLimit
	case p.Limit > MaxLimit:
		p.Limit = MaxLimit
	}
	return p
}
