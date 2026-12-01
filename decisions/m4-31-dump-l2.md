# m4-31: dump layers L1 and L2

Context: m3b-20 left L2 unavailable and listed M4's tables as "filled later". PO 2026-11-26 (v1 lean): L1 stays a
byte-for-byte dump, L2 is compared as the same findings.

Decision:
- L1 gains `evidence` (layer L1 rows, snapshot as view, no ids) and `relationships.evidence_ref`, the canonical JSON
  (`json_object`, fixed key order) of the cited evidence row. L2 edges and L2 evidence stay out of the L1 dump.
- `Layers L2` writes `findings_summary` lines (view, fingerprint, rule_id, severity, state = default_state, sorted
  evidence refs {kind, ref, path, line}) and one `findings_meta` line (meta.as_of, meta.ledger_hash). ref = symbol
  key, else content oid, else commit oid. Triage state lives in the ledger, so state here is the index's
  default_state; ledger_hash covers the rest. Both layers = L1 then L2.
- Third list `dumpSummarised` (findings, finding_evidence, doc_scores, attention_items, topic_clusters and members,
  graph_components, islands, suppression_matches, fingerprint_aliases). M5's tables and the not-yet-filled L1 tables
  stay in `dumpExcluded`. A test requires every table in exactly one list.
- The findings diff change-feed rows stay excluded (change_feed, operational).
- doc_scores.completion is the one L1 column of doc_scores; nothing fills it separately yet, so it is not dumped.

Revisit if: a later engine writes completion without the L2 pass, or a divergence appears that findings do not show.
