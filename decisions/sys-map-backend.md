# sys-map-backend: systems.graph, decision_count and summary on systems.list

## What was already indexed (checked, 2026-11-27)
- Code imports and symbol-to-symbol references are NOT indexed. `code_symbols` holds definitions only; the manifest
  adapter stores `go.module` and `module_root:` facts, not dependency lists. The only "import" link kind is the
  markdown/agent-instruction `@import`. So no edge can honestly say "Billing uses Accounts" from code.
- Indexed and used: the `links@1` edges (relationships table, written by the refs engine): document to document
  (REFERENCES), document to file (REFERENCES) and document to symbol (MENTIONS), each with a tier and the line.
- Indexed and used: systems (subsystems, root paths, parent), their member documents with weights (entity_members),
  decisions with their source document and path.

## Edge rule (engine `system_graph`, L2, package engines/sysgraph)
1. A reference is a direct-tier `links@1` edge from a document to a document, a file or a symbol (a symbol counts as
   its file).
2. The source systems are the systems the document is a member of (strongest weight first); a document that is a
   member of none is placed by the system root that holds its path.
3. The target system: for a file or symbol, the system with the longest root that is a prefix of the path (smaller
   key wins a shared root); for a document, its strongest member system, else by its path.
4. An edge A to B exists for each distinct (document, target) pair; count is the number of pairs. Skipped: a document
   that is also a member of the target system, and a pair where one system is an ancestor of the other.
5. Evidence: up to 5 references, one per document first, ordered by document path; each has a plain sentence
   ("docs/billing.md (line 12) points to backend/accounts/ledger.go").
6. strength = count / largest count in the snapshot (0..1). Edges are ordered by count, then keys; at most 1000 are
   kept, the rest are counted in `more_edges`.
7. Label: "<Title>'s documents refer to <Title>". It says what the evidence shows (documents point at the other system),
   not "uses"; a later engine over code imports can add a `basis` of its own.

## Limits (all shown to the user: SystemsGraphResult.state_text says Plumb doesn't read connections from code yet)
- Structural-tier references (a mention of a directory, a path suffix match, an ambiguous symbol) are left out: they
  would invent connections. So a doc that only names a folder gives no edge.
- Shared decisions are not an edge source: a decision's document already counts through its links.
- Connections are directed by who points at whom, not by what depends on what.
- Derived per snapshot, including overlay snapshots: one scan of the snapshot's `links@1` edges (not measured on a
  large repository). Nothing per commit, nothing from history.

## Storage and op
- Table `system_graphs` (migration 0008, schema version 8, L2): one row per snapshot with the graph JSON and the
  decision counts JSON. No row = "not computed yet" (`state` not_computed); a row with no edges = "no_connections".
  Written with ViewTx.ReplaceSystemGraphs; read by `SystemGraph` and `SystemDecisionCounts` (one primary-key read).
- `systems.graph` (spec, knowledge area): systems (key, title, kind, parent, connections in/out), edges, state,
  state_text, more_edges, computed_at. Edges naming a system no longer listed are dropped on read.

## systems.list additions (SystemRow)
- `decision_count`: decisions grouped by system while deriving (same engine): the store's own subsystem key when set
  (nothing sets it today: `decisions.subsystem_key` is never written, so systems.get's decision list by system is
  empty too, a separate gap), else the strongest member system of the decision's document, else the system whose
  root holds its source path. Commit-trailer and agent decisions without a path are not attributed. 0 or absent
  means none found or not computed.
- `summary`, `summary_doc_uid`: first sentence (max 200 characters) of the opening paragraph of the system's
  source-of-truth document, the paragraph systems.get quotes as `summary`. One content read per row with a source of
  truth (at most the page limit). Empty when there is none.
