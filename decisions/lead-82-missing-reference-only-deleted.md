# lead-82: missing_reference only for things that were deleted

Status: done (engine, adapter, M4 deferrals).

## Context
`integrity.missing_reference@1` fired on every unresolved path/symbol mention, including names that never existed
(telltale: `bridge.jsonl`, a runtime file its spec describes; 1,361 medium + 167 high findings). Spec §10.5 (line 4462,
4663) and fixture `deletedReferences` define it as a reference to something that was deleted: the fix prompt names the
deleting commit and date. The spec defines no other rule for never-existed mentions, so they get no finding.

## Decision
- The engine takes history as input (`integrity.Tree.DeletedPaths` / `DeletedSymbols`, `Deletion{Commit, At,
  RenamedTo}`), the newest deleting commit of the default snapshot's first-parent history. No history entry, no finding.
  The engine stays pure (no store, git or clock). The adapter (indexer/derive/eng_integrity.go) must fill it from
  commits and commit_files; proposed code: handoff Needs.
- Fix prompt follows the spec: "references `{target}`, which was deleted in {commit} ({date}).", then renamed_to /
  candidate / no replacement, plus "It is also mentioned on lines ..." when there are several mentions. Commit is
  shortened to 7 characters, the date is the UTC date of the commit time. A rename's new path (from the link's lineage,
  else from the deleting commit) is `renamed_to`; link_to_renamed@1 (for real links) is unchanged.
- One finding per (document, target): the first mention is the finding's line, every mention is an evidence row.
- Severity rule unchanged (high for architecture/specification/api_reference/agent_instructions or source of truth).
- `definiteMention` (m4-32: bare names and diagram nodes never fire) is kept.

## Fingerprint and judgments
Fingerprint = sha256(rule name, SubjectKey = doc uid, EvidenceKey); the rule version is not part of it. EvidenceKey was
`contentOid:ordinal` (one per mention, changing on every edit of the document); it is now the target path. So
missing_reference fingerprints change once: existing human judgments on the old per-mention findings no longer attach,
and one new finding per (document, target) opens in the default state. Judgments on the new key survive every later
edit of the document and any change in the number or position of mentions. The rule stays @1: the spec does not require
a bump (a bump would not change the fingerprint either, and would ripple into spec fixtures, the Swift entropy
scenarios and the demo world). The PO accepted this (lead, 2026-11-26).

## Not done: symbol history
The index keeps symbols per live blob only, so a deleted function (`parse_packet_v1()`, fixture deletedReferences)
cannot be shown to have existed. Symbol mentions give no missing_reference until a "symbol history (deleted functions)
for integrity.missing_reference" follow-up exists; the two planted rows are deferred in the M4 eval (lead's decision:
precision over recall).

## Revisit if
Symbol history lands in the index (feed `DeletedSymbols`), or the first-parent chain bound (10,000 commits, proposed
for the adapter) hides real deletions in a long history.
