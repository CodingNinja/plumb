import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@Suite("Palette model")
@MainActor
struct PaletteModelTests {
    private static func makeModel(
        source: StubPaletteSource = StubPaletteSource(), repoRoot: String? = "/repo", offline: Bool = false, indexing: Bool = false,
        suite: String = UUID().uuidString
    ) -> PaletteModel {
        PaletteModel(
            source: source,
            context: { PaletteContext(repoID: "r_tell", scope: PaletteFixtures.scope, repoRoot: repoRoot, title: "telltale · main") },
            commands: { PaletteFixtures.commands },
            isOffline: { offline },
            isIndexing: { indexing },
            defaults: UserDefaults(suiteName: suite) ?? .standard
        )
    }

    /// Waits (bounded) until the model has nothing more coming.
    private func settle(_ model: PaletteModel) async throws {
        for _ in 0 ..< 300 {
            if !model.isSearching, model.settledCount != nil { return }
            try await Task.sleep(for: .milliseconds(10))
        }
        Issue.record("the palette never settled")
    }

    private func load(_ model: PaletteModel) async throws -> PaletteModel {
        model.open()
        for _ in 0 ..< 300 where model.isCatalogLoading { try await Task.sleep(for: .milliseconds(10)) }
        return model
    }

    @Test("a word finds a system, documents, a decision, an idea and a command, in the panel's order")
    func sections() async throws {
        // Documents are the daemon's to find (prefix, fuzzy, initials): it answers a document hit for the word.
        var source = StubPaletteSource()
        source.hits = { _ in
            [PaletteFixtures.hit(.doc, doc: "d_ctl", path: "docs/engine/TRIM_CONTROL.md", title: "Trim control", snippet: "Trim control", terms: ["trim"])]
        }
        let model = try await load(Self.makeModel(source: source))
        model.query = "trim"
        try await settle(model)
        #expect(model.sections.map(\.kind) == [.system, .document, .decision, .idea])
        #expect(model.sections.first?.items.first?.title == "Engine Trim")
        #expect(model.selection == model.items.first?.id)
    }

    @Test("a command is found by its title and shows its menu and shortcut")
    func commands() async throws {
        let model = try await load(Self.makeModel())
        model.query = "back"
        try await settle(model)
        let command = try #require(model.sections.first { $0.kind == .command }?.items.first)
        #expect(command.title == "Back" && command.shortcut == "⌘[" && command.detail == "Go")
    }

    @Test("> lists every command, # only systems, !d only decisions")
    func prefixes() async throws {
        let model = try await load(Self.makeModel())
        model.query = ">"
        try await settle(model)
        #expect(model.sections.map(\.kind) == [.command] && model.items.count == PaletteFixtures.commands.count)
        model.query = "#"
        try await settle(model)
        #expect(model.sections.map(\.kind) == [.system])
        model.query = "!d poll"
        try await settle(model)
        #expect(model.items.map(\.title) == ["Poll trim at 10 Hz"])
    }

    @Test("the daemon's section hits join the rows, a document is not listed twice, and the daemon's own ranking is kept")
    func daemonHits() async throws {
        var source = StubPaletteSource()
        source.hits = { _ in
            [
                PaletteFixtures.hit(.section, doc: "d_other", path: "notes/log.md", title: "Log", heading: "Week 3", anchor: "week-3", snippet: "…the trim offset moved…", terms: ["trim"]),
                PaletteFixtures.hit(.doc, doc: "d_ctl", path: "docs/engine/TRIM_CONTROL.md", title: "Trim control", snippet: "Trim control", terms: ["trim"]),
                PaletteFixtures.hit(.section, doc: "d_ctl", path: "docs/engine/TRIM_CONTROL.md", title: "Trim control", heading: "Trim limits", anchor: "trim-limits", snippet: "…limit the trim…", terms: ["trim"]),
            ]
        }
        let model = try await load(Self.makeModel(source: source))
        model.query = "trim"
        try await settle(model)
        let documents = try #require(model.sections.first { $0.kind == .document }).items
        #expect(documents.filter { $0.id == "doc:d_ctl" }.count == 1)
        // The daemon ranks (prefix, fuzzy, initials, past picks), so its order is the order shown (b2-33).
        #expect(documents.map(\.title) == ["Week 3", "Trim control", "Trim limits"])
        #expect(documents.first { $0.title == "Week 3" }?.snippet == "…the trim offset moved…")
    }

    @Test("a newer query wins over a slower, older answer")
    func staleAnswers() async throws {
        var source = StubPaletteSource()
        source.hits = { query in
            if query == "slow" { try await Task.sleep(for: .milliseconds(400)) }
            return [PaletteFixtures.hit(.doc, doc: "d_\(query)", path: "\(query).md", title: "Found \(query)", snippet: query, terms: [query])]
        }
        let model = try await load(Self.makeModel(source: source))
        model.query = "slow"
        try await Task.sleep(for: .milliseconds(150))
        model.query = "fast"
        try await settle(model)
        try await Task.sleep(for: .milliseconds(500))
        #expect(model.items.map(\.title) == ["Found fast"])
    }

    @Test("a half-typed second word is sent to the daemon as typed (it matches fuzzily), and a word nothing matches finds nothing")
    func partialWord() async throws {
        var source = StubPaletteSource()
        source.hits = { query in
            query == "calibration persist" ? [PaletteFixtures.hit(.section, doc: "d_cal", path: "cal.md", title: "Cal", heading: "Persisting", anchor: "p", snippet: "calibration is persisted", terms: ["calibration"])] : []
        }
        let model = try await load(Self.makeModel(source: source))
        model.query = "calibration persist"
        try await settle(model)
        #expect(model.items.contains { $0.title == "Persisting" })
        model.query = "traj"
        try await settle(model)
        #expect(model.items.isEmpty)
    }

    @Test("no results is its own state, and a failed search says so and keeps the local rows")
    func noResultsAndFailure() async throws {
        let model = try await load(Self.makeModel())
        model.query = "zzzzzz"
        try await settle(model)
        #expect(model.showsNoResults)
        var failing = StubPaletteSource()
        failing.hits = { _ in throw ShellError.connectionLost }
        let broken = try await load(Self.makeModel(source: failing))
        broken.query = "trim"
        try await settle(broken)
        #expect(broken.notice == .searchUnavailable && broken.sections.first?.kind == .system)
    }

    @Test("offline and indexing show their one line, and offline never calls the daemon")
    func notices() async throws {
        var source = StubPaletteSource()
        source.hits = { _ in
            Issue.record("offline must not search")
            return []
        }
        let offline = try await load(Self.makeModel(source: source, offline: true))
        offline.query = "trim"
        try await settle(offline)
        #expect(offline.notice == .offline && !offline.items.isEmpty)
        #expect(Self.makeModel(indexing: true).notice == .indexing)
    }

    @Test("without a checkout the daemon is not asked, and the titles still match")
    func noCheckout() async throws {
        var source = StubPaletteSource()
        source.hits = { _ in
            Issue.record("no checkout, no text search")
            return []
        }
        let model = try await load(Self.makeModel(source: source, repoRoot: nil))
        model.query = "trim"
        try await settle(model)
        #expect(!model.items.isEmpty)
    }

    @Test("the keyboard: arrows stop at the ends, Tab goes to the next group and round again")
    func keyboard() async throws {
        let model = try await load(Self.makeModel())
        model.query = "trim"
        try await settle(model)
        let first = model.items.first?.id
        model.moveSelection(by: -1)
        #expect(model.selection == first)
        model.moveSelection(by: 1)
        #expect(model.selection == model.items[1].id)
        model.selection = first
        model.jumpSection(forward: true)
        #expect(model.selectedItem?.id == model.sections[1].items.first?.id)
        model.jumpSection(forward: false)
        #expect(model.selection == first)
        model.jumpSection(forward: false)
        #expect(model.selectedItem?.id == model.sections.last?.items.first?.id)
    }

    @Test("Return reports the row and the keys held, and the row becomes a recent item for this repository only")
    func recents() async throws {
        let suite = UUID().uuidString
        let model = try await load(Self.makeModel(suite: suite))
        var opened: [(String, LinkClickModifiers)] = []
        model.onActivate = { opened.append(($0.id, $1)) }
        model.query = "trim"
        try await settle(model)
        model.activateSelection(modifiers: .command)
        #expect(opened.first?.0 == "system:engine-trim" && opened.first?.1 == .command)
        let again = Self.makeModel(suite: suite)
        again.open()
        #expect(again.sections.first?.kind == nil && again.items.map(\.id) == ["system:engine-trim"])
        #expect(again.isShowingRecents)
    }

    @Test("a recent command that is no longer available is dropped")
    func staleRecentCommand() throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        let model = Self.makeModel(suite: suite)
        model.open()
        model.recordRecent(PaletteItem(id: "command:gone", kind: .command, title: "Gone", target: .command(id: "gone")))
        model.recordRecent(PaletteFixtures.commands[0])
        model.open()
        #expect(model.items.map(\.id) == ["command:go.back"])
        _ = defaults
    }
}
