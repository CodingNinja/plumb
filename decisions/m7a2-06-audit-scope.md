# m7a2-06: what TodayAudit ignores, expects and fails on

**Context.** `performAccessibilityAudit()` on the Mac app (2026-11-25 runs) reports issues of three kinds: issues in
views the frameworks own, real issues in our PlumbShell/PlumbDesign views (outside this task's scope), and anything new.

**Decision (lead, 2026-11-25).**
- Ignored as framework-owned: "Element has no description" on unnamed, unidentified groups (SwiftUI's hosting, split
  and section containers), on AppKit's toolbar overflow button ("more toolbar items") and on the system Touch Bar
  element; "Parent/Child mismatch" on the window-button group inside `_XCUI:FullScreenWindow`; any issue with no element.
- Expected failures (`XCTExpectFailure`, strict, message "a11y follow-up: lead backlog"): "Unknown role" on our
  `.accessibilityElement(children: .combine)` elements, "Contrast…" on static text inside the NEEDS YOU list (the
  selected row's secondary text), "Action is missing" on the Repository scope pill menu buttons. Each test names the
  categories its surface shows; one that no longer occurs fails the test, so the expectation is removed when fixed.
- Everything else fails the test with the element named.

**Why.** Apple's guidance is to fix real audit issues, not filter them; a separate accessibility task owns ours (the
PO: accessibility is not a show-stopper), and the strict expectations keep the list honest.

**Revisit if** the a11y task lands (remove the expectations), or a macOS update stops reporting a framework issue.
