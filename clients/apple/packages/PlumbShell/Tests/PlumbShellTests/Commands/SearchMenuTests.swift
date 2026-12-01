import Foundation
import PlumbDesign
@testable import PlumbShell
import Testing

// qa-15: Edit > Search Repository… (⇧⌘F) and Edit > Find > Focus Search Field (⌥⌘F), the menu side of qa-10.

@MainActor
@Suite("Search menu items")
struct SearchMenuTests {
    private func window() -> WindowModel {
        let suite = UserDefaults(suiteName: UUID().uuidString) ?? .standard
        return WindowModel(route: WindowRoute(repo: .repo(id: "r_tell"), destination: .timeline), defaults: suite)
    }

    private let host = CommandHost(openWindow: { _ in }, openTab: { _ in }, showKeyboardShortcuts: {})

    private final class ReaderFind: FindCommandTarget {
        var canFind: Bool { true }
        var canStepMatches: Bool { true }
        var canUseSelectionForFind: Bool { false }
        var shown = 0
        func showFind() { shown += 1 }
        func findNext() {}
        func findPrevious() {}
        func useSelectionForFind() {}
    }

    @Test("both items are live, with the Mac's keys, and no other command uses those keys")
    func registered() {
        let search = ShellCommandRegistry.entry("edit.searchRepository")
        let focus = ShellCommandRegistry.entry("edit.focusSearchField")
        #expect(search?.owner == .m7a && search?.chord?.display == "⇧⌘F" && search?.menu == .edit)
        #expect(focus?.owner == .m7a && focus?.chord?.display == "⌥⌘F" && focus?.menu == .edit)
        for chord in [search?.chord, focus?.chord].compactMap({ $0 }) {
            #expect(ShellCommandRegistry.all.filter { $0.chords.contains(chord) }.count == 1, "\(chord.display)")
        }
        #expect(ShellCommandHandlers.handler(for: "edit.searchRepository") != nil)
        #expect(ShellCommandHandlers.handler(for: "edit.focusSearchField") != nil)
    }

    @Test("Search Repository opens the palette empty, and leaves it open if it is already open")
    func searchRepository() {
        let w = window()
        let context = CommandContext(window: w, host: host)
        #expect(ShellCommandHandlers.isEnabled("edit.searchRepository", in: context))
        ShellCommandHandlers.perform("edit.searchRepository", in: context)
        #expect(w.isPaletteVisible)
        #expect(RepositorySearch.takeSeed(for: w) == nil)
        ShellCommandHandlers.perform("edit.searchRepository", in: context)
        #expect(w.isPaletteVisible)
        #expect(!ShellCommandHandlers.isEnabled("edit.searchRepository", in: CommandContext(host: host)))
    }

    @Test("Focus Search Field reaches a toolbar field only, never a reader's find bar")
    func focusSearchField() {
        var focused = 0
        let field = ListFindTarget { focused += 1 }
        let context = CommandContext(find: field, host: host)
        #expect(ShellCommandHandlers.isEnabled("edit.focusSearchField", in: context))
        ShellCommandHandlers.perform("edit.focusSearchField", in: context)
        #expect(focused == 1)

        let reader = ReaderFind()
        let readerContext = CommandContext(find: reader, host: host)
        #expect(!ShellCommandHandlers.isEnabled("edit.focusSearchField", in: readerContext))
        ShellCommandHandlers.perform("edit.focusSearchField", in: readerContext)
        #expect(reader.shown == 0)
        #expect(!ShellCommandHandlers.isEnabled("edit.focusSearchField", in: CommandContext(host: host)))
    }
}
