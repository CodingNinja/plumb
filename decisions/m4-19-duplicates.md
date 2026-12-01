# m4-19: duplicates engine (exact, near, section) and its findings

## Context
§10.5 asks for exact, near and section duplicates, `duplication.exact@1` / `duplication.near@2` findings and
`duplication.section@1` relationships. The plan gives the three rule ids to the L1 edge engine, and the findings to an
L2 engine under the same ids. The framework refuses a rule id declared by two engines (`ErrDuplicateRule`), and an L1
engine cannot write `candidates.*`.

## Decision
- Two engines: `dups` (L1, writes DUPLICATES edges) and `dups_findings` (L2, emits candidates). The finding rules keep
  the ids the catalogue, the fixtures and the eval name (`duplication.exact@1`, `duplication.near@2`). The edge rows
  carry their own ids: `dups.exact@1`, `dups.near@2`, `dups.section@1`. `dups_findings` names the first two in
  `Spec.SharedReads`, so it runs after `dups`. m4-20 (families) and the inspector read the edges by these ids.
- Exact: documents sharing `normalized_sha256` form a group; every member except the first by path gets one edge to
  that original (n-1 edges, not n(n-1)/2). Empty documents never match. Edge direction is always copy -> original,
  copy being the later path.
- Near: the LSH reads the stored 128-value signatures (32 bands x 4 rows, the `minhash_bands` bucket function),
  skips pairs that are exact duplicates, then scores each candidate pair on the exact 5-word shingle sets, read
  through `Env.Extractor.Bytes` and `markdown/fingerprint` (decoded: UTF-8, BOM, UTF-16; CR normalised). Class `near`
  when J >= 0.80, or when the larger containment is >= 0.70 and both sets have at least 20 shingles (the fixture pair
  TRIM_PLAN_V2 / TRIM_ARCHITECTURE has J 0.698, containment 0.830); class `substantial` when J >= 0.50. Both classes
  get an edge, only `near` becomes a finding. A pair whose bytes are not readable (partial clone) gets no edge.
- Section: 4 bands of 16 bits over `sections.simhash`; Hamming <= 3 duplicate, 4-6 similar. One edge per pair of
  documents (rule `dups.section@1`), its evidence listing at most 20 matched sections. Pairs inside one document and
  pairs of exact-duplicate documents are skipped. Never a finding.
- A bucket over 64 members is not paired (boilerplate); the number skipped is in `Stats` and a debug log.
- Exempt: intent `generated_reference` or `lfs_pointer`, or the generated / LFS flags on the content (§10.17).
- Findings sit on the newer document (later `CommittedAt` of its last-changing commit; a tie keeps the edge's
  source). Subject key = the newer doc uid, evidence key = the older doc uid, so the fingerprint survives renames.
  Exact is `observed` (confirmed, medium; high when both documents look authoritative), near is `inferred`
  (suspected, medium).
- "Looks authoritative" = `doc_scores.authority >= 60` and the authority label is `source_of_truth` or `current`.
  The ScoreReader has no label read yet, so the adapter passes an empty label and the score alone decides
  (`dups.LooksAuthoritative`). When m4-25 exposes the label, only the adapter call changes.
- The L1 engine ignores the dirty set and recomputes the whole snapshot: an edge depends on both of its documents.

## Why
Rule ids must be unique per engine, and the finding ids are what the fixtures expect; the edge ids are internal.
Star edges keep big groups of copies linear. Containment-based near duplicates are what the fixture expects (J 0.70).

## Revisit if
The framework lets an L1 and an L2 engine share a rule id (then the edges can take the finding ids); the authority
engine exposes the label; a repository has so many near-identical documents that the bucket cap loses real pairs.
