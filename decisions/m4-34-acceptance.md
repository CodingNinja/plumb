# m4-34: M4 acceptance, run under the PO's 2026-11-30 "no tests" override

The PO's demo-day rule (build only, run no tests) overrides this ticket. Only the checks that are not tests were run.
Load average at run time: 59.5 / 55.1 / 60.4 (very busy machine; no timings taken).

| # | Acceptance command | Result | Key output |
|---|---|---|---|
| 1 | `make fixtures` + `ls -d` of 8 fixture paths | NOT RUN | override: no tests or fixture builds |
| 2 | `make accept-m4` (PLUMB_REQUIRE_FIXTURES=1) | NOT RUN | override |
| 3 | `make accept-m3b` | NOT RUN | override |
| 4 | `make accept-m2` | NOT RUN | override |
| 5 | `grep -rn 'SCAFFOLD(M4)' backend --include='*.go'` | PASS | prints nothing |
| 6 | `go list -deps ./internal/engines/...` boundary grep | FAIL | prints `core/clock`, `store`, `store/migrate`, `store/infra` |
| 7 | `make test && make lint && make cross-backend` | NOT RUN (only `go build ./...` run: PASS) | build rc=0 |

## Failure on 6
The only package that pulls them in is `internal/engines/briefing` (imports `intelligence/judge`, which imports store and core/clock).
Every M4 engine package is clean. `briefing` is a later milestone's package (last touched by fq-07 and fp-24d), not an M4 engine.
Owner: the fq-07 / fp-24d tickets (briefing). Fix is either to move the briefing out of `engines/` or to narrow the boundary check to the M4 engine packages. This is a product decision, so no code was changed here.

## Still to run (no tests were run today)
Items 1-4 and 7 (`make test`, `make lint`, `make cross-backend`) need a quiet machine and a run after the demo.
`handoffs/m4-34.md` was not written: the ticket scope is `decisions/m4-34-*` and the brief says notes go in the ticket, so this file is the record.
