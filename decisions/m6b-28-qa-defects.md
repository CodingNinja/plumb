# m6b-28: defects found by running the Reader UI suites, and how each was handled

Context: the first real runs of the Reader UI suites (make ui-reader) on 2026-11-26 found these defects in clients/apple.

Fixed (each verified by a suite run unless noted):
- Harness: menu clicks use coordinate clicks (XCUIElement.click re-hovers a vanished menu item: "point.x != INFINITY"); bare launch flags are given an explicit YES (`-PlumbFreshReader -PlumbAppearance light` made the app open no window at all).
- Toolbar at 960 pt: the toolbar title pushed Verify and the inspector toggle into the overflow menu. The toolbar no longer shows the title (`.toolbar(removing: .title)`; the wireframe has none); inspector column min 320 so the five tabs fit; window min width 760. All six golden appearances at 1440x900 and 960x640 pass the "primary action inside the window" check.
- Verify/Record-as-refuted sheets: `sheet.confirm` replaced the `ds.prominent` identifier on the confirm button, so a sheet had no counted prominent action (DesignGateTests caught it). Tests use `ds.prominent` inside the sheet.
- ValidityMark had a label but no role ("Unknown role" in performAccessibilityAudit): trait added.
- Pin stepping (Next Margin Pin) was disabled: `pinCount` came from a gutter that was not yet hooked; the model now counts pin overlays from the session and takes the gutter from `ReaderSession.attachedGutter`. ReaderTextRepresentable showed the overlays of the update that started an install, not the latest (claims arrive after page 1), so claim pins never reached the gutter: it now shows the latest.
- Text size test measured the estimated text height, which is not stable; it checks the height changes and the Actual Size menu state.
- Verify test waited for a "drifted" label; the seal's spoken label is "Verified, but dependencies changed".

Fixed in the retry (2026-11-26):
- Claim pins were never drawn for claims inside list items: the daemon names the innermost (leaf) block, the reader only
  has top-level blocks and its runs carry top-level ids, so overlaysByBlock was keyed by an id no fragment has.
  `RenderDocument.block(for:)` falls back to the top-level block holding the overlay's source start; used by the text
  view, the gutter and the accessibility model (GutterTests.aClaimOnAnInnerBlockIDPinsInItsTopLevelBlock). Verified on
  screen: every claim pin and the lens underlines draw on src/trim/README.md.
- Return on a focused pin did nothing: `activateFocusedPin` had no caller. ReaderNSTextView.keyDown sends plain
  Return/Enter to `ReaderTextView.onReturnKey`, which the gutter sets; Next/Previous Margin Pin make the page first
  responder.
- Evidence cards were invisible to accessibility (NSTextView lists no subviews): the text view's accessibility children
  now include the accessory views (ReaderTextViewTests).
- Unnamed full-height panes (inspector, Thread columns) get the window label; the inspector's authority row has the
  static-text trait (audit "Unknown role").
- Harness `labelled` also matches a static text's value (the combined header seal exposes its words as value).

Still failing at the end of this task (not fixed):
- (retry) After Next Margin Pin the first pin shows its focus ring, but Return still opens no card and later steps do
  not move the focus (the window screenshot `no-evidence-card` shows the first pin focused after 30 rounds). Next:
  check where XCUITest's Return lands (default button from `.dsProminent()`? the menu still closing?) and whether
  `nextPin` keeps the focus across the demo timer's overlay updates; or open the card by clicking the pin.
- (retry) ReaderAccessibilityTests: the window audit now fails on contrast (secondary/tertiary label text: the
  header meta line, the Active chip, tags, "Never verified", inspector "Drifting"); whether to change tokens or accept
  system secondary labels is a design decision for the lead/PO. The Thread audit flags an unnamed "Other" 502x991.
- ReaderFlowTests.testClaimsLensAndMarginPinsOpenAnEvidenceCard and ReaderRefuteTests: after Next Margin Pin + Return no evidence card ("Record as refuted") appears; no claim pins are visible in the 1440x900 screenshot with the Claims lens on. Suspect: the gutter draws nothing for the claim overlays although `apply` runs with them (23 claims); check ReaderSurface.overlaysByBlock / GutterLayout for list-item blocks, and whether the Return key reaches the focused pin.
- ReaderAccessibilityTests: the window root group sometimes still has no description ("Element has no description", labelled by WindowContainerLabel but SwiftUI rebuilds it), and the audit of a sheet or the Thread sometimes times out ("Audit failed to complete in time").
Revisit if: a later pass finds the pin drawing cause.

Update 2026-11-26 (last run, 14 of 19 UI tests passing; Verify, DesignGate 3/3, Golden 6/6 pass):
- Pins are not in XCUI's tree (the text view is a leaf); the harness clicks them by window coordinates (265, 352) at 1440x900. The clicks do reach the gutter (mouseDown -> pinActivated -> insertAccessory returned true, logged).
- Still failing: the card is not visible after the click (screenshots identical to the page before the click). Suspect the accessory is dropped by a refresh/install of the same document (positionAccessories showed 0 accessories); a re-insert in ReaderTextView.install (same document) was added but not proven. Debug logging was removed.
- Added: accessibility labels on the Verify note and Refute fields; tall-pane labelling in WindowContainerLabel; card height re-measure when its content size changes.
- Not fixed: Thread audit still flags an unnamed 502x991 "other" element; the Refute/Flow/Accessibility(sheet) tests depend on the card.
- The PO's ui-hold.sh started again (UI runners get SIGTERM), so no further UI run was possible.
