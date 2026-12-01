import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import Testing

private typealias F = MenuBarFixtures

@MainActor
private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
    let deadline = ContinuousClock.now + .seconds(30)
    while ContinuousClock.now < deadline {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(10))
    }
    return condition()
}

private func words(_ resource: LocalizedStringResource) -> String {
    var r = resource
    r.locale = Locale(identifier: "en_US")
    return String(localized: r)
}

/// qa-09: menu bar extra audit fixes (MBX-01 to MBX-06).
@MainActor
@Suite("MenuBar: qa-09")
struct MenuBarQA09Tests {
    private func make(_ repos: [RepoRow], summaries: [ReposSummary] = [], focus: String? = nil) async -> MenuBarModel {
        let backend = MenuBarTestBackend(repos: repos, today: F.today(), summaries: summaries)
        let model = MenuBarModel(
            backend: backend, clock: FixedClock(F.now), writeMeta: WriteMetaFactory(makeID: { "id" }),
            focusedRepoID: focus, locale: Locale(identifier: "en_US")
        )
        model.start()
        _ = await eventually { model.reposLoaded && model.today != nil }
        return model
    }

    @Test("MBX-05: a row that lost access carries its folder, so Show in Finder has somewhere to go")
    func lostAccessKeepsFolder() async {
        var lost = F.repo("old", health: .lostAccess, state: .missing)
        lost.localRoot = "/Volumes/Archive/old"
        let model = await make([lost, F.repo("telltale")])
        let row = model.rows.first { $0.id == "old" }
        #expect(row?.lostAccess == true)
        #expect(row?.localRoot == "/Volumes/Archive/old")
        model.stop()
    }

    @Test("MBX-06: the stats line says broken links, not broken refs")
    func statsSayLinks() async {
        let model = await make([F.repo("telltale")], summaries: [F.summary("telltale", broken: 3)], focus: "telltale")
        _ = await eventually { model.stats != nil }
        let counts = model.stats.map { words($0.counts) }
        #expect(counts?.contains("3 broken links") == true)
        #expect(counts?.contains("refs") == false)
        model.stop()
    }

    @Test("MBX-01: with no repositories the panel says so and the model reports it empty")
    func emptyState() async {
        let model = await make([])
        #expect(model.isEmpty)
        model.stop()
    }

    @Test("MBX-01 to MBX-05: every new line of copy exists and is plain words")
    func newCopyExists() {
        let keys = [
            "menubar.settings", "menubar.quit", "menubar.more", "menubar.more.help", "menubar.empty",
            "menubar.empty.message", "menubar.add_repository", "menubar.add_repository.help",
            "menubar.add_repository.unbuilt", "menubar.lost_access.message", "menubar.lost_access.show",
            "menubar.lost_access.show.help",
        ]
        for key in keys {
            let value = words(ShellText.menuBar(String.LocalizationValue(key)))
            #expect(value != key, "\(key) has no English string")
            #expect(!value.lowercased().contains("ref"), "\(key) uses jargon: \(value)")
        }
    }

    @Test("MBX-03: the arrow keys land on a row, which is what the panel marks as selected and announces")
    func selectionMoves() async {
        let model = await make([F.repo("a"), F.repo("b")])
        model.moveSelection(1)
        let first = model.selectedItemID ?? model.selectedRowID
        #expect(first != nil)
        model.moveSelection(1)
        #expect((model.selectedItemID ?? model.selectedRowID) != nil)
        model.stop()
    }
}
