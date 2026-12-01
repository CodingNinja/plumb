# m5-25: doc divergence design

Context: consistency.doc_divergence@1 needs "modified on both sides since the merge-base" and claim value conflicts across snapshots.

Decision:
- One rule, two evidence kinds (both_modified observed; claim_value inferred, head_value vs snapshot_value in the detail). The rule is Observed so both candidate bases are allowed.
- Runs for non-default snapshots only, over documents whose snapshot record is Diverges=modified (windowed: unchanged documents cost nothing). Claims come from Env.Extractor (re-extraction), keyed by claims.Key.
- Content at the merge-base is the newest revision of the document committed at or before the merge-base commit's committer time (at most 200 revisions read per document). This is an approximation of ancestry that needs no per-commit git work; clock skew can misplace it, and then the "both modified" finding is only missed or, rarely, raised early. If the merge-base is unknown, only claim conflicts are reported.

Revisit if: an indexed ancestry reader (IsAncestor over stored commits) becomes available to engines.
