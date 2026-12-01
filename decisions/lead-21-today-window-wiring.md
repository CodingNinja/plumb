# lead-21: Today window wiring
Context: m7a2-04 built Today but the window root passed no navigation, offer or inspector.
Decision: the window root owns a TodayInspectorFeed that TodayDestination fills; navigation is TodayNavigation.window(window); the offer defaults to one over a delegate-free UNUserNotificationCenter authorizer so the app's UserNotificationsSink keeps the delegate. Review now selects the banner's repository before showing Findings, since Findings is unavailable in All repositories.
Why: no new ops or design; everything stays inside Window/.
Revisit if: the app wants one shared offer, or M7b gives Findings a filtered list.
