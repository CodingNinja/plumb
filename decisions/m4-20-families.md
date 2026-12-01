# m4-20: version families and same-topic clusters

## Context
§10.5 gives two L1 duplicate kinds that are not fingerprints: version families (stem normalisation in one
directory) and same topic (reference Jaccard >= 0.6, heading cosine >= 0.5, same intent family). §10.7 line 4548 picks
a family's loser by inbound links, then recency; authority must not recompute it.

## Decisions
- Edges are DUPLICATES, tier structural, layer L1, rules `families.version@1` and `families.same_topic@1`, both
  edge-only (no catalogue entry). The cluster kind is `Detail.ClusterKind` in the evidence detail.
- Version family: one edge from each loser to the winner. The detail names the winner and lists every member
  (winner first, at most 50) with inbound count, change time and role, so authority reads it. Winner = most inbound
  links (distinct documents with a links@1 doc -> doc REFERENCES edge, self links excluded, links from family members
  count), tie -> latest content-change commit time, tie -> first by path. Confidence 0.8 (VersionConfidence): equal
  names are structural evidence only.
- Stem: lower-case base name without extension; ISO dates and "(n)" are removed first (they contain the
  separators), then words split on - _ . and space; the marker words, v<digits> and 8-digit dates are dropped. A
  stem that ends up empty ("draft.md") puts the document in no family. Directory is the only scope in v1;
  `Families(docs, scope)` takes the seam for M5's subsystem scope (nil = directory only).
- Same topic: outbound references are every links@1 target of the document (docs, files, symbols); the Jaccard is of
  those sets and needs both non-empty. Candidates come from an inverted index of targets; a target linked by more
  than 200 documents (README) is not paired (counted in the debug log). Pairs inside one version family are skipped.
  Heading terms are lower-cased words of >= 3 letters or digits without a few stop words; cosine over term counts.
  One edge per pair, from the later path to the earlier, confidence min(Jaccard, cosine).
- Intent family table (my reading; the spec says "same intent family" without a list): design = architecture,
  design_proposal, specification, decision, research, investigation; guide = readme, guide_setup, api_reference,
  test_docs; planning = plan, todo; log = session_notes, meeting_notes, changelog; agent_instructions, policy and other
  stand alone. generated_reference and lfs_pointer take no part (also exempt from families, as from duplicates).

## Revisit if
The fixtures show the inbound count should ignore links from other family members, or the intent table merges or
splits too much (topic precision in M4Eval).
