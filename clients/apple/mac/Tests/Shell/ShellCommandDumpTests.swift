import Foundation
import PlumbShell
import Testing
@testable import Plumb

@Suite("Command dump for UI tests")
struct ShellCommandDumpTests {
    @Test func readsThePathAfterTheArgument() {
        #expect(ShellCommandDump.path(in: ["Plumb", "-PlumbDumpCommands", "/tmp/x.json"]) == "/tmp/x.json")
        #expect(ShellCommandDump.path(in: ["Plumb", "-PlumbDumpCommands"]) == nil)
        #expect(ShellCommandDump.path(in: ["Plumb"]) == nil)
    }

    @Test func dumpsEveryRegistryEntryWithItsChord() throws {
        let entries = ShellCommandDump.entries()
        #expect(entries.count == ShellCommandRegistry.all.count)
        let newTab = try #require(entries.first { $0["id"] as? String == "file.newTab" })
        let chord = try #require(newTab["chord"] as? [String: Any])
        #expect(chord["key"] as? String == "t")
        #expect(chord["modifiers"] as? [String] == ["command"])
        #expect(newTab["owner"] as? String == "m7a")
    }

    @Test func dumpsTheMenuItemsThePagesDrawAndBothRegistersTitles() throws {
        let entries = ShellCommandDump.entries()
        let markKey = try #require(entries.first { $0["id"] as? String == "view.markKey" })
        #expect(markKey["title"] as? String == "Show Mark Key")
        #expect((markKey["chord"] as? [String: Any])?["display"] as? String == "⌥⌘K")
        let cards = try #require(entries.first { $0["id"] as? String == "view.documents.cards" })
        #expect(cards["screen"] as? String == "documents")
        let copy = try #require(entries.first { $0["id"] as? String == "edit.copyForAI" })
        #expect(copy["title"] as? String == "Copy for an AI Agent")
        #expect(copy["plainTitle"] as? String == "Copy for an AI Assistant")
        #expect(entries.contains { $0["id"] as? String == "proposal.apply" && $0["menu"] as? String == "Proposal" })
    }

    @Test func writesAParseableFile() throws {
        let path = NSTemporaryDirectory() + "plumb-dump-\(UUID().uuidString).json"
        defer { try? FileManager.default.removeItem(atPath: path) }
        #expect(ShellCommandDump.writeIfRequested(arguments: ["-PlumbDumpCommands", path]))
        let object = try JSONSerialization.jsonObject(with: Data(contentsOf: URL(fileURLWithPath: path)))
        #expect((object as? [[String: Any]])?.count == ShellCommandRegistry.all.count)
    }

    @Test func writesNothingWithoutTheArgument() {
        #expect(!ShellCommandDump.writeIfRequested(arguments: ["Plumb"]))
    }
}
