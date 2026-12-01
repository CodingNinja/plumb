### m2-09-persistent-wal-exclusion · 2026-11-13 · M2 · Backup exclusion with Apple's persistent WAL
Context: §9.1 asks to re-apply `isExcludedFromBackup` to `-wal`/`-shm` at every open because SQLite recreates them. Measured here: Apple's system SQLite (3.51, /usr/lib) keeps the `-wal` after the last connection closes (checkpointed and truncated to 0 bytes) instead of deleting it, and GRDB closes a pool's writer before its readers.
Decision: The opener still re-applies the flag to the main file and every existing sibling on every open of cache.sqlite and activity.sqlite (after the migrator ran, so both siblings exist). The test proves the re-application by deleting the checkpointed, empty `-wal`/`-shm` (what stock SQLite or a restore does) before reopening.
Why: The flag lives in an extended attribute of each file; a new sibling never inherits it, whoever recreated it.
Revisit if: a later SQLite on Apple platforms deletes WAL files again (the test keeps passing either way).
