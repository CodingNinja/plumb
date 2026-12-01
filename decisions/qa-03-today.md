# qa-03 Today: what the audit items became after the redesign

The audit (design/quality-audit.md, TOD-01 to TOD-26) was written before b2-47 (briefing: cards, stacks, one item on its
own stage), b2-51 (failed judgment), pp-04 (one item view), pp-11 (reach ranking) and ui-01 (header). The live Today is
`BriefingScreen`; `TodayScreen`, `TodayList`, `TodayDetailColumn`, `SessionReceiptGroup`, `ProgressDots` and the chips are
no longer on screen (they are still compiled and snapshot-tested; see "Dead code" below).

## Decisions (by convention; PO may overrule)

- **TOD-03 headline above ~100 items.** The opening sentence now counts the handful (at most 7: "Good morning. Seven things in
  your repositories are worth your judgment today.") and the rest as "N more can wait. They move up as you finish these."
  It never prints the size of the backlog in the headline, which is what option (b) wanted ("Many things need your
  judgment. Start with the most urgent."), so no extra string was added. A test pins it with 250 items.
- **Repository filter** is a `Picker` in menu style (current repository ticked). A host that cannot switch shows plain text,
  no chevron.
- **Keyboard**: the first card has the keyboard on arrival; ↑ ↓ move, ↩ opens the focused card (the first card when none has
  focus), ⌘C copies a card (Edit > Copy and the right-click menu). On the stage ↓/↑ step like J/K. After Esc the card that
  was open has the keyboard again.
- **Right-click on a card**: Open, the three plain choices (only those the item allows), Copy. Same choices as VoiceOver actions.
- **Later / Resolved rows** use a new `BriefingItemRow` (title on its own two lines, repository and age below, no opacity
  dimming, full title as tooltip, Copy in the context menu). The old `TodayItemRow` is untouched (dead list only).
- **Undo names**: the audit's "name the object" is not done for the single names (Edit > Undo Dismiss) because an item may be
  a finding, a document or a session, so a noun would be wrong half the time. The batch names were rewritten so they read as
  sentences ("Confirm 12 items as problems", not "Confirm Problem 12 items"). "Mark Working Notes" now matches its action.
- **Strings added to Today.xcstrings, not TodayBriefing.xcstrings** (that catalogue is outside qa-03's scope globs):
  `today.card.open`, `today.card.copy`. Move them if the lead prefers.

## Spec delta
None: APP_DESIGN is not edited.
