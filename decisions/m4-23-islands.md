# m4-23: islands engine choices

Context: APP_DESIGN §10.5 fixes the island rule (union-find, >= 2 docs, no root, no documented subsystem, ranked by
doc_count x recency, labelled by heading terms) but not the numbers or the identifiers.

Decisions:
- Component ids are 1-based ordinals of the components (two or more nodes) sorted by their smallest node (kind, then
  id). `store.Component.ID` is an int, so the smallest member uid cannot be the id itself; the ordinal is a pure
  function of the member set and stable across rebuilds. Nodes without an edge are in no component (as
  `GraphReader.ComponentNodes`).
- Recency = 0.5^(age / 180 days) of the newest member change against as_of (`RecencyHalfLifeDays`); unknown change
  time gives 0. Score = doc_count x recency; the rank and score are in `islands.explanation` (no rank column exists).
- Label: top 2 terms (`LabelTerms`) of lower-cased heading words of 3+ letters/digits, not numbers, not in a small
  stop list, counted across all member headings; ties alphabetical; empty when no term qualifies (the finding then
  names the first member's path).
- Finding: subject and `SubjectKey` = member with the lexicographically first uid; `EvidenceKey` is the constant
  "island", so triage state survives members joining or leaving (the fingerprint follows the subject doc);
  evidence = one `location` row per member. Severity info, basis observed.
- Roots come from `refs.Roots` with no nav entries (not persisted in M4; decisions/m4-16-gaps.md); a README's links
  are read from its links@1 edges.
- `Input.Subsystems` is a plain parameter, empty in M4; the M5 subsystems task adds the `subsystems.coverage` read
  and fills it (it edits `eng_islands.go` and `Spec`).
- `islands` and `graph_components` are now wholly [L2] tables in `engine.l2Tables` and the index.sql tags (comment
  only, no DDL change; granted by the lead), so the L2 engine's Writes validate.

Revisit if: the PO wants a different recency curve or label size, or the Map needs the island rank as a column.
