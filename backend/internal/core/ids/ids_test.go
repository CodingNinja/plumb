package ids

import (
	"bytes"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"sync"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
)

// steppingClock returns the instants it holds, one per call, then repeats the last.
type steppingClock struct {
	mu    sync.Mutex
	times []time.Time
}

func (c *steppingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.times[0]
	if len(c.times) > 1 {
		c.times = c.times[1:]
	}
	return t
}

var epoch = time.Date(2026, 11, 25, 9, 30, 0, 123_000_000, time.UTC)

func TestV7Layout(t *testing.T) {
	g := NewV7(clock.Fixed(epoch), bytes.NewReader(bytes.Repeat([]byte{0xff}, 10)))
	id := g.New()
	s := id.String()
	if len(s) != 36 || s[14] != '7' {
		t.Fatalf("New() = %q, want a version 7 canonical uuid", s)
	}
	if c := s[19]; c != '8' && c != '9' && c != 'a' && c != 'b' {
		t.Errorf("variant nibble = %c, want 8, 9, a or b", c)
	}
	if !id.Time().Equal(epoch) {
		t.Errorf("Time() = %v, want %v", id.Time(), epoch)
	}
	// With all-ones randomness the fresh-millisecond counter seed is 0x7ff (the top counter bit is cleared).
	if got := s[15:18]; got != "7ff" {
		t.Errorf("rand_a = %q, want 7ff", got)
	}
	if got := s[20:]; got != "fff-ffffffffffff" {
		t.Errorf("rand_b = %q, want all ones", got)
	}
}

func TestV7Deterministic(t *testing.T) {
	seed := bytes.Repeat([]byte{0x12, 0x34, 0x56, 0x78, 0x9a}, 4)
	a := NewV7(clock.Fixed(epoch), bytes.NewReader(seed)).New()
	b := NewV7(clock.Fixed(epoch), bytes.NewReader(seed)).New()
	if a != b {
		t.Errorf("same clock and randomness gave %s and %s", a, b)
	}
}

func TestV7Monotonic(t *testing.T) {
	later := epoch.Add(5 * time.Millisecond)
	// Stand still, step back, then move forward: ids keep increasing throughout.
	clk := &steppingClock{times: []time.Time{epoch, epoch, epoch.Add(-time.Second), later, later}}
	g := NewV7(clk, rand.Reader)
	prev := g.New()
	for i := range 4 {
		next := g.New()
		if prev.Compare(next) >= 0 {
			t.Fatalf("id %d: %s is not after %s", i+1, next, prev)
		}
		prev = next
	}
	if !prev.Time().Equal(later) {
		t.Errorf("after the clock moved on, Time() = %v, want %v", prev.Time(), later)
	}
}

func TestV7CounterOverflowBorrowsNextMillisecond(t *testing.T) {
	g := NewV7(clock.Fixed(epoch), rand.Reader)
	prev := g.New()
	for range seqMax + 1 {
		next := g.New()
		if prev.Compare(next) >= 0 {
			t.Fatalf("%s is not after %s", next, prev)
		}
		prev = next
	}
	if !prev.Time().After(epoch) {
		t.Errorf("4096 ids in one millisecond should borrow the next one; Time() = %v", prev.Time())
	}
}

func TestV7Concurrent(t *testing.T) {
	g := NewV7(clock.System{}, rand.Reader)
	const workers, each = 8, 500
	var mu sync.Mutex
	seen := make(map[ID]bool, workers*each)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range each {
				id := g.New()
				mu.Lock()
				seen[id] = true
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(seen) != workers*each {
		t.Errorf("got %d distinct ids, want %d", len(seen), workers*each)
	}
}

func TestV7PanicsOnRandomFailure(t *testing.T) {
	g := NewV7(clock.Fixed(epoch), bytes.NewReader(nil))
	defer func() {
		if recover() == nil {
			t.Error("New() with an empty reader did not panic")
		}
	}()
	g.New()
}

func TestParse(t *testing.T) {
	const good = "019abf3e-5c2b-7d41-8e6f-0a1b2c3d4e5f"
	id, err := Parse(good)
	if err != nil || id.String() != good {
		t.Fatalf("Parse(%q) = %q, %v", good, id, err)
	}
	bad := []string{
		"",
		"019ABF3E-5C2B-7D41-8E6F-0A1B2C3D4E5F",   // uppercase
		"019abf3e5c2b7d418e6f0a1b2c3d4e5f",       // no hyphens
		"{019abf3e-5c2b-7d41-8e6f-0a1b2c3d4e5f}", // braces
		"urn:uuid:019abf3e-5c2b-7d41-8e6f-0a1b2c3d4e5f",
		"019abf3e-5c2b-4d41-8e6f-0a1b2c3d4e5f", // version 4
		"019abf3e-5c2b-7d41-ce6f-0a1b2c3d4e5f", // wrong variant
		"00000000-0000-0000-0000-000000000000", // nil
		"019abf3e-5c2b-7d41-8e6f-0a1b2c3d4e5",  // short
	}
	for _, s := range bad {
		if _, err := Parse(s); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalidID", s, err)
		}
	}
}

func TestZeroAndJSON(t *testing.T) {
	var zero ID
	if !zero.IsZero() || zero.String() != "" {
		t.Errorf("zero value: IsZero %v, String %q", zero.IsZero(), zero.String())
	}
	id := NewV7(clock.Fixed(epoch), rand.Reader).New()
	if zero.Compare(id) >= 0 {
		t.Error("the zero value should sort first")
	}
	type row struct {
		ID    ID `json:"id"`
		Empty ID `json:"empty"`
	}
	data, err := json.Marshal(row{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"` + id.String() + `","empty":""}`
	if string(data) != want {
		t.Errorf("Marshal = %s, want %s", data, want)
	}
	var back row
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != id || !back.Empty.IsZero() {
		t.Errorf("round trip = %+v, want %s and zero", back, id)
	}
	if err := json.Unmarshal([]byte(`{"id":"nope"}`), &back); !errors.Is(err, ErrInvalidID) {
		t.Errorf("Unmarshal of a bad id err = %v, want ErrInvalidID", err)
	}
}
