import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// The badge rules of the sidebar (b2-17): no badge at 0 (Mail hides a zero unread count), a warning glyph only when
/// there is something to warn about, and never a number the daemon has not computed yet.
@Suite("SidebarModel: badges")
@MainActor
struct SidebarBadgeTests {
    private static let repoID = "telltale"

    private func counts(
        today: Int64 = 0, systems: Int64 = 0, decisions: Int64 = 0, ideas: Int64 = 0, documents: Int64 = 0,
        agentContext: Int64 = 0, findings: Int64 = 0, findingsPossible: Int64? = nil, notComputed: [String]? = nil
    ) -> SidebarCounts {
        SidebarCounts(
            today: today, systems: systems, decisions: decisions, ideas: ideas, documents: documents,
            agentContext: agentContext, agentsLive: 0, findings: findings, findingsPossible: findingsPossible, safeToArchive: 0, conflicts: 0, agentFiles: 0,
            notComputed: notComputed
        )
    }

    private func model(
        _ counts: SidebarCounts, indexing: Bool = false, needs: Int64 = 0, rowNotComputed: [String]? = nil
    ) async -> SidebarModel {
        var summary = MenuBarFixtures.summary(Self.repoID)
        summary.counts = counts
        summary.index = IndexFooter(activity: indexing ? .indexing : .idle, done: 0, total: indexing ? 100 : 0)
        var repo = MenuBarFixtures.repo(Self.repoID, needs: needs)
        repo.notComputed = rowNotComputed
        let backend = MenuBarTestBackend(repos: [repo], today: MenuBarFixtures.today(), summaries: [summary])
        let window = WindowModel(
            route: WindowRoute(repo: .repo(id: Self.repoID)),
            defaults: UserDefaults(suiteName: "plumb.sidebar.badge.\(UUID().uuidString)") ?? .standard
        )
        let model = SidebarModel(window: window, backend: backend)
        model.start()
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(30)
        while clock.now < deadline, model.summary == nil || model.repos.isEmpty {
            try? await Task.sleep(for: .milliseconds(10))
        }
        model.stop()
        return model
    }

    private func accessory(_ model: SidebarModel, _ destination: SidebarDestination) -> SidebarAccessory {
        model.row(for: destination).accessory
    }

    @Test("the Findings row counts what needs a look and says the possible ones apart, as the Findings page does")
    func findingsSplit() async throws {
        try #require(ShellText.isCompiled(table: "Sidebar"), "run through make test-shell, which compiles the catalogs")
        // 5 open findings, 2 of them only possible: the count is the 3 that need a look.
        let split = await model(counts(findings: 5, findingsPossible: 2)).row(for: .findings(nil))
        #expect(split.accessory == .count(3))
        #expect(split.explanation.map { String(localized: $0) } == "3 need a look · 2 possible")
        #expect(SidebarRowView(row: split).hint.hasPrefix("3 need a look · 2 possible"))
        // Nothing but guesses: no number (Mail hides a zero), yet the tooltip still says there are possible ones.
        let guesses = await model(counts(findings: 2, findingsPossible: 2)).row(for: .findings(nil))
        #expect(guesses.accessory == .none)
        #expect(guesses.explanation.map { String(localized: $0) } == "0 need a look · 2 possible")
        // An older daemon sends no split: every open finding needs a look, as before.
        let older = await model(counts(findings: 4)).row(for: .findings(nil))
        #expect(older.accessory == .count(4))
        #expect(older.explanation.map { String(localized: $0) } == "4 need a look")
        // Not computed yet: no number at all.
        #expect(await model(counts(findings: 0, notComputed: ["findings"])).row(for: .findings(nil)).accessory == .none)
    }

    @Test("a count shows only when it is computed and not a zero read while indexing")
    func shownRule() {
        #expect(SidebarModel.shown(3, computed: true, indexing: false) == 3)
        #expect(SidebarModel.shown(3, computed: true, indexing: true) == 3)
        #expect(SidebarModel.shown(0, computed: true, indexing: false) == 0)
        #expect(SidebarModel.shown(0, computed: true, indexing: true) == nil)
        #expect(SidebarModel.shown(3, computed: false, indexing: false) == nil)
        #expect(SidebarModel.shown(0, computed: false, indexing: false) == nil)
    }

    @Test("Agent Context: no badge at 0, a warning with the count above 0, grouped digits do not matter to the model")
    func agentContextBadge() async {
        let none = await model(counts(documents: 196, agentContext: 0))
        #expect(accessory(none, .agents) == SidebarAccessory.none)
        let some = await model(counts(documents: 196, agentContext: 3))
        #expect(accessory(some, .agents) == .warning(3))
        let many = await model(counts(documents: 2169, agentContext: 2169))
        #expect(accessory(many, .agents) == .warning(2169))
        #expect(accessory(many, .documents) == .count(2169))
    }

    @Test("a zero is never drawn: counted rows and Today show no badge at 0")
    func zeroShowsNothing() async {
        let model = await model(counts(documents: 196))
        for destination: SidebarDestination in [.today, .systems, .decisions, .ideas, .findings(nil), .findings(.conflicts)] {
            #expect(accessory(model, destination) == SidebarAccessory.none, "\(destination)")
        }
        #expect(accessory(model, .documents) == .count(196))
    }

    @Test("a member the daemon has not computed shows no number, even though its placeholder is 0")
    func notComputedShowsNothing() async {
        let model = await model(counts(documents: 196, notComputed: ["agent_context", "systems", "findings", "today"]))
        #expect(accessory(model, .agents) == SidebarAccessory.none)
        #expect(accessory(model, .systems) == SidebarAccessory.none)
        #expect(accessory(model, .findings(nil)) == SidebarAccessory.none)
        #expect(accessory(model, .today) == SidebarAccessory.none)
        #expect(accessory(model, .documents) == .count(196))
    }

    @Test("a today count that is not computed falls back to the repository's needs-you count when that is computed")
    func todayFallsBackToTheRepositoryRow() async {
        let fallback = await model(counts(notComputed: ["today"]), needs: 3)
        #expect(accessory(fallback, .today) == .badge(3))
        let unknown = await model(counts(notComputed: ["today"]), needs: 0, rowNotComputed: ["needs_you_count"])
        #expect(accessory(unknown, .today) == SidebarAccessory.none)
    }

    @Test("during a cold index a 0 is not shown, but a count already above 0 is")
    func coldIndexHidesZeros() async {
        let model = await model(counts(documents: 196, agentContext: 0), indexing: true)
        #expect(model.isIndexing)
        #expect(accessory(model, .agents) == SidebarAccessory.none)
        #expect(accessory(model, .systems) == SidebarAccessory.none)
        #expect(accessory(model, .documents) == .count(196))
        let counted = await self.model(counts(documents: 196, agentContext: 3), indexing: true)
        #expect(accessory(counted, .agents) == .warning(3))
    }

    @Test("VoiceOver: the name alone with nothing to say, the name and the count otherwise, never a 0")
    func spokenLabels() async throws {
        try #require(ShellText.isCompiled(table: "Sidebar"), "run through make test-shell, which compiles the catalogs")
        let quiet = await model(counts(documents: 196))
        quiet.register = .plain
        #expect(String(localized: quiet.row(for: .agents).accessibilityLabel) == "AI assistants")
        #expect(String(localized: quiet.row(for: .today).accessibilityLabel) == "Today")
        #expect(String(localized: quiet.row(for: .documents).accessibilityLabel) == "Documents, 196")
        #expect(String(localized: quiet.row(for: .systems).accessibilityLabel) == "Project areas")
        let some = await model(counts(documents: 196, agentContext: 3))
        some.register = .plain
        #expect(String(localized: some.row(for: .agents).accessibilityLabel) == "AI assistants, 3 need a look")
        some.register = .technical
        #expect(String(localized: some.row(for: .agents).accessibilityLabel) == "Agents, 3 need a look")
        let one = await model(counts(agentContext: 1))
        one.register = .plain
        #expect(String(localized: one.row(for: .agents).accessibilityLabel) == "AI assistants, 1 needs a look")
    }
}
