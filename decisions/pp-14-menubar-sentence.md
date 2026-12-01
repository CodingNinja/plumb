# pp-14: the menu bar opens with Today's sentence

- One voice: the sentence is `BriefingData.opening` itself, so the panel and Today read the same word for word.
- Shortcut for Open Today is ⌘1 (Today is Go row 1), shown beside the button and in its tooltip.
- The panel shows 5 of Today's handful (7), and says "N more in Today". Stacks show as one row.
- While checking, the sentence is Today's "Checking your repositories…"; with incomplete checks and no items it is
  "Plumb couldn't finish checking X." Never "nothing needs a look" unless the work is finished.
- The old "Today · headline" line, the overnight line and per-repository top-item lines are removed: the sentence and
  items replace them (spec delta from APP_DESIGN 4.10, which the lead may record).

## Offline and a frozen order (lead fixes, 2026-11-27)

- **Offline.** `MenuBarModel.connection` (set by `ShellAppModel`) is the app's `ConnectionModel`. When its presentation is
  offline or stopped, or a subscription ended, the sentence is the shared "Plumb isn't connected" (States table), with a
  panel-sized explanation ("what's below may be out of date") and Reconnect Now (or a spinner while it tries). The last
  items stay below it. The model no longer swallows a subscription error (`subscriptionError`, Try Again).
- **No re-ranking while open.** The order, sentence and "N more" line are fixed when the opening's own read arrives.
  Items resolved meanwhile are dimmed in place ("No longer needs a look") and skipped by the arrow keys. New items are
  counted ("2 new. Open Today to see them."), never inserted. The order is fixed again after a "Checking…" phase ends.

## Spec delta: APP_DESIGN 4.10 (for the lead to record; I never edit APP_DESIGN.md)

4.10 describes the panel as: header with Watching, the Today headline ("Today · n things need your judgment · n fixed
overnight"), one row per repository with its top item and ›, the focused repository's stats, footer. Now:
1. The headline line is replaced by Today's opening sentence (same builder, word for word, in a larger type).
2. Under it are up to 5 of Today's ranked handful (stacks as one row); each opens in the main window; "N more in
   Today" and "N new" lines. These replace each repository row's top-item line and its ›.
3. The overnight line is dropped from the panel (Today's ending still carries it).
4. Open Today shows its shortcut (Command-1).
5. The panel can say "Plumb isn't connected" with Reconnect Now; it freezes its order while open.
6. The repository rows, stats and the Watching toggle are unchanged.
