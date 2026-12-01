# m6b-05: first-paint budget warns in shared gates

**Context.** The 5k-line first-paint budget (≤ 150 ms, BUILD_PROMPT §6 M6) was a hard assert. In the parallel land
gate it failed at 430 ms (load ~70) and timed out at load ~140; alone it passes (median ~105 ms, wall ~109 ms).

**Decision (PO, 2026-11-25).** In shared gates the test prints `WARN first paint: work …, wall … (budget 150 ms; load …)`
and stays green. With `PLUMB_PERF_STRICT=1` it asserts the **wall-clock** median ≤ 150 ms. M6b's acceptance runs it
that way under `tools/agents/quiet run` (quiet machine only). If a quiet run is over budget, acceptance still
continues: it is recorded as a perf notice for the PO, who decides whether to look into it. BUSY/DISTURBED = not
measured.

**Why.** Under the swarm, wall times measure the machine, not the reader. The budget itself is unchanged.

**Revisit if.** First paint is over budget on a quiet run.
