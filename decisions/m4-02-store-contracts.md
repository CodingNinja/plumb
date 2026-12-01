# m4-02: store contracts for M4's tables

## Context
M4's engines write relationships/evidence, score columns, clusters, islands and findings. m4-08..m4-11 implement the
stores; this task fixes the interfaces (backend/internal/store/graph.go, scores.go, findings.go, ledgersnap.go) and
adds Env.Graph, Env.Scores and Env.Findings to derive.Env.

## Decisions
- **Style**: the M3b pattern. `Update(ctx, fn(Tx))` units of at most 500 rows, `iter.Seq` inputs, `Page`/`Cursor`
  reads, natural keys only (no rowid in any record, S8). Stores import `engines/engine` (it imports nothing of ours).
- **Column-group owners** (one engine per group): classification (L1 intent columns) = intent; freshness = freshness;
  validity = validity; authority = authority; ranks (authority_rank, topic_cluster_id) and ReplaceTopicClusters and
  SetAuthorityLabels = topic; decay = decay (M5); completion (the one L1 doc_scores column) = completion;
  SetLifecycleL2 = lifecycle; ReplaceComponents = islands; BeginL2 = the runner; findings = findings engine;
  suppression matches and aliases = suppression engine; attention items = attention engine. Graph rows: each engine
  owns its (snapshot, rule_id, layer) rows through ReplaceRuleRows.
- **BeginL2 defaults** (honest, nothing invented): freshness NULL, band `unknown`, validity `unknown`, authority 50
  (the formula's base), explanation `{}`, as_of = the pass's as_of, plus age_days 0 and baseline_kind `creation`
  (both NOT NULL in the schema, so a value is unavoidable; `creation` is the weakest baseline and `unknown` band
  says nothing was computed). completion is kept (L1). It also clears every L2 row and L2 column, so a pass never
  mixes two as_of values, and sets meta.as_of / meta.ledger_hash. as_of is a `time.Time` at the store boundary
  (milliseconds stored), like the other M3b records; the engine context's int64 ms converts with time.UnixMilli.
- **Feed entity kinds**: `graph` (id `<rule>/<layer>`), `scores` (id = the column group, `l2` for BeginL2), `findings`
  (ids `findings`, `suppression_matches`, `fingerprint_aliases`) and `attention` (id `items`), each with the
  snapshot's feed view.
- **One feed row per unit, not per row** (S4): a replace of N rows is one fact ("this rule's edges changed") to the
  projections and to sync; per-row feed rows would be 10^4-10^5 rows per L2 pass, flood the 200k compaction cap and
  make every subscriber re-read data it re-reads as a page anyway.
- **Cluster key** = first 16 bytes of sha256 over the sorted member uids, lower-case hex (32 chars); §9.1.1 says only
  "truncated". Component ids are engine-assigned ordinals (by smallest node), not database ids.
- **No finding without evidence**: ReplaceFindings returns `ErrNoEvidence`; `WithoutEvidence` is the §9.2 check.
- A finding's evidence is `[]engine.Evidence`; the store writes layer L2 rows owned by the finding's rule and links
  them in finding_evidence. At most 50 per finding (S10).
- `LedgerSnapshotReader.Snapshot(ctx, repoID)` reads the ledger store in one read transaction.

## Revisit if
An engine needs a column group that spans two owners, or a unit of 500 rows cannot hold one cluster/finding with its
children (then split the unit rule, not the record).

## Graph seam (PO seam 56, lessons rule 14)
GraphReader holds the one traversal API (Neighbours, Path, ComponentNodes) over the one generic edge model
(src kind/id, edge type, dst kind/id, tier, rule, layer, snapshot). Engines and impact() never write recursive SQL.
Node and edge kinds are `engine.NodeKind`/`EdgeType` strings validated in Go; the existing relationships CHECK lists
are M1 schema (not touched here), and any NEW M4 table must keep kinds as TEXT validated in Go.
