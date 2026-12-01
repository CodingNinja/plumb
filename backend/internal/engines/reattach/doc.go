// Package reattach is the pure re-attachment engine reattach@1 (APP_DESIGN §9.1.2), first in the L2 DAG (§8.6).
//
// A ledger doc id that is no longer a live document (a branch-era b_ id after a squash merge or rebase, a p_ id
// after its first commit, a d_ id after an unshallow or a history rewrite) is matched to a live document from its
// latest anchor in three steps: exact (one live doc with the same normalised hash), path (the live doc at the
// anchored path or a rename successor with MinHash J >= 0.80 over the 16-value anchor signature), lineage (the
// anchored blob in exactly one live doc's revisions). Two or more candidates at one step never attach: the doc
// becomes a Tie. No candidate at any step leaves it an Orphan, never deleted.
//
// The alias reason is derived from what Plumb can observe rather than from d's origin commit (a b_ id cannot be
// reversed and pre-rewrite commits are dangling); the rule and its evidence are in decisions/m3b-11-reasons.md.
package reattach
