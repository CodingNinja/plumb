// Package pipeline is the indexer pipeline of one repository (APP_DESIGN §8.6 S1-S7, §10.1 reconciliation, §10.2
// snapshots; AM1 §12 S26, S28, S31). It runs the passes in their fixed order:
//
//	gitingest -> snapshots -> content (default snapshot, then the others) -> generated detection -> docs -> links
//	-> reattach (L2)
//
// L1 ends with the links pass; L2 starts with reattach, which needs the ledger and is skipped, with a logged
// reason, when the repository is not registered there or the ledger holds no anchors for it.
//
// Cold runs everything. Apply runs what a change.Job's kind calls for (S28): a status-driven job (fast, subtree,
// storm) re-reads only the worktree it names and never walks the history; a git metadata or snapshot switch job adds
// the incremental history walk; deep, relocate and replay_impossible run like Cold. Every step is idempotent and
// writes only what differs, so a failed or cancelled run stops where it is, leaves each store unit it completed
// intact, and the next run redoes what is missing.
//
// Jobs are plain, serialisable values (Job) that carry the versions they were planned under (S26), ready for the
// persisted WorkQueue. The pipeline holds no process-wide lock: the store lanes serialise writes (S31). Runs of one
// Pipeline (one repository) are serialised so that one run's steps never interleave with another's.
//
// Decisions: decisions/m3b-23-pipeline-runs.md.
package pipeline
