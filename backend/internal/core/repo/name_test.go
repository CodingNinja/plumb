package repo

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanDisplayName(t *testing.T) {
	cases := []struct {
		in, want string
		err      error
	}{
		{"  Plumb docs  ", "Plumb docs", nil},
		{"Plumb\n\tdocs", "Plumb docs", nil},
		{"   ", "", ErrDisplayNameEmpty},
		{"", "", ErrDisplayNameEmpty},
		{strings.Repeat("é", MaxDisplayNameLength), strings.Repeat("é", MaxDisplayNameLength), nil},
		{strings.Repeat("a", MaxDisplayNameLength+1), "", ErrDisplayNameTooLong},
	}
	for _, c := range cases {
		got, err := CleanDisplayName(c.in)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("CleanDisplayName(%q) = %q, %v; want %q, %v", c.in, got, err, c.want, c.err)
		}
	}
}
