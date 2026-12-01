### m1-03-fixture-positions · 2026-11-13 · M1 · Time-based plants use daysBeforeHead
Context: "untouched 40 days", "last touched 7 months before HEAD" and "created 20 days ago" depend on the final dates.
Decision: These use `.daysBeforeHead(n)`, which picks the last slot at least n days before HEAD, so the real age is n to about n+10 days (quiet stretches in the schedule). Tests accept 40-50 and 213-225 days. Everything else uses `.fraction`. The only commit claim is agentBurst's, at `.daysBeforeHead(20)`; the telltale base must not claim that slot.
Why: Dates exist only after the fill policy fixes the main length.
Revisit if: Position gains an exact-age form.
