# m4-22: orphans engine (orphan.no_inbound@1, orphan.unreachable@1, lifecycle.temporary_never_finalised@1)

## Context
§10.5 defines two orphan rules over the doc graph and a lifecycle rule for abandoned temporary documents. The card
fixes severities (low, info) and the exempt intents; it leaves open what counts as inbound, what a root's status is,
and the severity of the lifecycle rule.

## Decision
- Inbound = distinct sources other than the document itself with a REFERENCES or DOCUMENTS edge (L1) to it, from any
  source kind: code-comment edges of M5 count when present, but only document sources carry the BFS.
- Roots (refs.Roots) are entry points and are exempt from both orphan rules; this also exempts ADRs in a README-listed
  ADR directory (they are roots). Exempt intents: changelog, agent_instructions, readme, generated_reference,
  lfs_pointer.
- unreachable: BFS along doc -> doc edges from R, reachable when distance <= 3 (`MaxHops`). Evidence detail holds
  the shortest distance found (an unbounded BFS) or null when no path exists. A no_inbound document is also
  unreachable (the fixture expects 3 + 7).
- temporary_never_finalised: intent session_notes or investigation, in-degree 0, last-change commit time known and
  `as_of - time > 30 days` (ms arithmetic, `TemporaryMaxAgeDays`). Severity info (the card gives none; it only feeds
  Safe to archive). It is not suppressed for roots or exempt intents.
- The adapter passes no nav entries to refs.Roots (no persisted nav reader yet; m4-16 gaps note).

## Why
Entry points cannot be orphans by definition; counting code comments follows the spec text; info keeps the lifecycle
rule out of the attention budget.

## Revisit if
Nav entries become readable from the store (pass them to Roots), or the PO wants temporary_never_finalised louder.
