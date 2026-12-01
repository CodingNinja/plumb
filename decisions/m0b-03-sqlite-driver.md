# m0b-03: SQLite driver and the migrate/infra packages

## Context
AM1 section 4.2 leaves the pure-Go SQLite driver to verify V52. Contenders: modernc.org/sqlite and ncruces/go-sqlite3 (translated to Go, so no cgo either).

## Decision
- Use `modernc.org/sqlite`. Numbers and caveats are in `decisions/verify/V52.md`. Only `internal/store/infra` imports it (the depguard storage boundary), and everything else sees `database/sql`.
- `infra.Open` applies the section 9.1 pragmas through DSN `_pragma` parameters, so every pooled connection gets them (checked on 3 simultaneous connections), and the path is percent-encoded so "Application Support" works. The ledger kind uses `synchronous=FULL`, the others `NORMAL`.
- `migrate.Apply` is driver-neutral. Each migration is `{Name, SQL}`; it runs in `BEGIN IMMEDIATE` with its row in `schema_migrations(name, sha256, applied_at, seq)`; the SQL of an applied migration is pinned by SHA-256 (editing it is `ErrChecksum`); a database that records an unknown or reordered migration is `ErrNewerDatabase`. The record table is `schema_migrations`, not GRDB's `grdb_migrations`: the Go core does not read the Swift app's migration table, and M2 decides how an existing ledger is adopted.
- `Options.NeverDestructive` (set for the ledger) rejects DROP and DELETE outside comments, strings and `ON DELETE` clauses. It is a text guard against mistakes, not a security boundary.
- `migrate.BackupBeforePending(path, 3)` runs `VACUUM INTO <stem>.backup-<n>.sqlite` before pending migrations on an existing database and keeps the newest 3. It is skipped on first creation.

## Why
modernc was 1.3x faster on open+migrate, FTS queries and the concurrent WAL mix, equal on ledger inserts, and 14% slower only on bulk FTS inserts. FTS5 needs no registration step. ncruces would be the switch if modernc shows a problem on Windows or under heavy concurrent writes.

## Revisit if
M2 finds modernc slower than 2x the Swift store on the real workload, a cross-OS runtime test fails, or the schema files move into `core/` (then `go:embed` them and drop the relative-path reads in the tests).
