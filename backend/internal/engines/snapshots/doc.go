// Package snapshots is the pure snapshot-planning engine (APP_DESIGN §10.2, §4.5.14; AM1 §4.4).
//
// It decides which branches get a tracked-branch snapshot, whether a commit snapshot is an overlay or a full copy,
// which commit snapshots to evict, and how the "Not yet in main" rows are ordered. It takes the clock as an
// argument and does no I/O. The window boundaries and the worktree rule are in decisions/m3b-14-tracked-branches.md.
package snapshots
