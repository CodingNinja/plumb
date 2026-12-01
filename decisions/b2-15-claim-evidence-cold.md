# b2-15: claim evidence on a cold index (shared with the base, no quadratic delete)

## Context
A cold index of ~/www/telltale (86 snapshots: the default, ~73 linked worktrees, branches) never reached
cold_documents in 45 min (b2-04). Measured again on master b754e6b2 (b2-06, b2-08, b2-05 in): the L1 claim evidence
engine took 13 s on the default and 40-75 s on each overlay, growing with every snapshot. Two causes:

1. **Quadratic delete.** `deleteClaimEvidence`'s second statement was
   `DELETE FROM claim_evidence WHERE claim_id = ? AND snapshot_id = ? AND evidence_id IN (SELECT id FROM evidence
   WHERE layer = ?)`. SQLite plans the IN as a list built from a full `SCAN evidence` on every execution. It ran for
   every claim of every snapshot (3-5k claims a snapshot), even on a new snapshot with nothing to delete, and the
   evidence table grows with every snapshot (relationships' evidence too): O(snapshots^2) overall. On b2-04's index
   (64k evidence rows): 42 ms a statement, against 0.1 ms for the keyed form. lead-76's FK indexes do not help: the
   problem is the uncorrelated IN, not a missing index.
2. **Every overlay rewrote every claim's evidence.** A new overlay derives in full; ReplaceEvidence deleted, inserted
   and emitted one feed row per claim, although almost every overlay document is the default's content with the
   default's evidence.

## Decision
- The delete tests the layer by a keyed lookup (`EXISTS (SELECT 1 FROM evidence e WHERE e.id = ... AND e.layer = ?)`),
  and runs only when the snapshot has rows.
- ReplaceEvidence compares the new rows with what is stored (digest of the stored form, as lead-77's findings
  compare) and writes nothing, feed row included, when the snapshot already shows them. The feed gets a row only
  when what the snapshot shows changed (an unchanged replace is not a mutation; S4 still holds one row per changing
  replace).
- An overlay given the same non-empty L1 rows as its base stores no evidence: one `claim_evidence_inherited
  (snapshot_id, claim_id)` row (migration 0007), and readers (ClaimReader.Evidence, the feed hash, the dump) show the
  base's L1 rows for it. L2 (verification) rows stay per snapshot.
- **Copy on write keeps snapshot isolation exact.** Before a base changes the L1 rows of a claim some overlays
  inherit, it copies its current rows into each of them and drops their inherited row. So every snapshot shows
  exactly what was last written for it, the store contract (`SnapshotIsolation`) is unchanged, and correctness does
  not depend on the pipeline deriving the default first or on the overlay's dirty set covering base-only changes
  (lead-84's "inheritance + Dirty" trap does not arise).
- Existing indexes migrate without a rebuild: no inherited rows means "own rows", the old meaning.
- `derive.Env.FullOverlays` (set by `pipeline.StoreOverlaysInFull`) and `recindex.WithFullOverlayEvidence` store
  overlays in full, the reference lead-77's overlay reuse test compares against; the dump shows the same either way.

## Why not "overlays store only overrides" (no marker for equal claims)
That stores nothing at all for an equal claim, but an overlay then follows later base changes; keeping it right
needs the overlay's dirty batch to include the base's changes and the default always derived first, and it changes
the store contract. A cold run would also churn: every base write would copy into every not-yet-derived overlay.
The marker costs one 2-integer row per (overlay, claim with evidence): small next to the evidence and claim_evidence
rows it replaces, and nothing for claims without evidence (most of them).

## Revisit if
- Overlays per repository reach the thousands and the inherited rows themselves show up in a profile.
- Relationships' L1 evidence (lead-84 plan step 1-3) gets the same treatment: reuse `canon`/digest and this file's
  copy-on-write pattern.
