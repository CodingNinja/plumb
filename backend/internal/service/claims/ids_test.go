package claims

import (
	"errors"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
)

func TestClaimIDRoundTrip(t *testing.T) {
	d, err := core.ParseDocUID("d_aaaaaaaaaaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	c, err := core.ParseContentOID("0123456789abcdef0123456789abcdef01234567")
	if err != nil {
		t.Fatal(err)
	}
	repoID := "01a211ee-ea80-7008-9d9d-1569f707065a"
	got, err := parseID(makeID(repoID, d, c, "abc123", 7))
	if err != nil {
		t.Fatal(err)
	}
	if got.repo != repoID || got.doc != d || got.content != c || got.ordinal != 7 || got.key != "abc123" {
		t.Fatalf("round trip = %+v", got)
	}
	for _, bad := range []string{"", "x", "a.b.c.d.e", repoID + ".d_aaaaaaaaaaaaaaaaaaaa.zz.k.1"} {
		if _, err := parseID(bad); !errors.Is(err, gen.ErrInvalidParams) {
			t.Errorf("parseID(%q) = %v, want invalid_params", bad, err)
		}
	}
}
