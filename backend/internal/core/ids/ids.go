// Package ids holds Plumb's identifier for authoritative rows: a UUIDv7 (RFC 9562 §5.7, AM1 §12 S8). Derived rows
// use content hashes instead (A3), and database row ids never appear in the protocol.
package ids

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
	"uuid"

	"plumb.app/backend/internal/core/clock"
)

// ErrInvalidID reports a string that is not a canonical UUIDv7.
var ErrInvalidID = errors.New("invalid id")

// ID is a UUIDv7. The zero value means "no id" and prints as "". IDs are comparable, so they work as map keys, and
// Compare orders them by creation time (to the millisecond, then by the generator's sequence).
type ID struct {
	u uuid.UUID
}

const (
	version7    = 7
	variantRFC  = 0b10
	seqBits     = 12
	seqMax      = 1<<seqBits - 1
	seqSeedMask = 1<<(seqBits-1) - 1 // a fresh millisecond starts in the lower half of the range, leaving room to count
	timeMask    = 1<<48 - 1
)

// Parse accepts only the canonical form: 36 characters, lowercase hex with hyphens, version 7, RFC 9562 variant.
// Storage compares ids as text, so a second spelling of the same id would be a second id.
func Parse(s string) (ID, error) {
	u, err := uuid.Parse(s)
	if err != nil || u.String() != s || u[6]>>4 != version7 || u[8]>>6 != variantRFC {
		return ID{}, fmt.Errorf("%w: %q", ErrInvalidID, s)
	}
	return ID{u: u}, nil
}

// String returns the canonical form, or "" for the zero value.
func (id ID) String() string {
	if id.IsZero() {
		return ""
	}
	return id.u.String()
}

// IsZero reports whether id is the zero value.
func (id ID) IsZero() bool {
	return id.u == uuid.UUID{}
}

// Time returns the millisecond timestamp the id carries, in UTC; the zero value returns the Unix epoch.
func (id ID) Time() time.Time {
	var b [8]byte
	copy(b[2:], id.u[:6])
	ms := int64(binary.BigEndian.Uint64(b[:])) //nolint:gosec // G115: the value has at most 48 bits, so it fits
	return time.UnixMilli(ms).UTC()
}

// Compare orders ids by their bytes (RFC 9562 §6.11), which for UUIDv7 is creation order; the zero value sorts first.
func (id ID) Compare(other ID) int {
	return id.u.Compare(other.u)
}

// MarshalText encodes the id in canonical form; the zero value encodes as "".
func (id ID) MarshalText() ([]byte, error) {
	return []byte(id.String()), nil
}

// UnmarshalText decodes and validates an id. An empty input decodes to the zero value.
func (id *ID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*id = ID{}
		return nil
	}
	parsed, err := Parse(string(text))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

// Source makes new ids. Implementations must be safe for concurrent use.
type Source interface {
	New() ID
}

// V7 is the v1 Source. It reads time from an injected clock (S14) and randomness from an injected reader, so tests
// get deterministic ids. Within one generator ids are strictly increasing, even when the clock stands still or steps
// back: RFC 9562 §6.2 method 1, a 12-bit counter in rand_a seeded randomly each new millisecond. When the counter
// runs out, the generator borrows the next millisecond.
type V7 struct {
	clock  clock.Clock
	random io.Reader

	mu     sync.Mutex
	lastMS int64
	seq    uint16
}

// NewV7 returns a generator. Production passes clock.System{} and crypto/rand.Reader.
func NewV7(c clock.Clock, random io.Reader) *V7 {
	return &V7{clock: c, random: random}
}

// New returns the next id. It panics if the random reader fails: crypto/rand.Reader never does (since Go 1.24 it
// crashes the program itself), and a test reader that runs dry is a broken test.
func (g *V7) New() ID {
	var u uuid.UUID
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, err := io.ReadFull(g.random, u[6:]); err != nil {
		panic(fmt.Sprintf("ids: random source failed: %v", err))
	}
	ms := g.clock.Now().UnixMilli()
	if ms > g.lastMS {
		g.lastMS = ms
		g.seq = binary.BigEndian.Uint16(u[6:8]) & seqSeedMask
	} else {
		g.seq++
		if g.seq > seqMax {
			g.lastMS++
			g.seq = 0
		}
	}
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(g.lastMS)&timeMask) //nolint:gosec // G115: lastMS is never negative here
	copy(u[:6], ts[2:])
	binary.BigEndian.PutUint16(u[6:8], version7<<seqBits|g.seq)
	u[8] = variantRFC<<6 | u[8]&0x3f
	return ID{u: u}
}
