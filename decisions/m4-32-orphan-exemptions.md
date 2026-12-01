# m4-32: orphan exemptions beyond APP_DESIGN 10.5

Status: lead approved 2026-11-26 (answer to m4-32's ask); PO approved 2026-11-27; APP_DESIGN 10.5 updated (lead-75).

## Context
APP_DESIGN 10.5 exempts only changelog, agent_instructions, readme, generated_reference, lfs_pointer and ADRs in an
ADR directory from `orphan.no_inbound@1` and `orphan.unreachable@1`. The small/telltale fixture (orphansAndIsland,
15.4: "3 orphan findings") does not plant orphans for its session notes and investigations
(SESSION_SUMMARY_*.md, *_ANALYSIS.md), nor for superseded/archived documents or exact copies. Following 10.5 to the
letter, TestM4Eval small scores orphan.no_inbound P=0.38 and orphan.unreachable P=0.58 (5 extras each).

## Decision
`backend/internal/engines/orphans`: session_notes and investigation documents are exempt from the two orphan rules
(they keep `lifecycle.temporary_never_finalised@1`, which already covers "never linked, never finalised"), and a
document whose lifecycle_base is superseded, archived or historical, or whose content is an exact copy of another
document, gets no orphan finding (another finding already says it is not current or is a duplicate).
TestOrphansFindings (internal/indexer/derive) asserts this: notes, an investigation, a superseded, an archived and two
copied documents get no orphan finding; the lonely document and the island still do.

## Proposed spec change (for the PO; APP_DESIGN.md not edited)
10.5 Orphans, "Exempt intents": add session_notes and investigation (reported by lifecycle.temporary_never_finalised@1
instead), and add "documents whose lifecycle is superseded, archived or historical, and exact duplicates, are not
also reported as orphans".

## Revisit if
The PO rejects the spec change: restore the 10.5 exempt list in orphans.exempt(), drop covered(), restore the
previous TestOrphansFindings rows, and change the fixture's orphan expectations instead.

## Known limits
An exact copy suppresses the orphan finding on the original as well as the copy, because both hold the same content
oid and nothing says which one is the copy. A session note younger than 30 days gets no finding at all
(lifecycle.temporary_never_finalised fires only after 30 days). Both are accepted for v1; the unit test
TestExemptAndCoveredDocumentsAreNoOrphans in engines/orphans pins today's behaviour.
