# b2-29: Decision Explorer and Idea Registry, built from what the index holds

## Context
b2-07 built a first list and page for Decisions and Ideas. The PO (2026-11-27): the knowledge pages a System page links
into must be first-class. This file records what the index has data for (APP_DESIGN 4.5.6, 4.5.7), what was built, and
the spec deltas.

## Survey: spec element, data source, verdict

| Spec element | Data source | Verdict |
|---|---|---|
| Decision list: status, source, date, basis, system | `decisions.list` rows | built (group, sort, filter, search) |
| Group by System / Status / Source | rows | built; adds Year decided (date) |
| Possible decisions (Hypothesis) group | `basis = hypothesis` rows | built: own last group (not in Source grouping) |
| Options, assumptions, replaces / replaced by | `decisions.get` | built (b2-07), kept |
| Tripwires: which, hit or not, evidence | ledger `decision_tripwires` + findings of rule `decision.tripwire_hit@1` | built: `decisions.get.tripwires` (new) |
| Tripwire suggestions the user ticks | `tripwires.Suggest` exists, but no op writes a tripwire | not built (no fake control) |
| Implemented in (code links) | no engine writes decision-to-file edges | no data |
| Timeline proposed to accepted | `decided_at` only, no status history | no data (the decided date is shown) |
| Compare with main, `differs on <branch>` badge | no cheap per-branch read; the spec itself defers it to v1.1 | not built |
| Idea: reasoning, why not, revisit when, related paths, related decision | `ideas.list` rows | built (UI only) |
| Idea: Copy as agent brief | rows | built (client Markdown) |
| Idea sort by date | ideas carry no date | no data (Revisit First, Title) |
| Revisit condition watching | spec says v1.x | not built (text shown, one calm line says so) |
| Link decision to system page, source doc | row fields | built |
| Link idea to decision and system | row fields | built |

## Decisions

1. **Tripwires ride on `decisions.get`**, not a new op: `tripwires: [DecisionTripwire]` (id, kind, pattern, enabled,
   hit_count, first 5 hits with path, line, excerpt). Definitions come from the human ledger; hits are the stored findings of
   rule `decision.tripwire_hit@1` whose subject is the decision (read at most 400, 200 per page). Bounded: 20
   tripwires, 5 hits each. Dependency and import hits are checked when a change or proposal arrives and are not stored, so "No match" is worded
   "Not found in the documents Plumb has read" and the page says new code is checked as it arrives. A disabled tripwire shows
   "Switched off". Deterministic, so the rows carry no AI wording.
2. **Cross-page navigation** reuses b2-28's `KnowledgeFocus`: a page asks for "show this row" and shows the destination; the
   screen selects the row once its list holds it (`followsKnowledgeFocus`, clearing filters that hide it). Pages get a
   `knowledgeNavigation` environment value, set by the window; where it is absent (renders, previews) links are plain text,
   never dead.
3. **Toolbar, not a control bar** (b2-24 and b2-26 pattern): Group By, Sort By and Filter are toolbar menus, the search is
   `.searchable` (⌘F), the count is the window subtitle. Groups are rebuilt in a view state (`DecisionsViewState`,
   `IdeasViewState`), never in `body`.
4. **Menu bar**: the decision or idea on screen publishes the existing `SystemCommandTarget`, so Edit > Copy Agent Context (⇧⌘C)
   copies its brief; Show Implementation stays disabled there. No new command ids, no registry change. Button and context
   menu read "Copy as agent brief" (the brief is the same idea as an agent context). Spec delta for approval: the System page's
   menu item name is reused for knowledge pages.
5. **Return, ⌘↩, ⌥↩** on a row open its source in the reader (or the editor for a code comment) in place, in a new tab, in a
   new window, as `OpenInPlacements` does for documents.
6. **Context menu Copy as Agent Brief on a row that is not open** reads `decisions.get` first so the brief is whole.
7. **States**: loading; indexing (progress from the error details or `_meta.indexing`, "Still reading this repository");
   offline (the window's connection banner over the kept list, or the failure view with Try Again on first load);
   empty (spec text); filtered to nothing (Clear Filters).
8. **Demo world**: the telltale repository now has 13 decisions (every status and source, options, assumptions, a
   replaced and a replacing decision, tripwires with, without and switched off) and 12 ideas (every status), and the demo
   System pages list the same ones (derived, not duplicated).

## Revisit if
The index writes decision-to-code edges (then "Implemented in"), a status history (then the timeline), or ideas get a date
(then Sort by date for ideas).
