# m7a2-04: the Today screen

**Context.** The screen composes m7a2-02 rows, m7a2-03 card and the m7a-06/09/11/14 models inside `TodayDestination(model:)`, which the window root (outside this task's scope) still calls with the model alone.

**Decision.**
- Pure `TodayScreen(data:now:actions:)` over plain `TodayScreenData` and `TodayScreenActions` closures; `TodayDestination` is the live host (builds `TriageController`, `JudgmentUndoController`, publishes `\.triageTarget`, fades resolving rows 0.25 s then `finishResolving`). Without the host passing a `ShellEnvironment`, it is made from the model's own backend and clock; the notification offer and navigation are optional init parameters.
- The list is a `List` whose selection is the card with focus; `.onKeyPress` maps to `TriageKeyPress` (`KeyEquivalent.character`, so option-E is `e`+option) and goes through `TriageController.handle` (the gate). A key the controller does not take, if a typed letter, is reported with `listDidTypeSelect()`.
- Empty state: `TodayEmptyState` reproduces `EmptyState`'s layout because `EmptyState` only takes an SF Symbol and the template plumb bob is a custom symbol in this package's assets.
- Rows show their quick actions and swipes (m7a2-02); keycaps appear only on the card.
- [Locate...] and [Remove] for a missing repository are absent (plumb.v1 has no such operation).

**Revisit if** the window root passes the environment, navigation and offer (then drop the fallbacks), or `EmptyState` accepts a custom image.
