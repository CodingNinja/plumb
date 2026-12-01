package contract_test

import (
	"errors"
	"fmt"
	"testing"

	"plumb.app/backend/internal/git/contract"
)

func TestParseVersion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want contract.Version
	}{
		{"git version 2.40.1", contract.Version{Major: 2, Minor: 40, Patch: 1}},
		{"git version 2.40.1\n", contract.Version{Major: 2, Minor: 40, Patch: 1}},
		{"git version 2.39.5 (Apple Git-154)", contract.Version{Major: 2, Minor: 39, Patch: 5}},
		{"2.45.1.windows.1", contract.Version{Major: 2, Minor: 45, Patch: 1}},
		{"git version 2.45.1.windows.1", contract.Version{Major: 2, Minor: 45, Patch: 1}},
		{"git version 2.36", contract.Version{Major: 2, Minor: 36}},
		{"git version 2.47.0-rc1", contract.Version{Major: 2, Minor: 47, Patch: 0}},
	}
	for _, c := range cases {
		got, err := contract.ParseVersion(c.in)
		if err != nil {
			t.Errorf("ParseVersion(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseVersion(%q) = %v, want %v", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", "git version", "git version x.y", "2", "hello 2.40.1"} {
		if v, err := contract.ParseVersion(bad); err == nil {
			t.Errorf("ParseVersion(%q) = %v, want an error", bad, v)
		}
	}
}

func TestVersionCompare(t *testing.T) {
	t.Parallel()
	v := func(a, b, c int) contract.Version { return contract.Version{Major: a, Minor: b, Patch: c} }
	cases := []struct {
		a, b contract.Version
		want int
	}{
		{v(2, 40, 1), v(2, 40, 1), 0},
		{v(2, 35, 9), contract.MinimumSupported, -1},
		{v(2, 36, 0), contract.MinimumSupported, 0},
		{v(2, 44, 9), contract.Recommended, -1},
		{v(2, 45, 1), contract.Recommended, 1},
		{v(3, 0, 0), v(2, 99, 99), 1},
	}
	for _, c := range cases {
		if got := c.a.Compare(c.b); got != c.want {
			t.Errorf("%v.Compare(%v) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if got := v(2, 40, 1).String(); got != "2.40.1" {
		t.Errorf("String() = %q", got)
	}
	old := contract.Executable{Path: "/usr/bin/git", Version: v(2, 35, 0)}
	cur := contract.Executable{Path: "/usr/bin/git", Version: v(2, 40, 1)}
	rec := contract.Executable{Path: "/usr/bin/git", Version: v(2, 45, 0)}
	if old.Supported() || !cur.Supported() || cur.MeetsRecommended() || !rec.MeetsRecommended() {
		t.Errorf("Supported/MeetsRecommended wrong: %v %v %v", old.Supported(), cur.Supported(), rec.MeetsRecommended())
	}
}

func TestLaneRank(t *testing.T) {
	t.Parallel()
	want := map[contract.Lane]int{contract.P0: 0, contract.P1: 1, contract.P2: 2, contract.P3: 3, "": 2, "P9": 2}
	for lane, rank := range want {
		if got := lane.Rank(); got != rank {
			t.Errorf("Lane(%q).Rank() = %d, want %d", lane, got, rank)
		}
	}
}

func TestErrorsMatch(t *testing.T) {
	t.Parallel()
	wrapped := fmt.Errorf("status: %w", &contract.DubiousOwnershipError{Path: "/r", FixLine: "git config --global --add safe.directory /r"})
	var dub *contract.DubiousOwnershipError
	if !errors.As(wrapped, &dub) || dub.Path != "/r" {
		t.Errorf("errors.As DubiousOwnershipError failed: %v", wrapped)
	}
	var exitErr *contract.ExitError
	if !errors.As(fmt.Errorf("x: %w", &contract.ExitError{Code: 3, Stderr: "boom"}), &exitErr) || exitErr.Code != 3 {
		t.Errorf("errors.As ExitError failed")
	}
	if got := (&contract.ExitError{Code: 3, Stderr: "boom"}).Error(); got != "git exited with status 3: boom" {
		t.Errorf("ExitError.Error() = %q", got)
	}
	if !errors.Is(fmt.Errorf("x: %w", contract.ErrNotAllowed), contract.ErrNotAllowed) {
		t.Errorf("errors.Is ErrNotAllowed failed")
	}
}
