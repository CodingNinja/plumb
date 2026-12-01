import XCTest

/// Today as the Briefing (qa-14 replaced the list screen; design/plans/ui-tests-audit.md rows 6 and 43): the cards are
/// on screen, ↩ / a click opens one on its own stage, Esc comes back, and both states pass the accessibility audit, in
/// light and in dark. Runs under `make ui SUITE=TodayBriefingTests` (the ui-today class pattern picks it up too).
final class TodayBriefingTests: XCTestCase {
    override func setUp() {
        continueAfterFailure = false
    }

    @MainActor func testOpenACardAndComeBackLight() throws {
        try openAndComeBack(appearance: "light")
    }

    @MainActor func testOpenACardAndComeBackDark() throws {
        try openAndComeBack(appearance: "dark")
    }

    @MainActor private func openAndComeBack(appearance: String) throws {
        let busiest = TodayFixtures.repos.max { $0.needsYou < $1.needsYou }
        let app = try ShellHarness.launch(repo: busiest?.id, appearance: appearance)
        let window = app.windows.firstMatch
        let briefing = window.descendants(matching: .any)["today.briefing"]
        XCTAssertTrue(briefing.waitForExistence(timeout: ShellHarness.slow), "Today shows the Briefing")
        let card = window.descendants(matching: .any).matching(identifier: "today.briefing.card").firstMatch
        XCTAssertTrue(card.waitForExistence(timeout: ShellHarness.slow), "the Briefing has at least one card")
        XCTAssertFalse(card.label.isEmpty, "a card speaks its item")
        ShellHarness.capture(window, named: "today-briefing-\(appearance)", in: self)
        let page = ShellHarness.texts(in: window)
        XCTAssertTrue(ShellHarness.problems(in: page).isEmpty, "Briefing: \(ShellHarness.problems(in: page))")
        try XCTContext.runActivity(named: "audit briefing \(appearance)") { _ in try ReaderHarness.audit(app) }

        try ShellHarness.front(app)
        try card.safeClick(in: app)
        let focus = window.descendants(matching: .any)["today.briefing.focus"]
        XCTAssertTrue(focus.waitForExistence(timeout: ShellHarness.slow), "a click opens the card on its own stage")
        ShellHarness.capture(window, named: "today-briefing-card-\(appearance)", in: self)
        let stage = ShellHarness.texts(in: window)
        XCTAssertTrue(ShellHarness.problems(in: stage).isEmpty, "Card stage: \(ShellHarness.problems(in: stage))")
        try XCTContext.runActivity(named: "audit card stage \(appearance)") { _ in try ReaderHarness.audit(app) }

        try ShellHarness.front(app)
        try app.safeKey(.escape, [])
        XCTAssertTrue(ShellHarness.eventually { !focus.exists && briefing.exists }, "Esc goes back to the Briefing")
    }
}
