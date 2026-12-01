import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private extension Trait where Self == ConditionTrait {
    static var demoDaemon: Self {
        .enabled(if: ShellDemoDaemon.isAvailable, Comment(rawValue: ShellDemoDaemon.unavailableReason))
    }
}

/// The Checks pane's model through the real PlumbClient against `plumbd -mode demo`: the switch writes `checks.off` with
/// `settings.update`, and the findings the same daemon serves drop out and come back.
@MainActor
@Suite("Settings, Checks (demo daemon)", .serialized, .timeLimit(.minutes(5)), .demoDaemon)
struct ChecksDemoTests {
    private func wait(_ what: String, _ condition: () -> Bool) async throws {
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(20)
        while !condition(), clock.now < deadline { try await Task.sleep(for: .milliseconds(20)) }
        #expect(condition(), Comment(rawValue: what))
    }

    @Test("turning a check off removes its findings from the list and the counts, and back on restores them")
    func switchRoundTrip() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try #require(await backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let scope = Scope(repoID: tell.repoID, kind: .default, name: tell.defaultBranch ?? "main")

        let model = ChecksCatalogueModel(backend: backend)
        model.reload()
        try await wait("the checks and their switches load") { !model.packs.isEmpty && model.switches != .reading }
        #expect(model.switches == .ready(off: [], locked: false))

        let before = try await backend.findingsList(FindingsListParams(scope: scope, limit: 200))
        let rules = model.packs.flatMap(\.rules)
        let rule = try #require(before.findings.compactMap { finding in
            rules.first { $0.ruleID == finding.ruleID && finding.severity != .high && finding.severity != .critical }
        }.first)
        let aboutRule = before.findings.filter { $0.ruleID == rule.ruleID }.count
        #expect(aboutRule > 0)
        let today = try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount

        model.setOn(false, for: rule)
        let settings = { try await backend.settingsGet(SettingsGetParams(scope: .service)) }
        var stored: [String] = []
        for _ in 0 ..< 500 where stored != [rule.ruleID] {
            stored = try await settings().values.first { $0.key == ChecksPolicy.offKey }?.value.strings ?? []
            try await Task.sleep(for: .milliseconds(20))
        }
        #expect(stored == [rule.ruleID], "settings.update stored the rule name")

        let after = try await backend.findingsList(FindingsListParams(scope: scope, limit: 200))
        #expect(after.findings.filter { $0.ruleID == rule.ruleID }.isEmpty, "its findings are no longer listed")
        #expect(after.findings.count == before.findings.count - aboutRule)
        #expect(after.counts.suppressed == before.counts.suppressed, "a turned-off check is not counted as suppressed")
        #expect(after.counts.confirmed + after.counts.suspected < before.counts.confirmed + before.counts.suspected)
        let todayAfter = try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount
        #expect(todayAfter <= today)

        model.setOn(true, for: rule)
        for _ in 0 ..< 500 where !stored.isEmpty {
            stored = try await settings().values.first { $0.key == ChecksPolicy.offKey }?.value.strings ?? []
            try await Task.sleep(for: .milliseconds(20))
        }
        let back = try await backend.findingsList(FindingsListParams(scope: scope, limit: 200))
        #expect(back.findings.count == before.findings.count)
        #expect(try await backend.todayGet(TodayGetParams(repoID: tell.repoID)).needsYouCount == today)
    }

    @Test("a check that finds serious problems turns off like any other: its High and Critical findings go too")
    func seriousChecksTurnOffToo() async throws {
        let daemon = try await ShellDemoDaemon.start(events: .off)
        defer { Task { await daemon.stop() } }
        let backend = daemon.backend
        let tell = try #require(await backend.reposList(ReposListParams()).repos.first { $0.name == "telltale" })
        let scope = Scope(repoID: tell.repoID, kind: .default, name: tell.defaultBranch ?? "main")
        let open: [FindingState] = [.confirmed, .suspected]
        let before = try await backend.findingsList(FindingsListParams(scope: scope, states: open, limit: 200))
        let serious = Set(before.findings.filter { $0.severity == .high || $0.severity == .critical }.map(\.ruleID))
        try #require(!serious.isEmpty, "the demo has open High or Critical findings")
        let change = SettingChange(key: ChecksPolicy.offKey, value: SettingData(kind: .stringList, strings: Array(serious)))
        _ = try await backend.settingsUpdate(SettingsUpdateParams(scope: .service, changes: [change], meta: WriteMeta(idempotencyKey: UUID().uuidString)))
        let after = try await backend.findingsList(FindingsListParams(scope: scope, states: open, limit: 200))
        #expect(after.findings.filter { serious.contains($0.ruleID) }.isEmpty, "the person's choice hides them whatever their severity")
        #expect(after.findings.count < before.findings.count)
    }
}
