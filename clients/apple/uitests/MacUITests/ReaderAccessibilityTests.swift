import XCTest

/// `performAccessibilityAudit()` on the Reader window, each inspector tab, both sheets and the Thread (BUILD_PROMPT 7).
final class ReaderAccessibilityTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    @MainActor func testWindowAndEveryInspectorTabPassTheAudit() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        try ReaderHarness.audit(app)
        for tab in ReaderHarness.inspectorTabs {
            try ReaderHarness.inspectorTab(window, tab).safeClick(in: app)
            try ReaderHarness.audit(app)
        }
    }

    @MainActor func testVerifySheetPassesTheAudit() throws {
        // TRIM_CONTROL.md is short: the audit of a long page does not finish in the framework's time limit.
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimControlDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        _ = try ReaderHarness.openVerifySheet(app, window: window)
        try ReaderHarness.audit(app)
    }

    @MainActor func testRecordAsRefutedSheetPassesTheAudit() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        try ReaderHarness.openFirstEvidenceCard(app, window: window)
        let record = window.buttons.matching(NSPredicate(format: "label CONTAINS 'Record as refuted'")).firstMatch
        XCTAssertTrue(record.waitForExistence(timeout: ReaderHarness.slow))
        try record.safeClick(in: app)
        XCTAssertTrue(window.sheets.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        try ReaderHarness.audit(app)
    }

    @MainActor func testThreadPassesTheAudit() throws {
        let app = try ReaderHarness.launch(doc: ReaderHarness.trimControlDoc)
        let window = ReaderHarness.readerWindow(app)
        XCTAssertTrue(window.textViews.firstMatch.waitForExistence(timeout: ReaderHarness.slow))
        let before = window.scrollViews.count
        try ReaderHarness.choose(app, "Document", "Show Implementation")
        let opened = expectation(for: NSPredicate(format: "count > %d", before), evaluatedWith: window.scrollViews)
        wait(for: [opened], timeout: ReaderHarness.slow)
        try ReaderHarness.audit(app)
    }
}
