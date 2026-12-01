import XCTest

/// Record as refuted (APP_DESIGN 4.5.9, 10.19): from a claim's evidence card, with a reason, the claim shows the refuted cross.
final class ReaderRefuteTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    @MainActor func testRecordAsRefutedShowsTheCrossOnTheClaim() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        try ReaderHarness.openFirstEvidenceCard(app, window: window)
        let record = window.buttons.matching(NSPredicate(format: "label CONTAINS 'Record as refuted'")).firstMatch
        XCTAssertTrue(record.waitForExistence(timeout: ReaderHarness.slow), "the evidence card has no Record as refuted action")
        try record.safeClick(in: app)
        let sheet = window.sheets.firstMatch
        XCTAssertTrue(sheet.waitForExistence(timeout: ReaderHarness.slow))
        let reason = sheet.textFields["refute.reason"]
        try reason.safeClick(in: app)
        try reason.safeType("The code now says otherwise", in: app)
        ReaderHarness.capture(window, named: "refute-sheet", in: self)
        try sheet.buttons["ds.prominent"].safeClick(in: app)
        XCTAssertTrue(sheet.waitForNonExistence(timeout: ReaderHarness.slow))
        let refuted = ReaderHarness.labelled("refuted", in: window).firstMatch
        XCTAssertTrue(refuted.waitForExistence(timeout: ReaderHarness.slow), "the claim shows no refuted mark")
        ReaderHarness.capture(window, named: "refute-done", in: self)
    }
}
