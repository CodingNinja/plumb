# lead-35: storage-boundary grep leaves test files to depguard

**Context.** M3b acceptance item 7 (design/plans/M3b.json) greps every `.go` file under `backend/` for
`"database/sql"` or `modernc.org/sqlite` outside `internal/store` and `spikes`. The verifier's run listed two files:

- `backend/tests/content/purity_test.go`: the content-purity test's list of banned imports, plus a synthetic source
  string (`import "database/sql"`) that proves the purity check catches it.
- `backend/internal/hook/hook_test.go`: `TestImportGraphStaysSmall`, which fails if `plumb-hook` links the store,
  a SQLite driver or `database/sql`.

Neither opens a database or imports SQL. Both name the packages as string literals in order to enforce the boundary
(AM1 §4.5). There is no store helper to route them through: their job is to prove that SQL is *absent*.

**Decision.** The grep skips `_test.go` files (`--exclude='*_test.go'`). The check text in M3b.json says so.

**Why.** Rewriting the literals so a grep no longer sees them (`"database/" + "sql"`) would hide the purpose of those tests
for no gain. Test files are still guarded: AM1 §4.5 makes depguard the enforcement, and its `storage` rule in
`backend/.golangci.yml` covers `$all` files except `internal/store/**` and `spikes/**`, with `run.tests: true`. So a
real `import "database/sql"` in any test outside the store still fails `make lint-backend`. The grep covers
non-test sources, where the literal can only mean an import.

**Revisit if** `run.tests` is turned off or the depguard `storage` rule stops covering test files. Then the grep must
include test files again, with an exclusion for these two purity tests only.
