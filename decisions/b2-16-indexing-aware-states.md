# b2-16: not indexed yet is not "not found"

## Context
PO, 2026-11-27, during a cold index of telltale: the reader's Links tab said "Plumb can't find that. It may have been
removed." with "Try again". The data was simply not indexed yet. Two causes:
1. `service/links` `locate` (and `service/claims` `docIn`) looked a document up by its path rows only. A provisional
   `p_` document of the first scan (lead-86) has none, only its origin path, so documents.connections answered
   not_found for every document opened during stage 1a. (service/docs `byUID` already tried the origin path.)
2. Nothing in the protocol said "not there yet": an op on a repository mid-index answered not_found or an empty list,
   and the client could only say "can't find" or "No connections yet".

## Decision
- Protocol (additive): plumb_code `indexing` (retryable; message_key `error.indexing`; details `repo_id`, `phase`,
  `done`, `total` as decimal strings, the ErrorData details convention), and `ResultMeta.indexing` (an optional
  IndexProgress) on any result read while the first index runs. An error code for failures fits AM1 5.4's
  error.data.plumb_code convention; a meta member for empty answers fits "freshness metadata on every result".
  The existing `stale` flag was not reused: it is true during every incremental job too, which would make every
  empty state flicker to "indexing" on each commit.
- Rule (kit.IndexPending): pending when the repository's status is indexing AND (the scope's snapshot does not exist
  yet, or the daemon has not finished a first index: Status.IndexedAt zero). An idle repository, or a later job on a
  repository already indexed, answers not_found as before.
- Where: centrally, in the kit wrapper. `Call.Scope` (and `Call.Track` for ops keyed by repo id, used by claims.get)
  remember the repository; after MapError a not_found becomes indexing when that repository is pending. So every op
  that resolves a scope (documents.get/connections/history/source/sectionDiff/implementation/verification,
  findings.list, the lists ops, Today) gets it with no per-op change, and ResultMeta (kit.MetaOf) carries
  `indexing` the same way.
- links/claims find a document at its origin path too (kit.DocumentIn), so a provisional document's Links tab reads
  an empty list with `_meta.indexing`, not not_found.
- Mac (PlumbKit reader): ReaderError kind `.indexing` with `indexProgress`; PagedLoader keeps the first page's
  `_meta.indexing`; the inspector's Links, History, Findings and Lock tabs and the reader page show ReaderIndexingView
  instead of the failure line or the empty state: "Still indexing this repository.", a determinate bar and
  "412 of 2,300 files" when the run counts files (no bar without counts: 5.9 no spinners), and "Links appear when
  it's done." No warning symbol, no "Try again". It follows index.progress (new ReaderBackend
  `subscribeIndexProgress`, default an empty stream for fixtures and fakes) while shown: the count updates live and
  the read runs again when the run changes phase or ends (the moments the daemon publishes). VoiceOver reads one
  element: the sentence and what appears as the label, the count as the value (read on focus, not announced on
  every tick).
- Shell lists (Documents, Knowledge, Today) already retried quietly while indexing (DocumentsModel automaticRetries)
  and reload on index.idle; they now receive `indexing` instead of not_found, which their retry treats the same. Their
  empty states were not changed here (other agents own those files this batch); see the handoff.

## Part B: "Prioritise" (assessed, not built)
How the pipeline orders work (indexer/pipeline stages.go, run.go, derive.go):
- Stage 1a provisional documents, 1b every knowledge file's content then the documents pass over all of them (by
  path, in publish batches), stage 2 every other non-source file, then links, L1 and L2 over the whole set in one
  `completeStage`. A document's links and findings exist only after that whole-set step.
- Stage 3/4 source tiers (`symbolPlan.batches`): the files documents link to first, then path-sorted chunks of
  `SymbolBatch`, then the rest. This is the only per-item queue.
- b2-06 `deriveAndPublish`: snapshots in a fixed order (default, active worktree, rest).
So the thing the PO waited for (a document's links during a cold index) has no queue to move it up in: making one
document's links come first would mean extracting its content, resolving its links and deriving its claims out of band
of the whole-set passes, i.e. restructuring stages 1b-2 (and touching derive, which b2-15 is changing). The source
tiers could take a "move these paths into the next tier" call cheaply, but the files a document links to are
already the first tier, so a Prioritise button on a document would do nothing visible. Not built.

Design if it is wanted later: `index.prioritise {repo_id, doc_uid | path | scope}` (write, idempotent) puts the item in
a per-repository priority set the pipeline reads at each batch boundary: the knowledge-content and documents passes
take the set's files in their next batch, links/L1 are run for the set's documents right after that batch (a
per-document completeStage, which needs links and derive to accept a document subset), the symbol plan moves the
set's source paths into `batches[next]`, and deriveAndPublish moves a prioritised snapshot after the default. The
indexing view's button would call it and keep the same state. Revisit when stages 1b-2 are split per batch anyway
(e.g. for the scale rule on repositories with 100k+ knowledge files).

## Revisit if
- Incremental jobs grow long enough that a document added by a commit sits not_found for minutes: then extend
  IndexPending to "the snapshot's generation is older than the job's target" (needs a per-snapshot "indexed up to").
- A first index whose source tiers take hours makes a real not_found read "still indexing" for that long (IndexedAt
  stays zero until the last tier): then have the pipeline report "documents complete" and use that instead.
