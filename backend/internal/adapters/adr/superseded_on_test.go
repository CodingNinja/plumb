package adr_test

import (
	"testing"

	"plumb.app/backend/internal/adapters/contract"
)

// TestSupersededOnDateBy: "Superseded on <date> by [ADR-n](…)" names the replacement as well as "Superseded by ADR-n".
func TestSupersededOnDateBy(t *testing.T) {
	src := []byte("---\nstatus: superseded\n---\n\n# 4. Ship the tide chart first\n\n" +
		"Superseded on 2026-10-20 by [ADR-0007](0007-run-ingest-from-cron.md).\n\n" +
		"## Context\n\nSkippers want a chart early.\n\n## Decision\n\nWe ship the chart first.\n")
	out := extract(t, "docs/decisions/0004-ship-the-tide-chart-first.md", src)
	if len(out.Decisions) != 1 {
		t.Fatalf("decisions = %+v", out.Decisions)
	}
	if d := out.Decisions[0]; d.Status != contract.DecisionSuperseded || d.SupersededByKey != "adr:0007" {
		t.Errorf("status %q, superseded by %q; want superseded by adr:0007", d.Status, d.SupersededByKey)
	}
}
