import Foundation
@testable import PlumbShell
import Testing

/// PO decision 2026-11-25 (decisions/lead-23-shortcuts-follow-sidebar.md): ⌘N opens the Nth row the window's lens
/// shows, in the order it shows them. Learn ships with M13, so these tests stand a Learn-like lens in beside Build:
/// a different order, then one that hides rows.
@MainActor
@Suite("Shortcuts follow the sidebar")
struct ShortcutsFollowSidebarTests {
    private static let learn = lens(
        id: "learn",
        order: [.today, .ideas, .decisions, .systems, .agentContext, .documents, .agents, .findings(nil), .timeline]
    )
    private static let learnShort = lens(
        id: "learn-short",
        order: [.today, .ideas, .decisions, .systems, .agentContext, .documents, .findings(nil)],
        hidden: [.timeline, .agents]
    )

    private static func lens(id: String, order: [SidebarDestination], hidden: [SidebarDestination] = []) -> LensDefinition {
        let build = LensCatalog.build
        return LensDefinition(
            id: id, titleKey: build.titleKey, home: build.home, sidebarOrder: order, hiddenSidebarItems: hidden,
            defaultFilters: build.defaultFilters, detailLevel: build.detailLevel, terminology: build.terminology,
            audience: build.audience, notificationProfile: build.notificationProfile
        )
    }

    private func window(lens: LensDefinition, repo: RepoSelection = .repo(id: "r1")) -> WindowModel {
        let suite = UserDefaults(suiteName: "plumb.followsidebar.tests.\(UUID().uuidString)") ?? .standard
        return WindowModel(route: WindowRoute(repo: repo), defaults: suite, lensFor: { id in
            [LensCatalog.build, Self.learn, Self.learnShort].first { $0.id == id } ?? lens
        })
    }

    private func host() -> CommandHost {
        CommandHost(openWindow: { _ in }, openTab: { _ in }, showKeyboardShortcuts: {}, copy: { _ in })
    }

    /// What the sidebar draws, top to bottom, written out by hand.
    private static let buildDrawn: [SidebarDestination] = [
        .today, .systems, .decisions, .ideas, .documents, .agents, .findings(nil), .timeline,
    ]
    private static let learnDrawn: [SidebarDestination] = [
        .today, .ideas, .decisions, .systems, .documents, .agents, .findings(nil), .timeline,
    ]

    @Test("Build: each visible row's number is its position, and ⌘N opens it")
    func build() {
        let lens = LensCatalog.build
        #expect(lens.numberedSidebarRows == Self.buildDrawn)
        let model = window(lens: lens)
        let context = CommandContext(window: model, host: host())
        for (offset, destination) in Self.buildDrawn.enumerated() {
            #expect(lens.shortcutNumber(of: destination) == offset + 1)
            ShellCommandHandlers.perform(ShellCommandRegistry.goRowID(offset + 1), in: context)
            #expect(model.destination == destination, "⌘\(offset + 1)")
        }
        // Agent Context is a lens of the Agents row, so it takes no number: eight rows, and ⌘9 has nothing to open.
        #expect(!lens.numberedSidebarRows.contains(.agentContext))
        #expect(!ShellCommandHandlers.isEnabled(ShellCommandRegistry.goRowID(9), in: context))
    }

    @Test("Learn: the same, in Learn's order")
    func learn() {
        let model = window(lens: Self.learn)
        model.setLens("learn")
        #expect(model.lens.numberedSidebarRows == Self.learnDrawn)
        let context = CommandContext(window: model, host: host())
        for (offset, destination) in Self.learnDrawn.enumerated() {
            #expect(model.lens.shortcutNumber(of: destination) == offset + 1)
            ShellCommandHandlers.perform(ShellCommandRegistry.goRowID(offset + 1), in: context)
            #expect(model.destination == destination, "⌘\(offset + 1)")
        }
    }

    @Test("a lens switch renumbers: the same key opens a different row")
    func switchRenumbers() {
        let model = window(lens: LensCatalog.build)
        let context = CommandContext(window: model, host: host())
        ShellCommandHandlers.perform("go.row5", in: context)
        #expect(model.destination == .documents)
        ShellCommandHandlers.perform("go.row2", in: context)
        #expect(model.destination == .systems)
        model.setLens("learn")
        ShellCommandHandlers.perform("go.row2", in: context)
        #expect(model.destination == .ideas)
        ShellCommandHandlers.perform("go.row4", in: context)
        #expect(model.destination == .systems)
        model.setLens("build")
        ShellCommandHandlers.perform("go.row4", in: context)
        #expect(model.destination == .ideas)
    }

    @Test("a row the lens hides takes no number, and ⌘N past the last visible row does nothing")
    func hiddenRowsAndOverflow() {
        let model = window(lens: Self.learnShort)
        model.setLens("learn-short")
        let context = CommandContext(window: model, host: host())
        #expect(model.lens.numberedSidebarRows.count == 6)
        #expect(model.lens.shortcutNumber(of: .timeline) == nil && model.lens.shortcutNumber(of: .agents) == nil)
        for number in 7 ... 9 {
            let id = ShellCommandRegistry.goRowID(number)
            #expect(!ShellCommandHandlers.isEnabled(id, in: context))
            let before = model.destination
            ShellCommandHandlers.perform(id, in: context)
            #expect(model.destination == before)
        }
        ShellCommandHandlers.perform("go.row6", in: context)
        #expect(model.destination == .findings(nil))
    }

    @Test("saved Findings filters take no number")
    func savedFiltersUnnumbered() {
        for lens in [LensCatalog.build, Self.learn] {
            for filter in FindingsFilter.saved + [.heldByQuietStart(repoID: "r")] {
                #expect(lens.shortcutNumber(of: .findings(filter)) == nil)
            }
            #expect(lens.numberedSidebarRows.allSatisfy { $0.parent == nil })
        }
    }

    @Test("⌘0 stays out of navigation and the registry binds ⌘1 to ⌘9 positionally")
    func registryChords() {
        for number in 1 ... 9 {
            let entry = ShellCommandRegistry.entry(ShellCommandRegistry.goRowID(number))
            #expect(entry?.chord == KeyChord(.character(Character("\(number)")), .command))
            #expect(entry?.menu == .go)
        }
        #expect(ShellCommandRegistry.all.filter { $0.menu == .go }.allSatisfy { $0.chord?.display != "⌘0" })
        #expect(ShellCommandHandlers.handler(for: "go.row0") == nil && ShellCommandHandlers.handler(for: "go.row10") == nil)
    }

    @Test("the Keyboard Shortcuts list shows the current lens's rows under the same numbers")
    func shortcutsListAgrees() throws {
        try #require(ShellText.isCompiled(table: "ShellCore"), "run through make test-shell, which compiles the catalogs")
        for (lens, drawn) in [(LensCatalog.build, Self.buildDrawn), (Self.learn, Self.learnDrawn)] {
            let rows = ShortcutSection.sections(lens: lens).flatMap(\.rows)
                .compactMap { entry in ShellCommandRegistry.goRowNumber(of: entry.id).map { (entry, $0) } }
            #expect(rows.map(\.1) == Array(1 ... drawn.count))
            for (entry, number) in rows {
                #expect(entry.chords.map(\.display) == ["⌘\(number)"])
                #expect(CommandText.title(entry, lens: lens, register: .technical) == String(localized: lens.title(of: drawn[number - 1])))
                #expect(CommandText.title(entry, lens: lens, register: .plain) == PageNames.string(of: drawn[number - 1], register: .plain, lens: lens))
            }
        }
        // Fewer visible rows: the list drops the numbers that would do nothing.
        let short = ShortcutSection.sections(lens: Self.learnShort).flatMap(\.rows).compactMap { ShellCommandRegistry.goRowNumber(of: $0.id) }
        #expect(short == Array(1 ... 6))
    }
}
