# m4-27: topic clusters, Source of truth, Contested, labels

## Context
§10.7 defines topic clusters as the union of duplicate, version-family and same-topic clusters, a Source of truth
rule, Contested, structural supersession and the label mapping. Several readings are left open.

## Decisions
- **One cluster per document.** The clusters are the connected components of the four edge rules
  (dups.exact@1, dups.near@2 with class "near", families.version@1, families.same_topic@1), because
  doc_scores.topic_cluster_id holds one cluster. The kind is the first present of version_family, exact_duplicate,
  near_duplicate, same_topic, subsystem_topic. A near-duplicate edge of class "substantial" (overlap, not a near
  duplicate) does not cluster.
- **M5's input.** `topics.Input.Groups` (kind subsystem_topic, member docs of one subsystem in one intent family) is
  united with the links; M5 fills it from eng_topics.go and changes nothing else.
- **Source of truth** = rank 1 with A >= SourceOfTruthMinA (60) and gap to rank 2 >= SourceOfTruthMinGap (15). Ranks:
  authority desc, then path, then uid. Only clusters have one; a lone document never is (a ledger pin
  source_of_truth still labels it so).
- **Contested** = no Source of truth and the top two within 15 and both >= 50. Both top documents get
  authority_contested. The finding authority.competing_descriptions@1 (inferred, medium; high when either is
  architecture or agent_instructions) has subject key = the smaller uid of the pair and evidence key = the other, so
  it survives rank swaps and a third member joining.
- **Roles.** canonical = the Source of truth; superseded_candidate = in a version_family or near_duplicate cluster, a
  better ranked member was created after this document last changed (it has not changed since); duplicate = the
  rest of an exact or near cluster that has a canonical; member otherwise. A suggestion only: the label stays
  Current and lifecycle is never written.
- **Labels** (§10.7): Source of truth (cluster or pin), pins working_notes / historical, Superseded (lifecycle_final
  only), Historical (final archived/historical/completed), Working notes, Proposal, else Current. A pin made
  not_authoritative gives no label (its score is 0).
- **lifecycle_final is not readable through ScoreReader** (it has no such column on any reader record). The adapter
  reads it through an optional `LifecycleL2(ctx, key, doc)` method on the score store (the test fakes have it) and
  otherwise falls back to lifecycle_base, so human overrides and draft/needs_review are not seen until a reader
  exists. Needs: the store owner adds the column to ScoreReader or the document record.
- **Size.** A union over store.MaxClusterMembers (1000) keeps the best ranked members and says how many were not
  listed in the explanation.
- **manifestFacts: SETUP.md contested with README.md** works only if a same_topic or duplicate edge joins them; no
  special case. If the M4 corpus has none, the eval lists it as Deferred (needs M5 subsystem clusters).

## Revisit if
M5's subsystem clusters should not merge with duplicate clusters (then a document needs several clusters and
topic_cluster_id a second column).
