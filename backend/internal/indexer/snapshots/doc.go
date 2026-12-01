// Package snapshots builds the non-default snapshots of one repository (APP_DESIGN §10.2, AM1 §12 S4, S10, S14,
// S27, S28): one worktree snapshot per worktree (its HEAD tree plus uncommitted changes, stored as an overlay of the
// default snapshot), the tracked-branch snapshots that engines/snapshots selects, and "view at commit" snapshots
// (an overlay, or a full copy when more than 30% of the files differ).
//
// Everything is read through repo.Full and written through the store interfaces; nothing here opens a path or runs
// git. The default snapshot is gitingest's: Sync expects Ingest to have written it and the commits it points to.
// The choices that are not obvious are in decisions/m3b-16-snapshot-overlays.md.
package snapshots
