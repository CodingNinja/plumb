# fp-55a: deeper drill (nav-05)

Done
- A decision on a System page, and the Related decision on an Idea page, open one level deeper in the right column
  (breadcrumb Systems › Engine Trim › the decision). Back (⌘[, Esc, ⌘↑, breadcrumb) returns to the page it came from.
- `Knowledge/SystemPageNested.swift`: `NestedDecisionPage` (reads the decision by key, tells the window its title) and
  `DrillPlace.openDecisionDeeper`. Hosts give the reading model through `\.nestedDecisionModel`.
- Out-of-scope files touched minimally: SystemsScreen.swift, IdeasScreen.swift, KnowledgeHosts.swift (detail closure / environment only).
- Not drilled in (List view, previews): links still go to the Decisions page as before.

Departure kept: a decision's "Replaced by" link opens the replacement in the same deeper column (replaces, as Finder's column view does).
Not done: no tests, no screenshots (PO 2026-11-30). Decision-page flight is a crossfade, not a card flight.
