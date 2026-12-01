package findings_test

import (
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// The held_by_quiet_start rows, the held_count and the held_by_quiet_start filter agree (m89-09 d).
func TestM89HeldByQuietStartAgrees(t *testing.T) {
	h := newHarness(t)
	all := h.list("confirmed", "suspected", "resolved", "dismissed")
	flagged := 0
	for i := range all.Findings {
		if all.Findings[i].HeldByQuietStart {
			flagged++
		}
	}
	if len(all.Findings) < 200 && int64(flagged) != all.HeldCount {
		t.Fatalf("rows flagged %d, held_count %d", flagged, all.HeldCount)
	}
	var held gen.FindingsListResult
	h.must(gen.MethodFindingsList, map[string]any{"scope": h.scope(), "states": []string{"confirmed", "suspected", "resolved", "dismissed"},
		"held_by_quiet_start": true, "limit": 200}, &held)
	for i := range held.Findings {
		if !held.Findings[i].HeldByQuietStart {
			t.Fatalf("filter returned a finding that is not held: %s", held.Findings[i].FindingID)
		}
	}
	if int64(len(held.Findings)) != min(held.HeldCount, 200) || held.HeldCount != all.HeldCount {
		t.Fatalf("filtered %d rows, held_count %d (unfiltered %d)", len(held.Findings), held.HeldCount, all.HeldCount)
	}
	t.Logf("%d findings, %d held by the quiet start", len(all.Findings), all.HeldCount)
}
