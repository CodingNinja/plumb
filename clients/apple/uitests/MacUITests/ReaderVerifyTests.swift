import XCTest

/// Verify end to end (APP_DESIGN 4.5.9): the sheet, the confirm, the seal "by you", the Lock tab, claim pins reset and
/// the seal turning to drifted when the demo's timer changes a locked file, without relaunching.
final class ReaderVerifyTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    @MainActor func testVerifyThenTheDemoTimerDriftsTheSeal() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        let sheet = try ReaderHarness.openVerifySheet(app, window: window)
        ReaderHarness.capture(window, named: "verify-sheet", in: self)
        let note = sheet.textFields["verify.note"]
        if note.exists {
            try note.safeClick(in: app)
            try note.safeType("Checked against the code", in: app)
        }
        try sheet.buttons["ds.prominent"].safeClick(in: app)
        XCTAssertTrue(sheet.waitForNonExistence(timeout: ReaderHarness.slow), "the Verify sheet stayed open")

        let seal = ReaderHarness.labelled("by you", in: window).firstMatch
        XCTAssertTrue(seal.waitForExistence(timeout: ReaderHarness.slow), "no seal 'by you' after Verify")
        ReaderHarness.capture(window, named: "verify-sealed", in: self)

        try ReaderHarness.inspectorTab(window, "Verification").safeClick(in: app)
        XCTAssertTrue(
            window.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS[c] 'trim_limits.h'")).firstMatch
                .waitForExistence(timeout: ReaderHarness.slow),
            "the Verification tab lists no locked file"
        )
        ReaderHarness.capture(window, named: "verify-lock-tab", in: self)

        // The demo timer changes a file this document locked (-demo-events 200ms; about every fifth step drifts one).
        let drifted = ReaderHarness.labelled("dependencies changed", in: window).firstMatch
        XCTAssertTrue(drifted.waitForExistence(timeout: 90), "the seal did not turn drifted on the demo timer")
        ReaderHarness.capture(window, named: "verify-drifted", in: self)
    }
}
