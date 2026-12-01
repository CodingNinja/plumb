# fp-06d: PlumbRender reader snapshots reviewed: reader tests pass
Next step: none (submit)
Status: ready

## Done
- Ran every suite under Tests/PlumbRenderTests/Reader (43 suites). First run: 396 tests, 212 issues: 210 snapshot
  mismatches in 45 tests, plus 2 logic failures in "Inspector layout". No reference changed size.
- Diffed every mismatch pixel by pixel (own CoreGraphics diff tool: size, changed pixels, max delta, changed area)
  and looked at the light picture of all 54 failing snapshots old | new | diff side by side, plus dark where its
  diff differed. Every change traces to landed, documented work: pp-10 (header sentence replaces the seal),
  qa-06 (banners, error actions, AI-off footnote moved to the inspector, plain inspector words), pp-15/17/18/19
  plain names, b2-09/b2-10 claim popover copy and question-mark marker, qa-05 (ContentUnavailableView empty
  states, system accent, badge sizes, label.tertiary), the reworded Verify and Refute sheets. Causes and the full
  list are in decisions/fp-06d-reader-snapshot-review.md.
- Re-recorded 210 references the m6b-01 way (deleted, then SNAPSHOT_TESTING_RECORD=missing): Evidence 60,
  Inspector 39, Modes 10, Screen 46, Sheets 20, Thread 35. The 34 matching references were not touched.
- Three test fixes (no product code changed):
  1. `ReaderScreenSnapshotTests.headerVariants`: since pp-10 all four variants drew the same "May be out of date:
     Drifting: ..." line (the demo page is drifting and that comes first), so the picture no longer showed the
     variants. They now start from a fresh page with the checks arrived, the test asserts the four sentences (up to
     date, not checked yet, may be out of date, up to date), and the new reference shows four different headers.
  2. `InspectorLayoutTests`: b2-40 made the tab switcher five icon buttons; the test looked for an
     NSSegmentedControl/NSPopUpButton, found none, and failed. It now measures the switcher's ideal and laid-out
     width in 260/320/420 pt columns (plus `theSwitcherShowsEveryTab`). Same purpose: the inspector never asks
     for more width than its column.
  3. `ThreadSnapshotTests.threadAfterAFailure`: added an assertion that the model is in the failed state after the
     failed read (it is). See Bugs 6 for the picture.
- Final run: 397 tests in 43 suites pass, no issues, no known issues. a1 (`swift build --build-tests`) passes.

## Not done
- No test run on 2026-11-30 (PO: finish today, build-only). The 397/397 green run is from 2026-11-28 and was
  not repeated after rebasing on master; a later test pass may find new drift from work landed since.
- The conductor's WIP note said "NOT reviewed"; the review above (all 210, by cause, in the decision doc) was
  done before the builder died, only the submit was missing. Checked 2026-11-30: 210 PNGs + 3 test files match the list.

## Bugs found (product code, not re-recorded around; the new references show them as they are)
1. Header sentence passes the engine's reason through raw: "May be out of date: Drifting: referenced files
   changed since the baseline" (ReaderSentenceModel uses `freshness.topReason`, which derive-world/rules.go builds as
   "<Band>: referenced files changed since the baseline"). Two labels in one line, and "Drifting"/"baseline" are
   jargon. Seen in ReaderScreen loaded/headers and the demo app.
2. Inspector About still says "Drifting" as the Health headline (about-full), while pp-15 says "May be out of
   date" elsewhere. About of a bare document reads "Validity  Not checked yet Never verified": two words for one
   state, side by side.
3. Evidence popover: "Not checked yet" header and then "Not checked yet. Plumb has not looked for evidence for this
   claim." says it twice; "Asserted", "Certainty escalated", "Hedged: 'nearest relative'" and "Repo label:
   INFERRED -> hedged" are engine words a non-technical reader can't use.
4. Refute sheet quotes the claim as raw subject + predicate + object: "kRateHz is documented as - The trim loop
   runs at 10 Hz (`kRateHz`)." (a Markdown dash and backticks in a sentence).
5. Inspector "Things to check" in the 320 pt column: the triage row truncates "Describes an earlier ver..."; the
   hypothesis card header hyphenates "Hypoth- esis" and cuts the pill to "Poss..." (pre-existing).
6. Thread pane after a failed read: the model is `.failed`, but the snapshot draws "Reading the implementation..."
   (old reference too). The pane reads again on appear (`.task(id: loadKey)`), which clears the error; the picture
   is most likely taken before that read ends. Worth checking in the app that a failed read shows Try Again
   rather than a caption that looks like it is still loading. A one-place test fix (failing the appear read too)
   did not change the picture, so I left it as a known gap in a comment in the test.
7. "Superseded" is still the word on the lifecycle pill and authority badge, while the banner says "Architecture
   replaced this document".

## Follow-ups
- `aiOffHasNoSparklePinsAndOneFootnote`: the footnote moved to the inspector (qa-06), so the reader picture no longer
  shows it; the test still checks `session.aiOffFootnote`. An inspector snapshot of About with AI off would show it.
- `overTwoMegabytes` header says "Checking..." (overlays not ready in the harness). If a >2 MB document never gets
  overlays in the app, the sentence would stay "Checking..." for good; worth one look.
- Accent and key-window state are not pinned in snapshots (same as fp-06c): checkboxes and default buttons draw in
  the inactive style, and accent references assume the default blue.

## Gotchas (for whoever touches this next)
- To re-record, delete the PNG and run with SNAPSHOT_TESTING_RECORD=missing (the helper refuses `all`/`failed`).
- Snapshot actuals go to /var/folders/.../T/<Suite>/; copy them before another run overwrites them.
- The reader filter: `--filter 'PlumbRenderTests\.(<struct names in Reader/**>)'`. The Reader run takes about 30 s
  after the build; a cold `swift build --build-tests` takes about 2.5 min.

## Needs (files outside my scope, questions)
None.

## How to verify
`make demo-bin >/dev/null && PLUMB_DEMO_PLUMBD=$PWD/.build/bin/plumbd PLUMB_DEMO_DATA=$PWD/fixtures-demo swift test
--package-path clients/apple/packages/PlumbKit --build-system swiftbuild --filter 'PlumbRenderTests\.(ReaderScreenSnapshotTests|InspectorSnapshotTests|InspectorLayoutTests|EvidenceCardSnapshotTests|SheetsSnapshotTests|ThreadSnapshotTests|ReaderModesSnapshotTests|IndexingStateSnapshotTests)'`
passes; the same with every Reader struct name gives 397 tests in 43 suites, all green.

## Progress log
- 2026-11-28T07:40Z started
- 2026-11-28 first run: 210 mismatches + 2 layout failures; reviewed all; 3 test fixes; 210 re-recorded; 397/397 green
- 2026-11-28T08:32Z WIP saved by the conductor: 214 re-recorded reader snapshot images, NOT reviewed (builder died; ticket held for tomorrow's test pass)
- 2026-11-30 resumed: confirmed review notes match the diff; a1 build passes; submitted
