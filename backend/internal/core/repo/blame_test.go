package repo

import "testing"

func TestLineRange(t *testing.T) {
	cases := []struct {
		r            LineRange
		whole, valid bool
	}{
		{LineRange{}, true, true},
		{LineRange{Start: 1, End: 1}, false, true},
		{LineRange{Start: 3, End: 10}, false, true},
		{LineRange{Start: 0, End: 4}, false, false},
		{LineRange{Start: 5, End: 4}, false, false},
		{LineRange{Start: -1, End: 2}, false, false},
	}
	for _, c := range cases {
		if c.r.Whole() != c.whole || c.r.Valid() != c.valid {
			t.Errorf("%+v: Whole %v Valid %v, want %v %v", c.r, c.r.Whole(), c.r.Valid(), c.whole, c.valid)
		}
	}
}
