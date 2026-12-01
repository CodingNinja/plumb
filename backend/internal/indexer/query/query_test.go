package query

import (
	"errors"
	"testing"
)

func TestNewRefusesMissingDeps(t *testing.T) {
	if _, err := New(Deps{}); !errors.Is(err, ErrDeps) {
		t.Fatalf("New(Deps{}) = %v, want ErrDeps", err)
	}
}

func TestBound(t *testing.T) {
	for in, want := range map[int]int{-1: DefaultLimit, 0: DefaultLimit, 7: 7, MaxLimit: MaxLimit, MaxLimit + 1: MaxLimit} {
		if got := Bound(in); got != want {
			t.Errorf("Bound(%d) = %d, want %d", in, got, want)
		}
	}
}
