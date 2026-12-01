# m4-10: findings store choices

## Context
`index.NewFindings(db, repoID, opts...)` implements `store.FindingStore` over findings, finding_evidence,
suppression_matches, fingerprint_aliases and attention_items.

## Decisions
- **findings.rule_id holds `RuleID.String()` ("name@N")**, rule_version its N. `FindingFilter.Rules` and the evidence
  rows (evidence.rule_id = the finding's rule, layer L2) use the same string, so a filter needs no name/version split.
- **Replace = delete the snapshot's rows in the first unit, insert in groups of 500 findings** (the units of
  records/index/index.go's batcher), then one feed row per call (entity `findings`, ids `findings`,
  `suppression_matches`, `fingerprint_aliases`; entity `attention`, id `items`). A bad record in the first group
  writes nothing; a bad record in a later group leaves the earlier units applied and a re-run completes it (the
  documented contract for writes over one unit). Known deviation from the task note (a refused replace changes nothing):
  validating the whole iterator first would buffer an unbounded set, against the streaming units of S10. Pinned by
  the contract case NoEvidenceInLaterGroupKeepsEarlierUnits (no feed row is written; the old findings are gone).
- **Evidence owned by a finding is deleted with it** (L2 rows reached through finding_evidence), except a row a
  relationship also cites.
- **No finding without evidence, twice.** The writer refuses a record with no evidence (`ErrNoEvidence`); and when
  `testing.Testing()` or `WithCheckEvidence(true)`, each unit ends with the §9.2 query over its snapshot and fails
  (rolls back) on a finding with no evidence row. `index.CheckFindingEvidence(tx)` is the unscoped query, which the
  contract suite's raw-insert test runs through the fixture hook `RawInsertWithoutEvidence`.
- **Times are Unix milliseconds** (detected_at, created_at), taken from the record (as_of), never a clock.
- **Findings order** severity (critical first) then fingerprint; cursors hold the rank and fingerprint, never a row id.
  Attention items: priority descending, then item key; the priority in the cursor is its exact decimal form.
- Basis is limited to observed, inferred, hypothesis (the table CHECK); `attested` and `judged` are refused up front.

## Revisit if
The ledger stores the rule by name instead of "name@N" (then findings.rule_id changes to Name()).
