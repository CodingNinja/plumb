# b2-19: a reader follows a provisional document through the first scan's swap

## Context
A cold index writes provisional `p_` documents first (lead-86) and the documents pass later replaces them in place with
real `d_` documents (same path). The swap deletes the `p_` documents. A reader that opened a `p_` document kept that
uid and got `not_found` once the swap finished (found by b2-16).

## Decision
- Daemon, store (`store/records/index`): deleting a provisional document records its path in the index `meta` table
  (`prov_moved:<uid>` = origin path), in the same unit as the delete. `meta` is not derived data: no feed row, not in the
  dump, no schema change. `Documents.MovedProvisional(uid)` reads it. It is not on `store.DocumentReader` (outside this
  task's scope); services reach it through the optional interface `kit.ProvisionalMoves`.
- `kit.DocumentIn` (the one lookup of a document by uid in a snapshot) follows a `p_` uid: stored and half-swapped (the
  real document already holds its origin path) or gone (the remembered path) both answer the document now at that path.
  The returned row's `Doc` is the real uid: that is how an op "says so" (documents.get's `doc_uid`). No protocol change.
  Used now by documents.get/render/detail topic (docs, render byUID), connections and claims (b2-16), history,
  scores graph `docRef`, knowledge `findDocument`.
- The documents.detail subscription follows the real document after the swap (it matched feed rows by the old uid only).
- Reader (PlumbRender session): when documents.get or a detail update answers a different uid for the same path as a
  provisional one, `ReaderSession.adoptRealUID` switches `target.docUID` in place. Text, scroll, selection, mode and the
  inspector's loaded pages stay (`ReaderPanels.follow` repoints the loaders), the saved reading position is copied to the
  real uid, and `onDocumentMoved` lets the window rename the same document in its Back/Forward stacks (no push).

## Why
`meta` is the only place in scope that persists without a schema change; a per-uid row costs a few bytes and exists only
for `p_` documents a cold scan replaced. The alternatives (a ledger alias from the pass, a new table) need the
indexer/docs pass or the schema, both outside this task.

## Revisit if
- The ledger should carry `p_ -> d_` aliases (reason provisional_committed) so judgments made on a `p_` document follow
  too: write them from `indexer/docs` swap and read them in `kit.DocumentIn`.
- `prov_moved:` rows should be pruned (they are never deleted; at most one per file of one cold scan).
