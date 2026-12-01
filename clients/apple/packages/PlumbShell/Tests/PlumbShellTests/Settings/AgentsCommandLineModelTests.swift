import Foundation
@testable import PlumbShell
import Testing

/// The command-line tool's state and its two buttons (m89-12), against a temporary home and a stand-in app bundle.
@MainActor
@Suite("Agents command line tool")
struct AgentsCommandLineModelTests {
    /// A fake home and a fake `Plumb.app/Contents/Helpers`, removed with the folder.
    private struct Sandbox {
        let root: URL
        let home: URL
        let helpers: URL
        var bin: URL { home.appendingPathComponent(".local/bin") }

        init(withTools: Bool = true) throws {
            let fm = FileManager.default
            root = fm.temporaryDirectory.appendingPathComponent("cli-\(UUID().uuidString)")
            home = root.appendingPathComponent("home")
            helpers = root.appendingPathComponent("Plumb.app/Contents/Helpers")
            try fm.createDirectory(at: home, withIntermediateDirectories: true)
            try fm.createDirectory(at: helpers, withIntermediateDirectories: true)
            if withTools {
                for name in ["plumb", "plumb-hook"] {
                    let file = helpers.appendingPathComponent(name)
                    try "#!/bin/sh\n".write(to: file, atomically: true, encoding: .utf8)
                    try fm.setAttributes([.posixPermissions: 0o755], ofItemAtPath: file.path)
                }
            }
        }

        func link(_ name: String, to target: String) throws {
            try FileManager.default.createDirectory(at: bin, withIntermediateDirectories: true)
            try FileManager.default.createSymbolicLink(atPath: bin.appendingPathComponent(name).path, withDestinationPath: target)
        }

        func cleanUp() { try? FileManager.default.removeItem(at: root) }
    }

    private func model(_ box: Sandbox, status: Int32 = 0, output: String = "linked",
                       onRun: @escaping @Sendable (URL, [String]) -> Void = { _, _ in }) -> AgentsCommandLineModel {
        AgentsCommandLineModel(home: box.home, helpers: box.helpers, run: { exe, args in
            onRun(exe, args)
            return (status, output)
        })
    }

    @Test func aBuildWithoutTheToolSaysSoInsteadOfOfferingToInstall() throws {
        let box = try Sandbox(withTools: false)
        defer { box.cleanUp() }
        #expect(model(box).state == .toolMissing)
    }

    @Test func nothingLinkedYetMeansNotInstalled() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        #expect(model(box).state == .notInstalled)
    }

    @Test func linksToThisCopyMeanInstalled() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        for name in ["plumb", "plumb-hook"] { try box.link(name, to: box.helpers.appendingPathComponent(name).path) }
        #expect(model(box).state == .installed)
    }

    @Test func oneMissingLinkIsStillNotInstalled() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try box.link("plumb", to: box.helpers.appendingPathComponent("plumb").path)
        #expect(model(box).state == .notInstalled)
    }

    @Test func aLinkToAnotherCopyIsReportedWithItsPath() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try box.link("plumb", to: "/Applications/Old.app/Contents/Helpers/plumb")
        #expect(model(box).state == .elsewhere(box.bin.appendingPathComponent("plumb").path))
    }

    @Test func aRealFileInTheWayIsReportedNotOverwritten() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try FileManager.default.createDirectory(at: box.bin, withIntermediateDirectories: true)
        let file = box.bin.appendingPathComponent("plumb")
        try "mine".write(to: file, atomically: true, encoding: .utf8)
        #expect(model(box).state == .elsewhere(file.path))
        #expect(try String(contentsOf: file, encoding: .utf8) == "mine")
    }

    @Test func installRunsTheToolsInstallCommandAndShowsWhatItSaid() async throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        let seen = Locked<[(String, [String])]>([])
        let m = model(box, output: "  Linked plumb.\n") { exe, args in seen.append((exe.lastPathComponent, args)) }
        await m.install()
        #expect(seen.value.count == 1)
        #expect(seen.value.first?.0 == "plumb")
        #expect(seen.value.first?.1 == ["install"])
        #expect(m.message == "Linked plumb.")
        #expect(!m.failed)
        #expect(!m.isWorking)
    }

    @Test func aFailedInstallSaysSoAndKeepsTheToolsWords() async throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        let m = model(box, status: 1, output: "permission denied")
        await m.install()
        #expect(m.failed)
        #expect(m.message == "permission denied")
        #expect(m.state == .notInstalled)
    }

    @Test func uninstallRemovesOnlyLinksIntoAPlumbApp() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try box.link("plumb", to: box.helpers.appendingPathComponent("plumb").path)
        try box.link("plumb-hook", to: "/usr/local/bin/someone-elses-hook")
        let m = model(box)
        m.uninstall()
        let fm = FileManager.default
        #expect(!fm.fileExists(atPath: box.bin.appendingPathComponent("plumb").path))
        #expect((try? fm.destinationOfSymbolicLink(atPath: box.bin.appendingPathComponent("plumb-hook").path)) != nil)
        #expect(!m.failed)
        #expect(m.message?.contains("plumb-hook") == true, "the message names the link it left alone")
    }

    @Test func uninstallWithNothingLinkedSaysThereWasNothingToRemove() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        let m = model(box)
        m.uninstall()
        #expect(m.message?.isEmpty == false)
        #expect(m.state == .notInstalled)
    }

    @Test func theConnectionSnippetsPointAtTheLinkedTool() {
        #expect(AgentSnippets.claudeCode.contains("~/.local/bin/plumb mcp"))
        #expect(AgentSnippets.codex.contains("~/.local/bin/plumb mcp"))
        #expect(AgentSnippets.cursor(home: "/Users/x").contains("/Users/x/.local/bin/plumb"))
    }
}

/// A tiny lock-protected box so a `@Sendable` stand-in can report what it was called with.
private final class Locked<T>: @unchecked Sendable {
    private let lock = NSLock()
    private var stored: T
    init(_ value: T) { stored = value }
    var value: T { lock.lock(); defer { lock.unlock() }; return stored }
    func append<E>(_ element: E) where T == [E] { lock.lock(); stored.append(element); lock.unlock() }
}
