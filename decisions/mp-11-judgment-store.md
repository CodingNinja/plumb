# mp-11: judgment store over the frozen v1 ledger schema

## Context
The card asks for `store.JudgmentStore{Update(ctx, who, fn func(JudgmentTx) error); reads}` implemented by `*recledger.Ledger`,
reached with a type assertion on the LedgerStore. Three things in the repository make that literal form impossible
without touching files outside this task's scope: `*Ledger` already has `Update(ctx, who, func(LedgerTx))`, the Ledger
holds no clock or id source (S14, S8 need both), and the v1 ledger schema is frozen and has no judgment table.

## Decisions
1. The method is `UpdateJudgments`, not `Update` (Go has no overloading).
2. `recledger.Judgments` embeds `*Ledger` and adds the clock and id source: `NewJudgments(ledger, clock, ids)`. It is
   both a `store.LedgerStore` and a `store.JudgmentStore`, so wiring passes it wherever the Ledger goes and callers
   assert `LedgerStore` to `JudgmentStore` as planned. mp-03's wiring builds it instead of the bare Ledger.
3. A judgment's record (id, repo, kind, actor, time, the rows it replaced and what they became, undone time) is one JSON
   value in `ledger_meta` under `judgment:<id>`. Undo compares the current rows with the recorded "after" rows and
   restores the recorded "before" rows (or deletes rows the judgment added); any difference is `ErrConflict`. This is
   the smallest design that needs no new migration. Revisit if judgments need listing or querying: then a new additive
   `judgments` table (a new migration) is right, and this record is its seed.
4. Verification and refutation rows take the judgment id as their own id (one UUIDv7 per mutation).
5. Who may write what (rule 10, enforced in the store): finding states: human, companion, agent (agent rows are
   `attested=1`, "Agent says"); attention marks: human, companion; verifications: human (judged) and agent (attested);
   document overrides, refutations, repository watching: human only. Basis follows the actor kind: judged, device,
   attested. A companion's dismissed or intentional_exception needs a reason and its verified_correct must reopen on
   change (the ledger CHECKs, refused with `ErrInvalidJudgment` before SQL).
6. Undo: a human may undo any judgment; a companion or agent only its own kind's. An undo of a finding state also
   appends a `finding_state_history` row (`to_state = 'reverted'` when the row is removed; the column has no CHECK).
7. `Extent` maps to `reopen_on_change`: until_changed (default) = 1, always = 0.
8. Refutation `pattern_key`/`subject_key` use lower case with single spaces as the normalisation (§9.1.1 gives only
   "norm"); SHA-256 hex over 0x1F-separated parts.
9. Watching is `repositories.settings` JSON key `watching_paused`; other keys are preserved; a no-op write emits nothing.
10. Superseding earlier verifications (`superseded_by`) is not done: readers take the newest verification. No "as of a
    date" filtering (PO, 2026-11-26).

## Revisit if
The lead wants `*Ledger` itself to implement the interface: add clock and id fields to Ledger/New (ledger.go, outside
this task) and rename UpdateJudgments only if LedgerStore.Update is renamed.
