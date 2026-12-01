# m4-32: engine fixes made at their source

Status: decided by m4-32 (fixture evidence). **Spec deviations for the PO** (APP_DESIGN.md not edited): the integrity change narrows 10.5 "path/symbol mentions" and the dups change adds a Jaccard and shingle floor to "containment >= 0.70".

## Decisions
- integrity (`definiteMention`): `integrity.missing_reference@1` fires only for a path mention with a directory or a
  code symbol. A bare file name (`run.log`, `config.yaml`) is prose about a runtime output or a place that cannot be
  told from a directory-relative path, and a diagram node is a concept. Consequence: a deleted root-level file written
  as a bare name gives no missing_reference (spec 10.5 says path mentions give missing_file; this narrows it to paths
  with a directory). Revert: drop the `definiteMention` call in integrity.go.
- dups: near duplicate by containment also needs Jaccard >= 0.60 (`JaccardContained`) and 50 shingles on both sides
  (`MinShingles` 20 -> 50). Lower overlap is a shared section, short notes made from one template share boilerplate.
  Unit cases: dups_test TestScoreAndClassify.
- islands: edges of type DUPLICATES do not join an island (similar notes are not a connected cluster). The check is
  on the edge type; an earlier rule-name prefix test never matched and was caught by TestIslandsIgnoreDuplicatesEdges.
- orphans: see m4-32-orphan-exemptions.md (PO approval of the spec change pending). orphans now declares
  snapshot_documents.lifecycle_base in Spec().Reads so the DAG orders it after lifecycle.

## Revisit if
The fixture expectations change or the PO wants the 10.5 behaviour exactly: revert per item.
