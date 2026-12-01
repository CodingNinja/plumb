# pp-05: Decisions, redesigned (cards, article page, decision-to-system attribution)

Status: built (compiles: go build, go vet, swift build PlumbShell, xcodebuild Plumb; not tested, not rendered: token limit mode).
Spec: design/product-pages.md section 5.

## Backend
- **decisions.subsystem_key is now written.** The `decisions` engine (version 1 to 2) ends with an attribution pass
  (`decisionRun.attribute`): for every decision visible in the snapshot, the strongest member system of its source
  document, else the system whose root holds its source path (the rule of decisions/sys-map-backend.md, now one shared
  function: `sysgraph.Attribute`, built on the same `placer` the graph uses). A decision with neither is left empty; one whose
  system left the snapshot is cleared. New store call `DecisionTx.SetDecisionSystems` (UPDATE by key, one feed row
  `decisions/repo:systems`). The engine now declares reads of subsystems.* and entity_members.* (L1 columns), so it runs after the
  subsystems engine; the catalogue validates (TestFullCatalogueValidates).
  Caveat: decisions are shared across snapshots by content, but systems are per snapshot. The pass attributes for the snapshot
  being derived (the default one in practice); an overlay snapshot with different systems would overwrite it. Not measured.
- **decisions.list rows gained** `superseded_by_title`, `tripwires_set`, `tripwire_hits`, `assumptions_held`, `assumptions_changed`
  (protocol/plumb.v1/schemas/DecisionRow.json; Go, Swift and TypeScript regenerated). Cost: one pass over the ledger's tripwire
  rows, one capped pass (2,000) over the snapshot's tripwire-hit findings and at most 50 single-decision reads for replacers per page.

## Card (DecisionCard.swift, rows of the existing List so selection, keys and menus stay native)
Title = the decision as its record words it (`row.title`; falls back to the first sentence of what was decided). Under it one
line of what was decided when it adds to the title, the status pill, the basis mark, "System · Decided in March" (the year only
when it is not this year), and the health line. Developer register adds the basis label and "Decision record · path:line".
Plain register says "Under discussion" for proposed; developer keeps "Proposed". All text is built once per data change
(off the main thread above 300 rows).

## Health line (the honest version of "Still holds")
"Still holds" means Plumb checked something. A decision with no tripwire and no checkable assumption says **Not checked yet**
with a tooltip saying why. Order: replaced (Replaced by <title>) > AI-guessed (Not confirmed) > proposed/rejected/deferred/reverted
(Not agreed yet / Not in use / Not in use yet / Undone) > accepted with a tripwire hit or a changed assumption (**Something it
depends on changed**) > accepted with a tripwire set or a held assumption (**Still holds**) > Not checked yet.
Since no op writes tripwires and few decisions have testable assumptions, many cards will say Not checked yet today. That is the truth.

## Page (DecisionPage.swift)
Order: opening (status, basis, system, "Decided in March" or "Decision date not recorded", and the three actions Open Source,
Show System, Copy for an AI Agent) > The decision (title as the large sentence, then the decision text, the question) > Why
(quote, background, consequences, source link; "The source does not give a reason" when silent) > What else we considered > What it
assumes > Is it still true? (health line with its explanation, then each tripwire in words and each hit with its line; says nothing
is watching when there are none, plus a calm "not built yet" line) > Where it applies > History (cards for Replaces / Replaced by) >
the existing note on what is not shown yet. Empty parts are omitted.
Spec deltas: "Copy for an AI Agent" replaces "Copy as agent brief" in the page and the list menu (Edit > Copy Agent Context lives
outside this task's scope). The Decisions empty state uses the spec's words.

## Data gaps (nothing invented)
- No date: card leaves it out, page says "Decision date not recorded".
- Where it applies: only the system and the folder of the source file; a system's own folders are not on the decision.
- No tripwire-writing op: "Is it still true?" cannot offer to set one up.
- No proposed-to-accepted timeline, no "Implemented in".
- Tripwire hits per row are findings counts (one per tripwire and file), capped; the page lists the real hits.
