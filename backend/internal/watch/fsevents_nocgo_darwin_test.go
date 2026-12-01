//go:build darwin && !cgo

package watch

import (
	"errors"
	"testing"
)

func TestFSEventsWithoutCgoIsUnavailable(t *testing.T) {
	b := Default()
	if b.Name() != "fsevents" || !errors.Is(b.Available(), ErrUnavailable) {
		t.Fatalf("got %s %v", b.Name(), b.Available())
	}
	if _, err := b.Watch(t.Context(), Options{Roots: []string{"/tmp"}}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
