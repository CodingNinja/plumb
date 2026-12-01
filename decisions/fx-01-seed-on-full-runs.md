# fx-01: full runs keep seeding overlays from the default; a background derive after a failure does not

Date: 2026-11-29. Ticket fx-01 (follows fp-40b, decisions/fp-40b-incremental-overlay-derive.md).

## Question
Since fp-40b, a cold run, the run after a failure and a run under new engine versions derive a worktree or branch
overlay from a dirty set: `seedFromBase` copies the default's L1 rows into it, then derives only where the two
differ. Four pipeline tests expected every snapshot of such a run to be derived in full. Which is right?

## Decision
Seeding stays on these runs, and the tests now expect: **the default snapshot is derived first and in full; every
other snapshot is derived in full or seeded from the default and derived over its difference** (`fullOrSeeded` in
pipeline/derive_test.go). What a cold run stores does not change.

## Why seeding equals a full derive on these runs
- In each of these runs the default comes first (`deriveOrder`) and is derived in full, under this pipeline's
  engines (a new-versions job runs as a deep job). If its L1 errors, the run stops before any overlay; if it leaves
  engines out, `incompleteL1` turns seeding off. So when an overlay is seeded, the default's rows are a complete,
  current, full derive made earlier in the same pass.
- Seed + difference is "the overlay was the default, then changed into what it is", the case invariant 7
  (incremental = cold) already covers. `TestOverlayDerivesOnlyItsDifference` checks the overlay's dump equals the
  full-store reference.
- Turning seeding off on full runs would make the cold run, where hundreds of worktrees cost the most, lose fp-40b's
  saving.

## The gap this closed
A background derive (`DeriveBackground`) runs one overlay alone and does not derive the default first. After a
failed run (`needFull`), the default's rows can lag behind its files, so seeding from them was wrong. `deriveL1` now
seeds only when the base is current: its L1 ran earlier in the same pass, or no run has failed since
(`baseDone || !p.needFull` in `deriveSnapshots`). Test: `TestABackgroundDeriveAfterAFailedRunDerivesInFull` (it fails
without the guard).
