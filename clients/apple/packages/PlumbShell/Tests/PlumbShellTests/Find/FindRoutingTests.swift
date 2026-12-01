import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import Testing

// b2-34: Edit > Find routes to whatever is on screen.

@MainActor
@Suite("Find routing")
struct FindRoutingTests {
    final class Fake: FindCommandTarget {
        var canFind = true, canStepMatches = false, canUseSelectionForFind = false
        var calls: [String] = []
        func showFind() { calls.append("find") }
        func findNext() { calls.append("next") }
        func findPrevious() { calls.append("previous") }
        func useSelectionForFind() { calls.append("selection") }
    }

    @Test("with nothing searchable on screen every Find command is disabled and does nothing")
    func nothing() {
        for command in FindCommand.allCases {
            #expect(!command.isEnabled(for: nil))
            command.perform(on: nil)
        }
    }

    @Test("a list's field takes Find and leaves the stepping commands disabled")
    func list() {
        var focused = 0
        let target = ListFindTarget { focused += 1 }
        #expect(FindCommand.find.isEnabled(for: target))
        #expect(!FindCommand.findNext.isEnabled(for: target) && !FindCommand.findPrevious.isEnabled(for: target))
        #expect(!FindCommand.useSelectionForFind.isEnabled(for: target))
        FindCommand.find.perform(on: target)
        FindCommand.findNext.perform(on: target)
        #expect(focused == 1)
    }

    @Test("a reader steps through matches and takes the selection; a disabled command is not sent")
    func reader() {
        let target = Fake()
        target.canStepMatches = true
        for command in FindCommand.allCases { command.perform(on: target) }
        #expect(target.calls == ["find", "next", "previous"])
        target.canUseSelectionForFind = true
        FindCommand.useSelectionForFind.perform(on: target)
        #expect(target.calls.last == "selection")
    }

    @Test("the menu's handlers route through the command context")
    func handlers() {
        let host = CommandHost(openWindow: { _ in }, openTab: { _ in }, showKeyboardShortcuts: {})
        let none = CommandContext(host: host)
        let reader = Fake()
        reader.canStepMatches = true
        let context = CommandContext(find: reader, host: host)
        for id in ["edit.find", "edit.findNext", "edit.findPrevious", "edit.useSelectionForFind"] {
            #expect(ShellCommandHandlers.handler(for: id) != nil)
            #expect(!ShellCommandHandlers.isEnabled(id, in: none))
        }
        ShellCommandHandlers.perform("edit.find", in: context)
        ShellCommandHandlers.perform("edit.findNext", in: context)
        ShellCommandHandlers.perform("edit.findPrevious", in: context)
        #expect(!ShellCommandHandlers.isEnabled("edit.useSelectionForFind", in: context))
        #expect(reader.calls == ["find", "next", "previous"])
        #expect(ShellCommandRegistry.entry("edit.find")?.chord?.display == "⌘F")
        #expect(ShellCommandRegistry.entry("edit.findNext")?.chord?.display == "⌘G")
        #expect(ShellCommandRegistry.entry("edit.findPrevious")?.chord?.display == "⇧⌘G")
    }
}

