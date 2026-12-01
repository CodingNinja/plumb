# nav-07: Decisions on the drill-in: three choices

Spec: design/ideas.drill-in-navigation.md (section 6, Decisions row). Lead approved every section 11 recommendation.

1. **Decisions gets a Cards / List switch (new).** Decisions had no view choice; its screen was already the list with the page beside
   it. The spec's rule is "Gallery and Map drill in, List keeps the table and the page beside it", so Cards is the new default
   (full-width cards, then the drill-in) and List is today's split, unchanged. The choice is remembered per window
   (`SceneStorage`). Not done: View > as Cards / List in the menu bar and a profile setting (they live in the Systems-only
   `systemsViewTarget` and `ProfileRegistry`; a shared one is a follow-up for the lead).
2. **"Replaced by" picks the other decision in the column; it is not a deeper drill.** Spec section 6 says the deeper drill. Both
   decisions are in the same list, so the narrow column already shows the other one: picking it highlights its row and replaces the
   history step (as every column pick does). A nested page would leave the column highlighting the wrong decision, and the
   breadcrumb would read `Decisions > A > B` for a sibling. The nested drill stays for cards from another page (nav-05).
   If the lead prefers the spec, `DecisionPage.select` becomes `place.enterNested(DrillItemRef(kind: .decisions, key:))` and
   `DecisionsScreen.detailPage` renders a second `DecisionPage` for `context.nested`.
3. **Space stays Quick Look; Return opens.** The spec lists Space as an open key. qa-04 made Space the card's Quick Look (Finder's
   convention), and the platform convention wins (CLAUDE.md). Return, a click and VoiceOver's default action open.
