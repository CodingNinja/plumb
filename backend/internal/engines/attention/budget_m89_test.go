package attention

import "testing"

func TestM89IsHeld(t *testing.T) {
	p, err := withPartition(`{"kind":"finding"}`, ListLater, "2026-11-27", true)
	if err != nil || !IsHeld(p) {
		t.Fatalf("held payload %q %v", p, err)
	}
	if p, _ = withPartition(`{"kind":"finding"}`, ListLater, "2026-11-27", false); IsHeld(p) {
		t.Fatalf("not held payload %q", p)
	}
}
