# fp-06c: PlumbKit core, companion, intelligence and design tests pass; their snapshots reviewed
Next step: lead merges
Status: ready

## Done
- Ran the a1 command. PlumbCoreTests (part of the 30-test run), PlumbCompanionTests and PlumbIntelligenceTests
  already passed. PlumbDesignTests failed only on snapshots: 82 mismatches in 20 tests. There were no logic
  failures. The 3 known issues are qa-05's macOS text-size measurement (withKnownIssue).
- Diffed every mismatch pixel by pixel and looked at old and new side by side (light, plus dark where its diff
  differed). Every change traces to landed, documented work: qa-05 (system accent, 11 pt badges, tertiary/act
  colours, ContentUnavailableView), pp-15 (no word in the ring, "Not checked yet", "Health", "What changed"),
  pp-18/19 plain names, b2-10 (the unchecked claim marker is a question mark) and the knowledge card's health line.
  Causes and the full list are in decisions/fp-06c-design-snapshot-review.md.
- Re-recorded all 82 references the m6b-01 way (deleted, then SNAPSHOT_TESTING_RECORD=missing).
- One test change: CardsTests.knowledgeCards frame 740x700 -> 740x780. The taller cards overflowed the old frame and
  the picture clipped the first row's top and the focused card's ring.
- a1 now passes: 109 PlumbDesign tests (3 known issues), 30 Intelligence/Core, 11, 1, all green.

## Not done

## Bugs found (product code, not re-recorded around; the new references show them as they are)
1. FindingCard (PlumbDesign/Components/Cards/FindingCard.swift): at the card's width the action row truncates every
   button and the time: "Show in docu...", "Copy for an...", "Mark intentio...", "Found 2 hour...". A non-technical
   person can't read what the buttons do. Wrap the row, or move the less-used actions into the "..." menu.
2. FreshnessPopover (Components/Panels/FreshnessPopover.swift): the words don't agree. The intro says "Freshness
   measures...", but the row is now "Health" and the section "What changed". The unknown case reads "Not checked yet
   No verification on record", which says the same thing twice. "Monitoring:" is the only label with a colon.
3. DSCatalogView (Catalog, developer-only): the hypothesis "Worth fixing" finding card sits in a frame about 400 pt
   too tall, with blank space above it (catalogSmoke). This was already in the old reference.

## Follow-ups
- Accent is not pinned in snapshots. Since qa-05, `Color.ds.accent` follows the Mac's accent colour. These
  references were recorded on the default (blue), so on a Mac set to another accent about 40 references fail.
  PlumbSnapshotSupport (Sources, outside this scope) should pin the accent, for example by drawing with a fixed
  accent override.

## Gotchas (for whoever touches this next)
- To re-record, delete the PNG and run with SNAPSHOT_TESTING_RECORD=missing. The helper refuses `all`/`failed`.
- The PlumbDesign run takes about 15 s after the build. The whole a1 command takes about 3 min from a cold build.

## Needs (files outside my scope, questions)
None.

## How to verify
`make demo-bin >/dev/null && PLUMB_DEMO_PLUMBD=$PWD/.build/bin/plumbd PLUMB_DEMO_DATA=$PWD/fixtures-demo swift test
--package-path clients/apple/packages/PlumbKit --build-system swiftbuild --filter PlumbCoreTests --filter
PlumbCompanionTests --filter PlumbIntelligenceTests --filter PlumbDesignTests`. Every run passes, and Design reports 3 known issues.

## Progress log
- 2026-11-28T07:19Z started
- 2026-11-28 review + re-record done (ff54a352); a1 green
