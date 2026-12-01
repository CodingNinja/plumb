# fp-24c: one definition of the findings counts

**Open finding** = state confirmed ("needs a look") or suspected ("only possible"). Resolved, dismissed and held ones are not open.
One function, `FindingsLens.openCounts(of:)`, counts open findings per lens (All, Safe to archive, Conflicts, Agent files, Quiet start).
The lens chips (via `counts(of:)`/`splitCounts(of:)`) use it.

- Sidebar Findings row and the window's "N findings" (`ScaffoldDestination` reads the sidebar row) show the daemon's total of open
  findings, the same set. The tooltip says "X need a look · Y possible". (Before, the sidebar showed total minus possible.)
- Example: 12 open, 3 conflicts -> sidebar 12; lens All 12; Conflicts 3; window "12 findings".
- The page counts the findings it has loaded. While the list is loading or has more pages, its subtitle says so in words
  ("... so far · still loading the rest, so the sidebar number may be higher").
- The daemon's own Conflicts count (Today queue items, lead-161) is not used by any lens chip; the Conflicts chip is the app's
  count of open conflict findings. Follow-up (backend): share one conflict definition.
