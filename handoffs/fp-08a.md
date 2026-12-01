# fp-08a: The stale expected failure for the Agents Sessions list is removed and the test passes on screen
Next step: single-test run, then full suite
Status: in progress

## Done
- `ShellSmokeTests.testAgentsSessionsList` no longer wraps its checks in `XCTExpectFailure` (plan row fp-08 part 1,
  audit A28 / ui-tests-audit row 30). It now asserts, on screen: the Agents ("AI assistants") row opens the page, the
  page offers a Sessions lens a person can click, a click chooses it (capsule selected), the Sessions list
  (`agents.sessions`) is on screen, and the old "Not built yet: ag-04" note is gone.
- Three test-lookup fixes, found by real runs (no assertion weakened):
  1. A lens capsule's label is "Sessions, 3 of 3" (name, place, count), not "Sessions": match the name before the comma.
  2. The accessibility tree also holds a frameless copy of the Agents page ({inf, inf}) and index-bound lookups flip
     between the copies while the page redraws ("covered or off screen; not clicked"). Each check now reads one
     snapshot of the window and keeps only elements that show inside it; the click goes through
     `XCUICoordinate.safeClick` at the capsule's on-screen spot (still front-checked).
  3. The Sessions list is taller than its pane (frame height 1670), so "on screen" means partly inside the window.
  On failure the test attaches `smoke-agents-sessions-tree` (the window's tree) for triage.
- Real UI runs (all via `swairm job start ... scripts/ui-batch.sh`, guard respected, never UI_FORCE), 2026-11-28:
  - `ui SUITE='ShellSmokeTests'` (13:12, first edit): testAgentsSessionsList failed (lookup 1); stopped after
    testEveryDestinationShowsContent{Light,Dark} passed, to rerun with the fix.
  - `ui SUITE='ShellSmokeTests'` (14:14): failed on lookup 2; stopped after testEveryDestinationShowsContentDark passed.
  - `ui SUITE='ShellSmokeTests/testAgentsSessionsList'` x4 (15:03-15:30): lookups 2 and 3 found and fixed one by one.
  - `ui SUITE='ShellSmokeTests'` (15:43, final code): 8 tests: 5 passed (testAgentsSessionsList 117 s,
    testEveryDestinationShowsContent{Light,Dark}, testEverySettingsPaneShowsContent{Light,Dark}), 0 assertion failures,
    3 stopped by XCTest's 10-minute allowance (testEveryDestinationPassesTheAccessibilityAudit{Light,Dark},
    testEverySettingsPanePassesTheAccessibilityAudit). Those three only logged their known strict expected failures
    (lead backlog: missing actions on pop-ups, contrast of secondary labels, unknown role) before running out of time;
    the machine was loaded (the guard postponed the start 9 times). They are untouched by this ticket; whether they hang
    or are just slow here is for fp-08b/c's baseline run (`make ui` exit 2 comes only from them).
- Looked at smoke-agents-light.png and smoke-agents-sessions-light.png: the Sessions lens shows real session cards
  (Claude Code on feature/can-decoder, on main) with "Review Session..." buttons.

## Not done

## Bugs found (product, not in this ticket's scope: for the bug-fix track)
- Agents page, Sessions lens: the subtitle under "AI assistants" still says "Not built yet" although the list is
  built (AgentContextModel.subtitle, key `agents.subtitle.sessions` in AgentContext.xcstrings).
- Session cards break plurals: "Read 1 files, changed 7 files", "Created 1 documents", "Read 1 documents that have
  open problems", "1 of the new documents look like throwaway notes" (AgentSessions.xcstrings has no plural
  variations; AgentSessionReceiptWords.swift).
- Accessibility: the window's tree holds a second, frameless ({inf, inf}) copy of the Agents page inside the split
  view (Group > SplitGroup > ... > "Categories"). VoiceOver and tests can land on it; worth finding which hidden view
  keeps it alive.

## Follow-ups
- design/plans/ui-tests-audit.md row 30 can be marked green from the final run above (that file is outside this
  ticket's scope; fp-08b/c or the lead updates it).
- The `onScreen(in:where:)` snapshot helper could move to ShellHarness for other lens/list lookups (fp-08b/c).

## Gotchas (for whoever touches this next)
- Lens capsules read "<Name>, <n> of <m>[, <k> items]". Match with BEGINSWITH "<Name>,".
- Don't trust `allElementsBoundByIndex` across a redraw on pages with the frameless duplicate: read one
  `window.snapshot()` and filter by frame instead.
- `design/Renders/ui/` is only filled when a `make ui` run ends (attachments exported then); a stopped job leaves none.

## Needs (files outside my scope, questions)

## How to verify
- `! grep -n 'Agents › Sessions not wired' clients/apple/uitests/MacUITests/ShellSmokeTests.swift`
- `swairm job start s -- scripts/ui-batch.sh "ui SUITE='ShellSmokeTests'"` then `swairm job wait s --for 9`; or just
  `ui SUITE='ShellSmokeTests/testAgentsSessionsList'` (about 4 minutes when the Mac is idle).

## Progress log
- 2026-11-28T02:02Z started
- 2026-11-28T02:03Z testAgentsSessionsList: expected failure removed, asserts the list and that the old note is gone
- 2026-11-28T02:32Z lens lookup: capsule label is 'Sessions, 3 of 3', match the name before the comma inside the Categories bar
- 2026-11-28T03:47Z lens lookup: take the hittable Sessions capsule, note frames when none is
- 2026-11-28T04:12Z Sessions capsule: pick the on-screen copy (a frameless duplicate page sits in the a11y tree) and click at its position
- 2026-11-28T04:18Z Sessions checks read one window snapshot each, keep only on-screen elements
- 2026-11-28T04:27Z on-screen means partly inside the window (the list is taller than its pane); tree dump on failure
