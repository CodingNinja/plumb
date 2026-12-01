# fp-40b: incremental overlay derive (absorbs lead-84)

Date: 2026-11-28. Ticket fp-40b (audit B20, E4; design/plans/indexing-scale.md step 3).

## Decision
An overlay (a worktree or branch snapshot whose base is the default) that is not derived incrementally from its own
last state (a cold run, a background derive, a full re-derive) **starts from its base's L1 rows** and derives in
Dirty mode over its difference from the base:

1. `records/index.SeedOverlayL1` copies, in one transaction, the base's per-snapshot L1 outputs of the per-document
   engines into the overlay, replacing the overlay's own: L1 relationships (every rule but the documents pass's
   `lineage@1`) with the evidence they cite; claim evidence as `claim_evidence_inherited` marks (b2-15's read-through,
   so no rows are copied); the L1 classification columns of `snapshot_documents` for documents at the same path with
   the same content. Feed rows are emitted per graph rule, as a replace would.
2. The pipeline (`seedFromBase` in pipeline/derive.go) then runs L1 in Dirty mode with the batch = the files and
   documents that differ between base and overlay; the runner adds one-hop neighbours as for any dirty run. This is
   exactly "the overlay was the base, then changed into what it is", the case invariant 7 already holds for.
3. Not seeded (falls back to a full derive): the default itself, the reference mode (`StoreOverlaysInFull`), a base
   whose latest L1 left engines out (`ChecksIncomplete`), and a snapshot whose `base_snapshot_id` is not the default.

The engine dependency table is `derive.EngineScopes` (incremental.go): per-document engines (refs, imports, claims,
claimev, decisions, ideas, instructions, intent) derive only the difference; whole-snapshot engines (dups, families,
lifecycle, subsystems) still derive everything; decay is default-only. An engine of another pack defaults to
whole-snapshot. L2 still runs over the whole overlay (lead-84 step 7: incremental L2 needs every L2 table
inheritable, multi-day; v1-lean, PO 2026-11-26).

Counter: `derive.Report.DocsDerived` and `Pipeline.DocsDerived()` (per snapshot view) count the documents each L1
pass derived (the dirty set's, or every document of a full pass). Test: 3 of 500 changed -> the worktree counts
<= 12, the default 500, and the dump equals a full-store reference.

## Why this and not lead-84's plan
lead-84 planned read-through overlays for relationships and doc_scores (a new table, an effective-edges view used
by every graph reader). Copying the base's rows by value gives the same CPU saving (no engine re-derives an
unchanged document) with no reader change and no migration; the copy is SQL rows, not engine work. Read-through
storage for relationships stays a follow-up if index size of many worktrees matters.

## Known limits
- The base's rows are trusted as its current state: the default is derived first in every run (deriveOrder); a
  daemon crash mid-derive of the default is not detected beyond ChecksIncomplete.
- Whole-snapshot L1 engines and all L2 engines are not proportional yet.
