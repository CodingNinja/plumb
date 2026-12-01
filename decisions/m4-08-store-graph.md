# m4-08: SQLite GraphStore

## Context
m4-02 fixed the GraphStore contract; this task implements it in `store/records/index` (`index.NewGraph(db, repoID)`,
writer and reader) with the contract suite `storetest.RunGraphStore`.

## Decisions
- **A replace is one unit, never split.** Each `ReplaceRuleRows*` call is applied as one lane transaction (delete,
  insert, feed row), however many edges the iterator yields: the edge count is unknown until the iterator is read, and
  a half-replaced rule would show readers a rule that never existed. So a replace of N edges is one unit of N rows
  (the "a step is never split" rule of the M3b stores); separate calls in one `Update` are separate units, in order.
- **Evidence is deleted by id, not by scan.** A replace collects the `evidence_id`s of the rows it deletes and removes
  only those evidence rows that carry the same rule and layer and that no `finding_evidence` row cites, so the
  FindingStore's evidence (layer L2, finding rule ids) is never touched even if a rule id were reused.
- **Semantic edges are refused outright** (not only when the cache key is missing): no AI exists in M4/M5, and a
  non-semantic edge with an AI cache key is refused too. The write never sets `ai_cache_key`.
- **`EdgeRecord.Layer` may be empty on write** (it means the call's layer); if set it must equal the call's layer.
  Reads always return it.
- **Validation is lazy for iterators**: the call checks rule, layer and snapshot kind at once; edges are checked
  while the iterator is read inside the unit, so a bad edge rolls its unit back (no rows, no feed row).
- **Feed**: entity `graph`, id `<rule id>/<layer>`, one row per replace; upsert with a sha256 over the rule's rows
  after the replace (read back inside the transaction, canonical order, evidence included), delete when the rule
  has no rows left. View = the snapshot's feed view (`primary` for the default snapshot).
- **Reads** use keyset cursors over the full natural order (src kind, src id, type, dst kind, dst id, rule), a
  SQLite row-value comparison, and the existing indexes `rel_src` / `rel_dst`; no new index, no migration (S13).
- **Traversals** (seam 56) walk a level at a time with per-node indexed queries in Go (no recursive SQL). Each call
  walks from scratch and pages the result, so cursors hold only a sort key. `Path` from a node to itself is an empty
  path with ok true. `ComponentNodes` ordinals are 0-based, in order of each component's smallest node.

## Revisit if
- A traversal over a very large graph is slow (per-node queries): M12's performance pass, or push a level into one
  `IN (...)` query; the contract does not change.
- A rule's replace is too large for one transaction on the writer lane (10^5+ edges): split by source with
  `ReplaceRuleRowsFrom`, which the engines can already do.
