# m4-05: derivetest harness

## Context
Every engine adapter test (m4-13 onward) needs an Env over a real index plus the M4 stores, whose SQLite
implementations arrive in m4-08..m4-11. `backend/internal/indexer/derive/derivetest` is that harness.

## Decisions
- **Real M3b stores, fake M4 stores.** The harness opens a temp data directory with `files.Open`, registers the
  repository (index row, commits 0 and 1, default snapshot `refs/heads/main` at commit 1) and builds the real M3b
  readers and writers over its index. Graph, Scores and Findings are in-memory fakes sharing one state, because
  `BeginL2` (a ScoreTx method) clears finding tables too.
- **Seeding is cumulative.** `Seed(DocSpec...)` appends to the harness's document set and rewrites it through the M3b
  writers (contents with sections and links, documents, one added revision each, snapshot_documents), because
  `ReplaceDocuments` and `ReplaceSnapshotDocuments` replace whole sets. Bytes of seeded documents are served by the
  canned Extractor.
- **Fake semantics are the doc comments, nothing else.** Replace by (rule, layer) and by dirty sources, column groups
  merged into doc_scores (explanations merged under "freshness"/"validity"/"authority"), BeginL2 defaults and clearing
  (relationship rows are not cleared: engines own them per rule), `ErrNoEvidence`, `ErrNotFound` for an unknown
  snapshot, document, or cluster, sorted reads, opaque offset cursors, atomic Update (a rejected call or a failing fn
  writes nothing). Units of 500 rows and change-feed rows are not modelled: the fakes apply one Update atomically.
- **SetCompletion works before BeginL2.** The ScoreTx comment says every doc_scores setter needs BeginL2, but completion
  is the one L1 column and BeginL2 keeps it, so the L1 completion engine must be able to write it first. The fake keeps
  completion apart from the row. If the SQLite contract suite says otherwise, the contract wins.
- **Classifications** come from the snapshot document's own L1 columns (what the document store holds), overridden by
  `SetL1Classification`. Lifecycle and authority-label columns have no reader in the contract, so the Scores fake
  exposes `LifecycleL2` and `AuthorityLabelOf` for assertions.
- **Path of a node to itself** is an empty path with ok true; a traversal edge is followed in either direction under
  `DirBoth` and the stored record is returned unchanged.
- **EnvFor(spec)** gives the owning-rule sink check the runner has; `Env(layer)` accepts any rule. `Candidates()`
  returns emission order.
- The ledger is a `ledgerview.Snapshot` built by `NewLedger` from `Options.Ledger` rows (not written to the ledger
  database): L2 engines read only the snapshot (§10.0).

## Revisit if
A store contract suite (m4-08..m4-11) disagrees with a fake: fix the fake. If engines need ledger rows in the ledger
database too, add a seeding helper over `ledgerseed`.
