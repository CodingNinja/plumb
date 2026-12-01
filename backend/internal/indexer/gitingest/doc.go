// Package gitingest fills the git topology tables of the index (spec §9.2, §10.2) from a repository.
//
// It reads a repository only through repo.Source (S27) and writes only through store.IndexWriter, so it holds no
// SQL and no git process of its own. One Ingester serves one repository. Ingest writes, in this order, the
// repository row, the worktrees, the history (commits with their file changes, in units of store.IndexUnitRows
// commits), the refs, and the default snapshot with a row for every file of the tip's tree. Refs are written
// after the history they point into, so a stored ref always names a commit that was walked; the next Ingest walks
// only what is new since the stored tips (git log <new tips> ^<old tips>) and flags commits that no ref reaches any
// more. Every step is idempotent: running Ingest again changes no row count and no stored id, and with unchanged
// tips it starts no history walk.
//
// SnapshotAtCommit builds a full "commit" snapshot (overlays are M3). UpdateRootPath moves a repository without
// re-walking anything. The Counters expose how many history walks started and how many commits were written, so
// callers and tests can assert that a path change or a repeat run re-indexed nothing.
package gitingest
