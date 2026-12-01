# fp-43a: an undone change is a column, not a new stored status

- Why not a CHECK rebuild: v1's `proposals.status` CHECK has no 'undone', and SQLite can only change a CHECK by rebuilding the table (DROP TABLE), which the never-destructive ledger guard refuses; rename-and-copy would avoid DROP but keep a stale copy of agent payloads forever, out of reach of any privacy erase.
- Migration 0003 adds `proposals.undone_at INTEGER` (additive; schema_version 3). Stored: status stays 'applied', `undone_at` is when the person undid it.
- Wire: `storedStatus` in service/proposals/store.go maps 'applied' + `undone_at` to `undone` in the one row scan and in decide()'s in-transaction status check, so a second undo is refused and an undone row is never treated as applied.
- `can_undo` is true only for an applied change whose file still holds exactly what Apply wrote and whose earlier content can be rebuilt (reverse patch, the base version from git, or no file); it is false once undone.
- Anything that later filters on `status = 'applied'` in SQL must add `undone_at IS NULL`.
