# pp-16: finishing the reader and folder gaps

- Menu item title is "Show Statements That May Be Wrong…" (lead's brief); the header sentence says "may no longer be true".
  Shortcut Shift-Command-J added to the reader group of the shortcut map (spec delta for APP_DESIGN 4.7; lead to record).
  While off, the tooltip says why (still checking / none found / no page open), never "nothing is wrong" before the checks finish.
- Open Finding stays in the reader window (inspector Findings tab with that card chosen and its lines marked), because
  the Findings page route has no finding selection (`WindowRoute.select` is read only by the folder page).
- Breadcrumb/jump bar folder click selects the next step down toward where you were (Finder path bar behaviour), which for
  the folder directly above a document is the document itself, the same as Command-Up.
