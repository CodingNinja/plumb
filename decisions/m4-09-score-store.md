# m4-09: how the SQLite ScoreStore applies the m4-02 contract

## Context
records/index/scores.go and scores_read.go implement store.ScoreStore (index.NewScores).

## Decisions
- **Units**: a column-group setter reads its iterator in chunks of ScoreUnitRows (500) documents; each chunk is one unit
  with one feed row (entity "scores", id = the group). ReplaceTopicClusters and ReplaceComponents are one step each (never
  split, so a unit of their own when large) with one feed row ("topic_clusters", "components").
- **BeginL2**: unit 1 clears the snapshot's non-per-document L2 rows (clusters + members, components, islands, attention
  items, findings with the evidence only they use, suppression matches, fingerprint aliases) and deletes doc_scores rows of
  documents the snapshot no longer has; then one unit per <= 500 documents resets that range's L2 columns of
  snapshot_documents and upserts its doc_scores rows with DocScoreDefaults (the upsert leaves completion alone); the last
  step writes meta.as_of (UTC ms) and meta.ledger_hash and emits "scores"/"l2". An interrupted pass is completed by a re-run.
- **meta is one row set per index database**, as the schema defines it, so RunMeta answers with the repository's last L2
  pass and returns ErrNotFound only until the first BeginL2 has run (plus ErrNotFound for an unknown snapshot).
- **Explanations** merge with SQLite json_set under "freshness", "validity" or "authority"; an empty explanation leaves the
  stored one alone. Invalid JSON is rejected.
- **ReplaceTopicClusters** also nulls doc_scores.topic_cluster_id of the snapshot, because the old cluster rows are gone;
  the topic engine's SetRanks follows. SetRanks names a cluster by Key and fails with ErrNotFound for an unknown one.
- Evidence rows deleted with a finding in BeginL2 are only those no relationship also uses.

## Revisit if
The findings store (m4-10) keeps a finding's evidence under a different rule that BeginL2 must not touch, or L2 passes for
two snapshots must be told apart in meta.
