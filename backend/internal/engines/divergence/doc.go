// Package divergence is the pure detector behind consistency.doc_divergence@1 (APP_DESIGN §10.2, conflict detection
// across snapshots). For a non-default snapshot (a branch, a worktree) compared with the default snapshot it reports
// (a) a document modified on both sides since the merge-base (observed) and (b) a claim with the same claim_key but
// a different value_signature on the two sides, with the head (default) value and the snapshot value in the
// evidence (inferred). The package reads nothing (no git, no store, no clock): the adapter in indexer/derive passes
// plain values, and only for documents that differ between the two snapshots, so the work is linear in those
// documents and their claims. Decisions: decisions/m5-25-divergence.md.
package divergence
