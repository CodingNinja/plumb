# stk-03: the lens bar and list header fit their pane

Context: in a narrow list pane (the Decisions List view, down to its 280 pt minimum), the lens capsules scrolled
sideways with scroll clipping off, so the last capsule was cut at the pane's edge ("R" for Replaced) with no sign that
more existed. The header's title and buttons truncated to "Decisi..." and "...".

Decision: the capsules step down until they fit: full size with symbol and name; smaller capsules; names without
symbols; then wrapping onto more lines (`CategoryFlow`). The bar no longer scrolls. The list header keeps the title and
buttons on one line when they fit; otherwise the buttons move under the title and wrap.

Why: ui-01 says every capsule shows its name, so symbols go before words. Mail falls back to icon-only capsules, but
that conflicts with ui-01 and with "every mark explains itself". Wrapping keeps every choice visible, where a
sideways scroll hides choices off the edge with no affordance.

Revisit if: a design pass wants a single-line bar at all widths (then an overflow "More" menu, as a toolbar's >>, is
the platform alternative).
