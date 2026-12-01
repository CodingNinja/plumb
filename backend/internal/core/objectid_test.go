package core

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
)

func TestParseObjectID(t *testing.T) {
	sha1 := strings.Repeat("a1", 20)
	sha256 := strings.Repeat("0f", 32)
	for s, algo := range map[string]HashAlgo{sha1: HashSHA1, sha256: HashSHA256} {
		o, err := ParseObjectID(s)
		if err != nil || o.String() != s || o.Algo() != algo {
			t.Errorf("ParseObjectID(%q) = %q (algo %d), %v", s, o, o.Algo(), err)
		}
		again, _ := ParseObjectID(s)
		if o != again {
			t.Errorf("ParseObjectID(%q) twice gave unequal values", s)
		}
	}
	for _, s := range []string{"", strings.Repeat("A1", 20), strings.Repeat("a", 39), strings.Repeat("g", 40), strings.Repeat("a", 41)} {
		if _, err := ParseObjectID(s); !errors.Is(err, ErrInvalidObjectID) {
			t.Errorf("ParseObjectID(%q) err = %v, want ErrInvalidObjectID", s, err)
		}
	}
}

func TestObjectIDZeroCompareJSON(t *testing.T) {
	var zero ObjectID
	if !zero.IsZero() || zero.String() != "" || zero.Algo() != 0 {
		t.Error("zero ObjectID is not empty")
	}
	a, _ := ParseObjectID(strings.Repeat("a", 40))
	a2, _ := ParseObjectID(strings.Repeat("a", 40))
	b, _ := ParseObjectID(strings.Repeat("b", 40))
	if zero.Compare(a) >= 0 || a.Compare(b) >= 0 || b.Compare(a) <= 0 || a.Compare(a2) != 0 {
		t.Error("Compare order is wrong")
	}
	type row struct {
		Commit ObjectID `json:"commit"`
		None   ObjectID `json:"none"`
	}
	data, err := json.Marshal(row{Commit: a})
	if err != nil {
		t.Fatal(err)
	}
	var back row
	if err := json.Unmarshal(data, &back); err != nil || back.Commit != a || !back.None.IsZero() {
		t.Errorf("round trip of %s = %+v, %v", data, back, err)
	}
	if err := json.Unmarshal([]byte(`{"commit":"xyz"}`), &back); !errors.Is(err, ErrInvalidObjectID) {
		t.Errorf("bad id err = %v, want ErrInvalidObjectID", err)
	}
}
