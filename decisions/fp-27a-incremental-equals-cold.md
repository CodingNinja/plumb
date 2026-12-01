# fp-27a: incremental equals cold (invariant 7): what left stale rows, and the fixes

Status: done (fp-27a, 2026-11-28). Audit item B1 (backend 3.1), APP_DESIGN §15.3 #7.

The audit's reading ("rows of deleted worktree and branch views stay") was the symptom. Running the 200-step test
with full dumps showed four separate causes. None was about a dropped snapshot's own rows: the foreign keys cascade
those. Each cause is fixed where it starts.

## 1. The default branch's file changes were never re-derived (imports@1, Package.swift)

`gitingest.Ingest` rewrites the default snapshot's file rows (`writeDefaultSnapshot`). `pipeline.steps` captured the
"before" state for the dirty set *after* the ingest, so on the default branch a commit's code and manifest files never
became dirty. Documents were still caught because the documents pass writes their rows after the capture. As a
result, the default's `Package.swift -> PackageDescription` import edge kept the first content id forever.

Fix (pipeline/run.go): an ingest job captures `before` ahead of the git ingest. An ingest job is never scoped, so it
captures every snapshot, as before.

## 2. A claims replace wiped every other snapshot's claim evidence (claims.evidence@1)

Claims are content-addressed per (content, doc). `ReplaceDocClaims` deleted and re-inserted the pair's claims on every
call, and the foreign-key cascade dropped `claim_evidence` in **every** snapshot that holds the pair. Only the snapshot
derived last kept its evidence. Even a cold index showed this: the evidence of `docs/reference/api.md` lived only in
`telltale-wt-can`, the last snapshot derived. An incremental run then left whichever snapshot happened to write last.

Fix (records/index/claims.go): a replace with exactly the stored claims writes nothing (compared in claim key and
start byte order over every stored column). Every record is now checked before anything is written. A replace that
really changes the claims still drops the rows of the claims it replaces, in every snapshot (the store contract says
so).

## 3. Evidence of claims a snapshot no longer shows stayed (claims.evidence@1)

When a document changes content or leaves a snapshot, the snapshot's `claim_evidence` for the old content's claims
stayed: claimev only walks the documents the snapshot holds now. Evidence rows that a finding had cited when their
claim evidence went were also kept (`deleteClaimEvidence` keeps finding-cited rows), and became orphans once the
finding moved on.

Fix: `ClaimTx.PruneEvidence(key)`, which claimev calls at the start of every run. It drops the snapshot's L1 claim
evidence and inherited markers of claims whose (content, doc) the snapshot does not show. An overlay that inherited
those rows gets its own copy first (copy on write, as `ReplaceEvidence` does). It also drops the snapshot's
`claims.evidence@1` rows that nothing cites.

## 4. Claims of contents no snapshot shows stayed (claims)

Lineage keeps the contents of old revisions (`DropUnreferenced(keep)`), and their claims stayed with them. A cold
index only extracts claims for contents a snapshot holds.

Fix: `ClaimTx.DropUnheld()`, which the pipeline calls just before `DropUnreferenced` in both the normal and the
staged path (pipeline `dropUnreferenced`). It drops the claims, and the evidence they owned, of every (content, doc)
pair no snapshot shows.

## 5. Co-change rows of documents that left the default snapshot (cochange_stats)

`decay` replaced co-change rows only for the documents the default snapshot holds. Fix (eng_decay.go, PM grant):
it also clears the rows of documents that left. In a dirty run those are the dirty docs the default no longer holds;
in a full run, every known document it does not hold.

## Known and not fixed here

Ideas (`eng_ideas.go`) are stored per content but derived in the context of the snapshot that writes them (lifecycle,
last changed commit). The last snapshot to write wins. After a worktree is removed, a shared document keeps that
worktree's ideas until it is dirty somewhere else. The 200-step seed does not hit this. The small regression test
(`TestFP27aDroppedViewsEqualCold`) does, so it compares every table except `ideas` and says why. This is a follow-up
in handoffs/fp-27a.md. The same last-writer pattern would affect claims if one (content, doc) pair got different
claims in two snapshots, for example through the default's vocabulary relabel. That is rare, and not seen in either
test.
