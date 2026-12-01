# mp-15: claims, implementation and sidebar counts in real mode

## Context
claims.get, documents.implementation and the claim part of documents.overlays and tab_counts were served by the demo only. The real service had no
documents.overlays op at all (mp-13 only contributed a finding OverlayProvider, which nothing called), so the reader got method-not-found for every pin.
The index handle of the daemon only carried the FindingReader.

## Decision
- `service/claims` binds claims.get, documents.implementation and documents.overlays (the op merges every registered `kit.OverlayProvider`, sorted by
  position: claim pins, then finding pins), plus a claim-pin provider, a `DetailEnricher` (claims, claims_supported, implementation tab counts) and a
  `SummaryCounter` (systems, decisions, ideas of repos.summary). All pack `core`, version 1.
- The daemon's index handle (`indexWithFindings`, daemon/l2findings.go, runtime_repo.go) also carries ClaimReader, SubsystemReader and DecisionReader
  (same SQLite file), reached with `kit.As`.
- Claim id: `<repo id>.<doc uid>.<content oid>.<ordinal>` (no scope needed, as finding ids). claims.get looks the claim up in that content and shows it in the
  first snapshot (default first) that holds the document at that content.
- Status: refutation row -> `refuted`; stored state supported/verified -> `supported`, drifted -> `evidence_changed`, contradicted -> `contradicted`,
  unevidenced -> `unsupported`; **no state row -> `ai_unchecked`** (extracted, not checked; never shown as supported). certainty_escalation is not derived
  here (no engine output for it on the claim rows).
- Pins anchor to the top-level render block that holds the claim's first byte (as finding pins do) and carry the claim's own byte range.
- Implementation items: source files and symbols (`path::name` keys) that the document's resolved links and path mentions point at, ranked by count
  (direct, observed, with the blocks that mention them and a first-lines peek), then the subsystem whose root holds the document (structural, inferred;
  path is the subsystem's first root directory). A section anchor limits the files to that section and its sub-sections.
- Counts stay in the not-computed form when the store has no rows: claims = 0 rows, systems/decisions/ideas = 0 rows, claims_supported without any state
  row, implementation with no links and no subsystem. A store cannot tell "never derived" from "derived, nothing found", so a true 0 shows as unknown
  rather than a guessed 0.

## Revisit if
An engine run marker lands (then 0 can be a real count), M5 derives certainty_escalation or AI reads for claims, or documents.overlays moves into the docs
area (then drop the op from this package).
