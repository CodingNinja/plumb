# fp-55f: drill-in gaps

Done
- `KnowledgeListModel.isOffline`: set when a list read or the live feed can't reach Plumb; cleared by the next good read. A first load that can't reach Plumb keeps trying quietly instead of ending in "failed". `reconnect()` tries at once and keeps the rows.
- Systems, Decisions and Ideas map it to `DrillListState.offline` (rows stay, "Reconnect Now").
- "Still reading" was already mapped from the indexing signal. Relaunch into a drill already restores through the saved route.
- View > as Cards / as List (⌥⌘1, ⌥⌘2) on Decisions (`DecisionsModeMenuItems`), same choice as the page's switch; dimmed on other pages.

Not done
- Ideas has no Cards/List switch, so no menu item there.
- When offline with no rows, the top line still reads "Not connected to Plumb. Showing what was last loaded."
- After the live feed drops, the list only re-reads on Reconnect Now or the next index end.
- No tests, per the PO's rule for today.
