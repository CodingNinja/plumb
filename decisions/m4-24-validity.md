# m4-24: validity engine choices

## Context
Spec §10.6 defines four states this engine produces from a human verification, its lockfile and the snapshot, and
leaves open how entries of each dep_kind are compared, what "missing" means for a lockfile target, and what an
entry the snapshot cannot answer counts as.

## Decision
- Only `Ledger.Human()` rows count. The applicable verification is the newest human, judged, whole-document
  (no claim key, no section anchor) one whose commit is an ancestor of the tip, ancestry from the index commit graph
  (same rule and bound as freshness).
- Precedence: evidence_broken (a direct dependency missing, or a claim that lost all direct evidence) > drifted
  (an entry mismatches, or a structural lockfile target is gone) > unknown (an entry could not be checked) >
  verified_current. No applicable verification and nothing missing: unknown. suspected_inaccurate is never produced.
- Missing direct dependencies come from links@1 direct file and symbol edges whose target is absent from the
  snapshot and from link resolutions (missing path or symbol mention, missing non-document link target; a missing
  document target is a broken link, freshness's concern), plus lockfile entries of direct tier whose target is gone.
  They count with or without a verification.
- Entry checks: file/doc by blob; symbol by signature then body hash (a file whose blob equals the locked one
  matches without symbols); literal by byte search in the recorded file (Extractor.Bytes, only for literal entries);
  fact/config_key by value. api_op and dependency compare the recorded fact, else the recorded blob, else stay
  unchecked. An entry that cannot be answered (symbols never extracted, bytes not available, no value recorded) is
  `unchecked`: it makes the state unknown, never verified_current and never drifted.
- `LostClaims` is the documented input for "a claim lost all its direct evidence"; M5's claim states fill it. Until
  then the adapter leaves it empty.
- No rule id is declared (score column only); the explanation carries `"rule": "validity@1"`.

## Why
Honest default over a guess (§10.6 "unknown (honest default)"); a deleted direct target is what evidence_broken
means, a deleted structural one is a change to verified material.

## Revisit if
M5 claim states land (fill LostClaims), or the lockfile gains a recorded path for literals that today lack one.
