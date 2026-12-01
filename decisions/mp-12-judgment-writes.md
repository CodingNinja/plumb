# mp-12: how the judgment writes map to the judgment store

## Context
documents.annotate, refutations.record and judgments.undo (protocol/plumb.v1) write through store.JudgmentStore. The
protocol's actions and labels are richer than the ledger's doc_overrides columns, and the demo (demo/host/judgments.go)
has no undo deadline.

## Decisions
1. **Human only, three times.** The dispatcher refuses a non-user principal (x-human-only); each handler checks
   `Kind == user` again (forbidden); the store refuses a judged row from a non-human actor (ErrActorNotAllowed, mapped to
   forbidden). The principal becomes the store's actor: org, subject, kind human.
2. **An annotation is applied on top of the stored override.** doc_overrides keeps one row per document and the store
   replaces it as a whole, so the handler reads the current override and changes the fields its action owns. Undo
   restores the row before.
3. **Action mapping.** keep_classification: intent (required). mark_authority: authority_pin (source_of_truth,
   working_notes, historical as given; proposal and superseded: not_authoritative; current and unknown clear the pin,
   because the ledger has only four pins). mark_superseded_by: superseded_by (must be in the default snapshot, not the
   document itself) plus pin not_authoritative. archive_candidate: lifecycle archived (the ledger has no separate
   candidate flag; the Safe to archive list is findings, built in M4). mark_lifecycle: lifecycle (required). `reason` is
   stored as the override's note.
4. **Targets.** doc_uid must be in the default snapshot (else not_found). The repository is `_meta.repo_id`, else the
   one registered repository whose index knows the document. refutations.record's claim_id is stored as given (claims
   come with M5). Judgment id and refutation id are the same value (mp-11).
5. **item_id is not acted on.** The Today item a document action came from is hidden by today.ack (mp-14), which owns the
   attention marks; recording it here would write a second judgment id.
6. **No undo deadline.** The demo's judgments are undoable for the whole session, so JudgmentResult.undo_until is left
   absent. judgments.undo works for every kind the store records; an undo after a later judgment changed the rows, or of
   a judgment already undone, is plumb_code conflict. Its Applied entry names the judgment (the store keeps no subject
   list per judgment) with effect "undone".
7. **L2 refresh.** After each write the handler asks the repository for `RefreshL2` (kit.As on the repo, so a
   repository without it is skipped); a hook that fails is logged, never an error of the write. See
   decisions/mp-12-l2-refresh-hook.md.
8. **Daemon.Ledger() now returns the judgment store** (recledger.NewJudgments over the ledger), as the mp-11 handoff asked;
   it is still a store.LedgerStore, so nothing else changes.
9. **Annotate is serialised per document.** The store replaces doc_overrides rows whole and JudgmentTx cannot read the
   stored override, so annotateOp holds a per-(repo, document) lock across the read and the UpdateJudgments. Limit: the
   lock is per process; a second process writing the same ledger is not covered (the daemon is the single writer).

## Revisit if
The ledger gains an archive-candidate marker (decision 3), or the undo window becomes a product setting (decision 6).
