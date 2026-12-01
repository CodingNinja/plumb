// Package links is the indexer's links pass (APP_DESIGN §10.5, §10.2, §10.17): it resolves every link and mention
// of a snapshot's documents through the linkres engine against an in-memory tree oracle built from the snapshot's
// effective files, and writes link_resolutions through the store. It never reads the disk or git: availability
// comes from snapshot_files (AM1 §12 S27). Decisions: decisions/m3b-10-links-pass.md.
package links
