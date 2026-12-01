# fp-06d: PlumbRender Reader snapshot review (2026-11-28)

Policy followed: decisions/m6b-01-snapshot-policy.md (delete the reference, record it with
SNAPSHOT_TESTING_RECORD=missing, list it here). Every mismatch was diffed pixel by pixel (size, changed pixels, max
channel delta, changed area). The light picture of every failing snapshot (54) was looked at side by side, old
against new, with a diff overlay. Dark was looked at where its diff differed from light. Nothing was re-recorded
blind.

Scope: Tests/PlumbRenderTests/Reader/** (43 suites, 397 tests, 244 reference images).

## First run (before this ticket)

396 tests, 212 issues: 210 snapshot mismatches in 45 tests (6 suites), plus 2 logic failures in "Inspector layout".
No reference changed size. IndexingStateSnapshotTests (8 references) and every model, session and link suite passed.

## Causes of the 210 mismatches (all intended, from landed and documented work)

| Cause | Where it shows |
|---|---|
| pp-10: the header's verification seal and "Never verified" are folded into one sentence ("Up to date: ...", "Not checked yet", "May be out of date: ...", "3 statements here may no longer be true", "Kept as a record: ..."). The meta line says "In the "docs" folder" instead of the path | every ReaderScreen picture (header, states, error, deleted, superseded, archival, AI off, over 2 MB, empty) |
| qa-06 RDR-01/03/17: banners reworded without em dashes ("Architecture replaced this document on May 14. You're reading the old one.", "This document was deleted. You're reading its last version."), "Try Again" / "Open in Editor" on the read error, "Show What Linked Here", "Open Current Version"; the AI-off footnote moved from under the text into the inspector's About and Findings tabs; "Loading…" has its ellipsis | ReaderScreen banners, error, deleted, superseded, ai-off, loading |
| qa-06 INS-03/04 + pp-15/17/18/19 plain names: "Freshness" -> "Health", "Findings" -> "Things to check", "Show connections" -> "Show links", "No connections yet" -> "No links yet", "27 of 30 claims have evidence", "AI-read, unchecked" -> "not checked yet", "Describes v1" -> "Describes an earlier version", "Copy fix for an AI agent" -> "Copy for an AI Assistant", "(Agents are told not to re-derive this)" dropped, "No evidence found" -> "No supporting evidence found", "plumbd" -> "its background service", "Try again" -> "Try Again" | Inspector about, findings, links; evidence cards and popovers; sheets |
| b2-09 claim popover copy + b2-10: the unchecked AI claim is a question-mark circle and "Not checked yet. Plumb has not looked for evidence for this claim."; popover action rows wrap instead of sitting three to a line | every EvidenceCard popover and card |
| pp-15: the freshness ring holds no word ("Drifting"/"Unknown" no longer drawn inside it) | Inspector about-full, about-bare |
| qa-05 DS-07: empty states are ContentUnavailableView (system layout, secondary title colour) | Inspector findings/history/links/lock states, Thread empty and empty-section |
| qa-05 DS-05: accent follows the system accent (indigo -> blue) | Thread highlighted section bar, selected section row |
| qa-05 DS-06 / DS-13 / qa-06 RDR-11: badge and pill heights, `label.tertiary` light, removed diff lines in labelTertiary | lock rows (1-2 pt shifts), history and links secondary text, code peek removed line, frontmatter chips, source mode gutter |
| pp-08/qa-06 sheets: Verify sheet says "Plumb will remember the state of these, so it can tell when they change", reasons in words ("written in the text", "from the project's layout"), "Technical details" disclosure, default button "Verify"; Refute sheet quotes the claim and folds Subject/Predicate/Object under "Edit details", default button "Record"; the raw error code line (`error.refutation.exists`, `error.unavailable`) is gone | every SheetsSnapshotTests picture |
| Thread document card: the freshness half-ring is replaced by the sentence ("Needs a look"), "2 findings" -> "2 things to check" | peek-doc |

Dark, Increase Contrast and Reduce Transparency changed in step with light. Where dark differed less (lock-full
7.8 % vs 21.3 %, thread-selected 4.6 % vs 9.5 %, peek-code-diff 0.4 % vs 6.5 %) it is the light-only DS-13 token
change; six light-only mismatches (links-full, changes-verified, source-large, loading, frontmatter-grid,
thread-failed) are the same.

## Test changes

1. `ReaderScreenSnapshotTests.headerVariants`: after pp-10 all four variants (verified, never verified, drifted,
   with properties) drew the same line, "May be out of date: Drifting: referenced files changed since the
   baseline", because the demo document's freshness band is drifting and the sentence puts that first. The picture
   no longer showed what the test is for. The variants now start from a fresh page with the checks arrived
   (`ReaderSentenceModel.Inputs(isReady: true)`), and the test asserts the four sentences:
   up to date, not checked yet, may be out of date, up to date. The new reference shows four different headers.
2. `InspectorLayoutTests`: b2-40 made the tab switcher a row of five icon buttons (as Xcode's inspector). The test
   looked for an NSSegmentedControl or NSPopUpButton, found none, and failed `!rects.isEmpty`. It now measures the
   switcher itself: its ideal width and its laid-out width in a 260, 320 and 420 pt column must fit, and a new
   `theSwitcherShowsEveryTab` checks the five tabs take room. The point of the test (the inspector never asks for
   more width than its column) is kept.

## Re-recorded (210 references, every mode that failed)

- EvidenceCardSnapshotTests (60): theCardInEachState x7 statuses, thePopoverInEachState x7, theFocusedCardDrawsTheRing; 4 modes each.
- InspectorSnapshotTests (39): aboutWithEverySection, aboutOfABareDocument, findingsWithDismissedShown,
  findingsEmptyAndLoading, historyList, historyEmptyAndLoading, linksEmptyLoadingAndFailed, lockEmptyAndLoading,
  lockWithADivergedEntry (4 modes); linksOutline (3: dark unchanged).
- ReaderModesSnapshotTests (10): sourceOfASmallDocument (4); sourceFirstChunkOfALargeDocument, changesSinceVerified (3: dark unchanged).
- ReaderScreenSnapshotTests (46): headerVariants, everyBanner, loadedWithFrontmatterAndGutter, aReadErrorWithTheLastIndexedVersion,
  deletedSinceTheIndex, supersededWithItsActions, overTwoMegabytes, anEmptyFile, aiOffHasNoSparklePinsAndOneFootnote,
  aPastCommitReadsOnArchivalPaper (4); loadingIsAStaticCaption, theFrontmatterGridWhenOpen (3).
- SheetsSnapshotTests (20): verifyWithoutAWarning, verifyWithTheWorkingTreeWarning, verifyWithAnInlineError,
  refuteEmptyReason, refuteFilledWithAnError (4).
- ThreadSnapshotTests (35): threadOfTheWholeDocumentWithTheReadersSectionHighlighted, threadWithASelectedSymbolAndItsParagraphs,
  threadFilteredToThisSection, threadOfADocumentWithNoCode, threadOfASectionWithNoCode, codePeekWithAMiniDiff,
  codePeekWithoutChanges, documentCardPeek (4); threadAfterAFailure (3: dark unchanged).

The 34 references that matched (IndexingStateSnapshotTests and the unchanged dark modes) were not touched.

## Bugs found (product code, not re-recorded around: the new references show them as they are)

See handoffs/fp-06d.md "Bugs found".

## Determinism caveat (same as fp-06c)

The accent is not pinned in snapshots: references were recorded on the default (blue) accent. Checkboxes and default
buttons in the sheets draw in the inactive-window style (grey) because the snapshot window is never key; that was
already true of the old references.
