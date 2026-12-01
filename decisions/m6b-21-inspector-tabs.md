# m6b-21: how the reader inspector is built

## Context
The task card asks for the reader inspector's content (About, Links, History, Findings, Lock) over `ReaderSession`.
The session (m6b-16) has no "open the version at commit X" intent, no section-summary call, and `findings.list` rows
carry no description. The inspector container is m6b-27's.

## Decisions
1. **About is the fixed section stack.** About shows Freshness, Authority, Claims, Findings, References,
   Implementation, History, Provenance in `InspectorSectionKind` order (5.7.13). A section appears only when the
   data supports it: Claims needs `tab_counts.claims > 0`, Findings/References/Implementation/History need their
   counts, Provenance needs at least one field. Findings, References, Implementation and History are summaries
   (count plus a button that switches tab); they do not load their lists. Branches and AI analysis are not drawn
   (no data in this build).
2. **Pure models, thin views.** Wire values become small value models (`InspectorAboutModel`,
   `InspectorConnectionGroups`, `InspectorHistoryRow`, `InspectorLockModel`, `FindingCardModel(row:detail:)`). The tab
   views take models and an `InspectorListState`, never a loader, so snapshots and tests build them by hand. Only
   `ReaderInspector` touches the session.
3. **"View at this commit" is a closure.** `ReaderInspectorActions.viewAtCommit(commitSHA)` is what the app wires;
   the session has no such intent and the session files are outside this task's scope. The row of the version on
   screen (`clocks.age.changed_commit`) says "Current version" instead of offering the button. Change Report and
   Compare are not drawn (M7b), and there are no disabled stubs.
4. **Claim counts come from the overlays.** `tab_counts` only has total and supported, so per-state rows count unique
   claim ids among `session.overlays`. Without overlays the section shows the "n of m supported" line only.
5. **Findings actions are the session's.** A finding card offers Open and Copy fix prompt (from `findings.get`'s
   fix prompt); selecting a card reads the finding and offers `availableActions(for:)` (Still true, It's wrong now,
   Describes v1). Dismissed findings sit behind `DismissedFindingsToggle`. An AI finding with no evidence is dropped
   from the list (FindingCard refuses it), never drawn empty.
6. **Tiers show as bases.** A connection's `tier` maps to the basis mark (direct observed, structural inferred,
   semantic hypothesis, 4.1.1) and its word is spoken.
7. **Loading is a caption.** Each tab loads on first show (`.task` keyed by tab and panels identity); until then a
   static caption (no spinner). A failed read shows the reader's sentence and "Try again".
8. **Strings** live in `ReaderInspector.xcstrings` (table `ReaderInspector`) with no plural variations: counts are
   written "n dependencies" style through `%lld`, so the catalog has no plural rules to keep. A test checks that
   every `InspectorText` call has the same English in the catalog.

## Revisit if
- The session gains an open-at-commit intent (wire it in the app instead of a closure).
- plumbd adds per-state claim counts to `tab_counts` (drop the overlay counting).
- A language with plural rules is added (the `%lld` phrases need variations).
