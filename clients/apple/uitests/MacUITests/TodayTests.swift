import XCTest

/// Deciding from the keyboard on Today's Briefing (qa-14 replaced the NEEDS YOU list; design/plans/ui-tests-audit.md
/// rows 7, 7b and 8). A card opens on its own stage with ↩; there ↩ takes the main choice, ⌘1 to ⌘3 the three
/// decisions, J / ↓ the next card and K / ↑ the previous one, Esc goes back (BriefingFocusView). The demo daemon keeps
/// its state between tests, so a test that decides puts the item back with Undo.
/// Runs under `make ui-today` (every `class Today…`) or `make ui SUITE=Today`.
@MainActor
final class Today: XCTestCase {
    var repos: [TodayFixtures.Repo] { TodayFixtures.repos }
    private var busiest: TodayFixtures.Repo { repos.max { $0.needsYou < $1.needsYou }! }

    override func setUp() async throws {
        continueAfterFailure = false
    }

    // MARK: Opening and stepping

    /// ↩ opens the first card on its stage, J and ↓ show the next card, K and ↑ the previous one, Esc goes back to
    /// the Briefing with the same cards.
    func testStepThroughTheCardsByKeyboard() throws {
        let app = try TodayScreen.open(repo: busiest)
        XCTAssertTrue(TodayScreen.briefing(app).waitForExistence(timeout: 30), "Today shows the Briefing")
        XCTAssertTrue(TodayScreen.cards(app).firstMatch.waitForExistence(timeout: 30), "the Briefing has cards")
        let before = TodayScreen.cardLabels(app)
        XCTAssertGreaterThanOrEqual(before.count, 2, "\(busiest.name)'s Briefing has two cards to step between: \(before)")

        try TodayScreen.openFirstCardByKeyboard(app)
        let first = TodayScreen.stageText(app)
        XCTAssertFalse(first.isEmpty, "the stage says what the card is about")

        try app.safeKey("j", [])
        XCTAssertTrue(eventually { TodayScreen.stageText(app) != first }, "J shows the next card")
        try app.safeKey("k", [])
        XCTAssertTrue(eventually { TodayScreen.stageText(app) == first }, "K comes back to the first card")
        try app.safeKey(.downArrow, [])
        XCTAssertTrue(eventually { TodayScreen.stageText(app) != first }, "↓ shows the next card")
        try app.safeKey(.upArrow, [])
        XCTAssertTrue(eventually { TodayScreen.stageText(app) == first }, "↑ comes back to the first card")
        // K on the first card does nothing (there is no card before it).
        try app.safeKey("k", [])
        settle(1)
        XCTAssertEqual(TodayScreen.stageText(app), first, "K on the first card stays on it")

        try app.safeKey(.escape, [])
        XCTAssertTrue(eventually { !TodayScreen.stage(app).exists && TodayScreen.briefing(app).exists }, "Esc goes back to the Briefing")
        XCTAssertEqual(TodayScreen.cardLabels(app), before, "stepping decided nothing: the same cards are there")
    }

    // MARK: ⌘1–⌘3 on the stage (audit row 7b)

    /// On a card's stage the ⌘ digits are the card's decisions (the buttons show "⌘1"…"⌘3"), and the Go menu's
    /// ⌘1…⌘9 sidebar rows use the same chords. A person who presses ⌘2 while looking at the choices expects the second
    /// choice: the item is decided and leaves, and the window stays on Today. ⌘Z (Edit › Undo) brings it back.
    func testCommandDigitOnTheStageDecidesAndUndoBringsItBack() throws {
        let app = try TodayScreen.open(repo: busiest)
        XCTAssertTrue(TodayScreen.cards(app).firstMatch.waitForExistence(timeout: 30), "the Briefing has cards")
        let before = TodayScreen.cardLabels(app)
        let route = TodayScreen.selectedSidebarRow(app)
        XCTAssertNotNil(route, "a sidebar row is selected on Today")

        try TodayScreen.openFirstCardByKeyboard(app)
        let first = TodayScreen.stageText(app)
        try app.safeKey("2", .command)
        XCTAssertTrue(
            eventually(timeout: 15) { !TodayScreen.stage(app).exists || TodayScreen.stageText(app) != first },
            "⌘2 on the stage decides the card: the next card takes the stage (or the Briefing comes back)"
        )
        XCTAssertEqual(TodayScreen.selectedSidebarRow(app), route, "⌘2 on the stage did not go to the second sidebar row (Go menu)")
        ShellHarness.capture(app.windows.firstMatch, named: "today-stage-after-decision-light", in: self)

        if TodayScreen.stage(app).exists { try app.safeKey(.escape, []) }
        XCTAssertTrue(TodayScreen.briefing(app).waitForExistence(timeout: 30), "back on the Briefing")
        XCTAssertTrue(
            eventually { TodayScreen.cardLabels(app).count == before.count - 1 || TodayScreen.cardLabels(app).first != before.first },
            "the decided card left the Briefing: before \(before), now \(TodayScreen.cardLabels(app))"
        )

        // Put it back: the daemon keeps its state for the tests after this one.
        TodayScreen.pressUndo(app)
        XCTAssertTrue(eventually { Set(TodayScreen.cardLabels(app)) == Set(before) }, "⌘Z brings the decided card back: now \(TodayScreen.cardLabels(app))")
    }

    /// ↩ on the stage takes the card's main choice (the one marked "↩"); Undo brings it back.
    func testReturnOnTheStageTakesTheMainChoice() throws {
        let app = try TodayScreen.open(repo: busiest)
        XCTAssertTrue(TodayScreen.cards(app).firstMatch.waitForExistence(timeout: 30), "the Briefing has cards")
        let before = TodayScreen.cardLabels(app)
        try TodayScreen.openFirstCardByKeyboard(app)
        let first = TodayScreen.stageText(app)
        try app.safeKey(.return, [])
        XCTAssertTrue(
            eventually(timeout: 15) { !TodayScreen.stage(app).exists || TodayScreen.stageText(app) != first },
            "↩ on the stage takes the main choice and the card leaves"
        )
        if TodayScreen.stage(app).exists { try app.safeKey(.escape, []) }
        TodayScreen.pressUndo(app)
        XCTAssertTrue(eventually { Set(TodayScreen.cardLabels(app)) == Set(before) }, "⌘Z brings the card back: now \(TodayScreen.cardLabels(app))")
    }

    // MARK: Quiet start

    /// The notice of the repository in its quiet start says how many findings are held (today.get's held_count).
    func testQuietStartBanner() throws {
        let repo = try XCTUnwrap(repos.first { $0.heldCount > 0 }, "the demo has a repository in its quiet start")
        let app = try TodayScreen.open(repo: repo)
        let banner = TodayScreen.element(app, "today.quietStart")
        XCTAssertTrue(banner.waitForExistence(timeout: 30), "the quiet start notice shows for \(repo.name)")
        let texts = banner.descendants(matching: .any).allElementsBoundByIndex.flatMap { [$0.label, ($0.value as? String) ?? ""] }
            + [banner.label, (banner.value as? String) ?? ""]
        let expected = repo.heldCount.formatted()
        XCTAssertTrue(
            texts.contains { $0.contains(expected) },
            "the notice names \(expected) held findings; it reads \(texts)"
        )
        ShellHarness.capture(app.windows.firstMatch, named: "today-quiet-start-light", in: self)
    }
}
