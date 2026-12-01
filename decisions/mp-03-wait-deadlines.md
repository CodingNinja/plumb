# mp-03: wait deadlines in daemontest

## Context

The card asks daemontest.Open to wait for idle with a 30 s deadline. Measured on this machine: the cold index of
entropy-small/telltale with the built-in adapters took 24.0 s under `-race` at load 31 (PERF-WARN line); land gates
run at load 100+. A 30 s deadline would turn slowness into failures, which the PO rule of 2026-11-25 forbids.

## Decision

- `daemontest.IndexDeadline` = 5 min for waits on index jobs (Open, Reopen, WaitIdle): a hang guard that returns
  the moment the queue is empty. The cold index time is recorded with `perfwarn.Check` (budget 20 s, §16 cold index).
- `daemontest.WaitDeadline` = 30 s stays for things that must happen promptly (Close with a running job returning).

## Why

Lessons rules 9 and 13: correctness deadlines return early and stay hard; how long work takes only warns. The cold
index is work, not an event.

## Revisit if

M12's perf pass brings a cold telltale index well under 30 s on a loaded machine.
