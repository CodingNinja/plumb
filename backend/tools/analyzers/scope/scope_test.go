package scope_test

import (
	"testing"

	"plumb.app/backend/tools/analyzers/scope"
)

func TestHasPathSegments(t *testing.T) {
	cases := []struct {
		path string
		seq  string
		want bool
	}{
		{"plumb.app/backend/internal/engines", "internal/engines", true},
		{"plumb.app/backend/internal/engines/x/y", "internal/engines", true},
		{"plumb.app/backend/internal/engines_test", "internal/engines", true},
		{"plumb.app/backend/internal/engines [plumb.app/backend/internal/engines.test]", "internal/engines", true},
		{"plumb.app/backend/internal/enginesx", "internal/engines", false},
		{"plumb.app/backend/internal/store/sqlite", "internal/store", true},
		{"plumb.app/backend/internal/storetest", "internal/store", false},
	}
	for _, c := range cases {
		if got := scope.HasPathSegments(c.path, c.seq); got != c.want {
			t.Errorf("HasPathSegments(%q, %q) = %v, want %v", c.path, c.seq, got, c.want)
		}
	}
}
