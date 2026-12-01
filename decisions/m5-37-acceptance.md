# m5-37: M5 acceptance report (investor-demo run, 2026-11-30)

PO 2026-11-30 (investor demo today): no tests are run, only builds. So the test-based acceptance
commands were NOT run. Nothing below is claimed as passed unless a command ran. Load average when the
two static checks ran: 31.25 35.96 49.43 (machine busy; no timing run was attempted).

| # | Command | Result | Key line / owner |
|---|---------|--------|------------------|
| 1 | `make fixtures` + `ls -d` of seven paths | NOT RUN (PO override) | still to run |
| 2 | `make accept-m5` | NOT RUN (PO override) | still to run |
| 3 | `make eval-replay` | NOT RUN (PO override) | still to run |
| 4 | `make accept-m4`, `accept-m3b`, `accept-m2` | NOT RUN (PO override) | still to run |
| 5 | `grep -rn 'SCAFFOLD(M5)' backend --include='*.go'` | PASS | prints nothing |
| 6 | `go list -deps ./internal/engines/...` purity filter | FAIL | prints `core/clock`, `store`, `store/migrate`, `store/infra`; only `internal/engines/briefing` reaches them (via a transitive import; no direct import found). Owner: the briefing engine (fq-07 last touched it; originally m5-28). Product code not fixed here. |
| 7 | `make test && make lint && make cross-backend` | NOT RUN (PO override) | still to run |
| 8 | `make perf-m5` (timing, warn only) | NOT RUN (PO override, load 31 > cores) | still to run on a quiet machine |

Note: a1 names `handoffs/m5-37.md`; this ticket's scope is `decisions/m5-37-*` and notes belong in the
ticket, so the report lives here.
