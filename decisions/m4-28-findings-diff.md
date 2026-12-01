# m4-28: the findings diff is operational, not part of L2

Context: §10.12 says a fingerprint missing from the new run is Resolved, "resolved by `<commit>`". A cold rebuild has
no previous run, so what it resolved cannot be reproduced.

Decision:
- The diff (new / changed / resolved, `findings.Diff`) is computed against the snapshot's stored findings read BEFORE
  ReplaceFindings. Resolved fingerprints are appended to the index change feed (S4) as entity kind
  `finding_resolved` (entity id = the fingerprint, op upsert, content hash = the resolving commit, which is this
  run's snapshot tip; empty for a folder snapshot), view "primary" for the default snapshot, else the snapshot's view.
  One unit, in fingerprint order.
- The diff output is NOT part of the L2 findings summary (the L2 determinism set: fingerprint, rule, severity, state,
  evidence refs, as_of, ledger_hash). m4-31 must list the `finding_resolved` feed rows and `Diff` as excluded.
- Ordering: the resolved rows are emitted BEFORE ReplaceFindings (the feed and the findings table are separate
  stores and cannot share a transaction). If the process dies or the write fails after the emit, a rerun still finds the
  fingerprint in the previous run and emits it again; a duplicate upsert is harmless (at-least-once, never lost).
- A rerun after a completed run resolves nothing more (the stored findings already lack the fingerprint).

Why: the store has no resolved-finding API (FindingTx only replaces), and m4-02's store contract is out of scope; the
index feed (`infra.Tx.Emit`) is the one place a per-run event can live without a new table or column (S42).

Revisit if: M5 needs a queryable resolution history (a table is then a lead decision), or a store method for resolved
findings lands.

# Other choices
- Previous run: read through `FindingReader.Findings` (full rows) instead of `Previous`, because the diff also needs
  each survivor's first_seen_commit_oid, which `PreviousFinding` lacks.
- first_seen_commit_oid: previous run's value, else the candidate's FirstSeenCommit (dups sets it), else the tip.
- +1 severity: findings whose subject is a doc with intent `agent_instructions` (the agent-instructions adapter's
  intent), or whose subject path is such a doc's path. The fingerprint does not change.
- Aliases: only for doc subjects; the live fingerprint is recomputed with each alias uid of its doc; used when the
  human ledger holds a state under it and none under the live one; smallest alias uid wins (PK is the live fingerprint).
- Two candidates with the same fingerprint: the higher severity, then evidence hash, then explanation bytes wins
  (independent of emission order); the count is reported.
- Evidence beyond store.MaxFindingEvidence (50) is not written; evidence_hash still covers all of it.
- Finding rule catalogue: `derive.FindingRules()` over the sources registered with `derive.RegisterRules`; the six
  landed rule packages are listed in eng_findings.go. A later engine with finding rules calls RegisterRules from its
  init (the findings engine reads candidates.<rule> for each, so an unregistered rule's candidates never arrive).
