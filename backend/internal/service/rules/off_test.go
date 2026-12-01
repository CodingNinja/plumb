package rules

import "testing"

// The user's explicit choice hides a check's findings, whatever their severity: the check's name is all that counts.
func TestIsOffIsTheUsersChoice(t *testing.T) {
	off := []string{"integrity.broken_link"}
	for _, c := range []struct {
		rule string
		want bool
	}{
		{"integrity.broken_link", true},
		{"orphans.orphan_doc", false},
	} {
		if got := IsOff(off, c.rule); got != c.want {
			t.Errorf("IsOff(%s) = %v, want %v", c.rule, got, c.want)
		}
	}
	if IsOff(nil, "integrity.broken_link") {
		t.Error("with nothing turned off, no check is off")
	}
}
