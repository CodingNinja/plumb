# m5-04: DecisionStore layout

Context: decisions, options, ideas, knowledge_visibility and decision_effective needed one store (index.sql 447-514).

Decision:
- Writes are replace-only sets. Rows with source content are replaced per content oid (ReplaceDecisionsForContent / ReplaceIdeasForContent); visibility follows the content through the views. Rows without content are replaced per repository for the named source kinds (decisions) or extractors (ideas), together with explicit knowledge_visibility rows the caller computed per snapshot; a visible key that was not written is rejected. No blanket join.
- Basis `judged` is rejected on write (L1); decision_effective (ReplaceEffective) is the only place it appears.
- Reads go through decisions_visible / ideas_visible with SELECT DISTINCT (the same content at two paths of one snapshot would otherwise duplicate rows), ordered by (key, content oid), keyset cursors. Visible omits options; Decision/Options/PriorCorpus load them (at most MaxDecisionOptions = 50 each, checked on write).
- PriorCorpus returns at most MaxPriorCorpus = 500 decisions and 500 ideas (rejected/deferred/superseded/reverted decisions; rejected/abandoned/deferred ideas), Truncated says if either hit the cap.
- Feed (S4): entities "decisions", "ideas" (id content:<oid> or repo:<kinds>), "decision_effective" (id repo), view primary, one row per replace; an empty replace emits a delete.

Why: matches the m4-02 graph store shape and the index.sql comment on visibility.

Revisit if: an engine needs per-document (not per-content) replacement, or the corpus cap proves too small.
