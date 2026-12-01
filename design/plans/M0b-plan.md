# M0b plan: notes and acceptance

Go core bootstrap + spikes (AM1)

Kept from the milestone's plan file when the tickets moved into swairm on 2026-11-29. The tickets are no longer in this repository: `swairm ticket list --milestone M0b --all` lists them. The text below is the plan's own, unchanged, so it may name commands and files of the old agent kit.

## Notes

1. AM1 (design/amendments/AM1-go-core.md) was approved by the PO on 2026-11-24 and overrides APP_DESIGN.md where they differ. Hosted service, accounts and payments are long-term only: keep the seams, hardcode the account.
2. Go code lives in core/ (one module). Read only the cited AM1 sections and the handoffs of your dependencies.
3. Modern Go only (AM1 §4.1): json/v2, slog, iterators, os.Root, testing/synctest, context first. Run `make test-core` and `make lint-core`, never the full `make test` unless your landGate says so (it builds both apps, about 4 GB).
4. This machine is macOS on Apple silicon. Linux and Windows are covered by cross-compiling (make cross-core) until M12 adds CI runners.
5. Parallelism: at most 3. After m0b-01 the ready set is m0b-05 (critical path: 05 > 06 > 07/08/09), m0b-02, m0b-03, m0b-04.
6. go.mod / go.sum are shared by tasks that add dependencies. On a land conflict in them, take master's version, re-run your `go get` and `go mod tidy`, and re-run the gate. Never remove a dependency another task added.
