# lead-79: Today list performance

Context: on a repo with 2,363 Today items, changing the selected entry beachballed the app. A sample showed the main thread in NSHostingView.minSize -> ViewGraph.sizeThatFits -> every TodayItemRow.body.

Decision: (1) the list is an overlay on a fixed-width clear slot, so its rows never size the column or the window; (2) `TodayItemRow` is Equatable (values and age bucket, not the callback) and used with `.equatable()`; (3) build the receipt actions map once per body. Row count is unchanged: the attention budget is the daemon's (APP_DESIGN 4.5.3); Later and Resolved are collapsed by default.

Why: a test with 2,500 rows reproduced both causes (all rows measured; all rows re-run on selection) and shows 0 rows after the fix.

Revisit if: rows become lazy-measured by SwiftUI, or Today needs rows whose height depends on the window (then the slot must say so), or the daemon's budget returns fewer items.
