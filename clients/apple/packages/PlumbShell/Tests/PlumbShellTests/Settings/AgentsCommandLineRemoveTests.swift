import Foundation
@testable import PlumbShell
import Testing

/// Settings > AI assistants & API > Remove (finish-plan fp-02): it takes away only the links THIS copy of Plumb put
/// in `~/.local/bin`. Every test builds its own home folder and app copies in a temp directory; the real home
/// folder, `~/.local/bin` and `/Applications/Plumb.app` are never touched.
@MainActor
@Suite struct AgentsCommandLineRemoveTests {
    /// A temp home with `.local/bin`, this copy's Helpers folder and another copy's Helpers folder, each holding
    /// executable `plumb` and `plumb-hook` files.
    @MainActor struct Sandbox {
        let root: URL
        let home: URL
        let bin: URL
        let ownHelpers: URL
        let otherApp: URL
        let otherHelpers: URL

        init() throws {
            let fm = FileManager.default
            root = fm.temporaryDirectory.appendingPathComponent("fp02-\(UUID().uuidString)")
            home = root.appendingPathComponent("home")
            bin = home.appendingPathComponent(".local/bin")
            ownHelpers = root.appendingPathComponent("DerivedData/Build/Products/Debug/Plumb.app/Contents/Helpers")
            otherApp = root.appendingPathComponent("Applications/Plumb.app")
            otherHelpers = otherApp.appendingPathComponent("Contents/Helpers")
            for dir in [bin, ownHelpers, otherHelpers] {
                try fm.createDirectory(at: dir, withIntermediateDirectories: true)
            }
            for dir in [ownHelpers, otherHelpers] {
                for name in AgentsCommandLineModel.linkNames {
                    let file = dir.appendingPathComponent(name)
                    try Data("#!/bin/sh\n".utf8).write(to: file)
                    try fm.setAttributes([.posixPermissions: 0o755], ofItemAtPath: file.path)
                }
            }
        }

        func link(_ name: String, to target: String) throws {
            try FileManager.default.createSymbolicLink(atPath: bin.appendingPathComponent(name).path,
                                                       withDestinationPath: target)
        }

        func exists(_ name: String) -> Bool {
            (try? FileManager.default.attributesOfItem(atPath: bin.appendingPathComponent(name).path)) != nil
        }

        func target(_ name: String) -> String? {
            try? FileManager.default.destinationOfSymbolicLink(atPath: bin.appendingPathComponent(name).path)
        }

        func model() -> AgentsCommandLineModel {
            AgentsCommandLineModel(home: home, helpers: ownHelpers, run: { _, _ in (0, "") })
        }

        func cleanUp() { try? FileManager.default.removeItem(at: root) }
    }

    // MARK: a1: a link into another copy of Plumb is never removed, and the message says so

    @Test func linksIntoAnotherCopyAreKeptAndNamed() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        for name in AgentsCommandLineModel.linkNames {
            try box.link(name, to: box.otherHelpers.appendingPathComponent(name).path)
        }
        let model = box.model()
        #expect(model.state == .elsewhere(box.bin.appendingPathComponent("plumb").path))

        let outcomes = model.uninstall()

        for name in AgentsCommandLineModel.linkNames {
            #expect(box.exists(name), "\(name) must survive: another copy of Plumb set it up")
            #expect(box.target(name) == box.otherHelpers.appendingPathComponent(name).path)
        }
        #expect(outcomes == AgentsCommandLineModel.linkNames.map {
            .keptOtherCopy(link: box.bin.appendingPathComponent($0).path, app: box.otherApp.path)
        })
        #expect(!model.failed)
        let message = try #require(model.message)
        #expect(message.contains("another copy of Plumb"))
        #expect(message.contains("~/.local/bin/plumb"))
        #expect(message.contains("~/.local/bin/plumb-hook"))
        #expect(message.contains(box.otherApp.path), "the message names which copy set it up")
        #expect(message.contains("press Remove there"), "the message says what to do next")
        #expect(!message.contains("Removed"))
    }

    /// The PO's case from the audit: the Debug build is running and the links point at `/Applications/Plumb.app`.
    /// The links here are made in the temp folder and are never followed, so the real app is not touched.
    @Test func debugBuildLeavesInstalledAppLinksAlone() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try box.link("plumb", to: "/Applications/Plumb.app/Contents/Helpers/plumb")
        try box.link("plumb-hook", to: "/Applications/Plumb.app/Contents/Helpers/plumb-hook")

        let outcomes = box.model().uninstall()

        #expect(box.target("plumb") == "/Applications/Plumb.app/Contents/Helpers/plumb")
        #expect(box.target("plumb-hook") == "/Applications/Plumb.app/Contents/Helpers/plumb-hook")
        #expect(outcomes.allSatisfy { if case .keptOtherCopy(_, let app) = $0 { app == "/Applications/Plumb.app" } else { false } })
    }

    @Test func ownerJudgesByResolvedTargetFolder() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        let own = box.ownHelpers
        #expect(AgentsCommandLineModel.owner(ofLinkTarget: own.appendingPathComponent("plumb").path,
                                             in: box.bin, helpers: own) == .thisCopy)
        // A target that walks out of the folder with ".." is judged by where it really lands.
        let sneaky = own.appendingPathComponent("../../../../../../../Applications/Plumb.app/Contents/Helpers/plumb").path
        #expect(AgentsCommandLineModel.owner(ofLinkTarget: sneaky, in: box.bin, helpers: own)
                == .otherCopy(app: box.otherApp.path))
        // A folder whose name merely starts with this copy's path is not this copy.
        #expect(AgentsCommandLineModel.owner(ofLinkTarget: own.path + "-old/plumb", in: box.bin, helpers: own) == .notPlumb)
        #expect(AgentsCommandLineModel.owner(ofLinkTarget: "/usr/local/bin/plumb", in: box.bin, helpers: own) == .notPlumb)
    }

    // MARK: a2: a link into THIS copy's Helpers is removed; a real file or a non-Plumb link is left alone

    @Test func linksIntoThisCopyAreRemoved() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        for name in AgentsCommandLineModel.linkNames {
            try box.link(name, to: box.ownHelpers.appendingPathComponent(name).path)
        }
        let model = box.model()
        #expect(model.state == .installed)

        let outcomes = model.uninstall()

        #expect(outcomes == [.removed(name: "plumb"), .removed(name: "plumb-hook")])
        for name in AgentsCommandLineModel.linkNames { #expect(!box.exists(name)) }
        #expect(model.state == .notInstalled)
        #expect(!model.failed)
        #expect(model.message == "Removed: plumb, plumb-hook.")
        // The files inside this copy are untouched: only the links go.
        for name in AgentsCommandLineModel.linkNames {
            #expect(FileManager.default.fileExists(atPath: box.ownHelpers.appendingPathComponent(name).path))
        }
    }

    @Test func relativeLinkIntoThisCopyIsRemoved() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        // ~/.local/bin -> ../../../DerivedData/.../Helpers/plumb, the way `ln -s` with a relative path writes it.
        try box.link("plumb", to: "../../../DerivedData/Build/Products/Debug/Plumb.app/Contents/Helpers/plumb")

        let outcomes = box.model().uninstall()

        #expect(outcomes == [.removed(name: "plumb")])
        #expect(!box.exists("plumb"))
    }

    @Test func realFileAndNonPlumbLinkAreLeftAlone() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        let realFile = box.bin.appendingPathComponent("plumb")
        try Data("my own script\n".utf8).write(to: realFile)
        let elsewhere = box.root.appendingPathComponent("tools/plumb-hook")
        try FileManager.default.createDirectory(at: elsewhere.deletingLastPathComponent(), withIntermediateDirectories: true)
        try Data("#!/bin/sh\n".utf8).write(to: elsewhere)
        try box.link("plumb-hook", to: elsewhere.path)
        let model = box.model()

        let outcomes = model.uninstall()

        #expect(outcomes == [.keptNotPlumb(link: realFile.path),
                             .keptNotPlumb(link: box.bin.appendingPathComponent("plumb-hook").path)])
        #expect(try String(contentsOf: realFile, encoding: .utf8) == "my own script\n")
        #expect(box.target("plumb-hook") == elsewhere.path)
        #expect(FileManager.default.fileExists(atPath: elsewhere.path))
        let message = try #require(model.message)
        #expect(message.contains("Left ~/.local/bin/plumb alone because Plumb didn't create it."))
        #expect(message.contains("Left ~/.local/bin/plumb-hook alone because Plumb didn't create it."))
    }

    @Test func mixedFolderRemovesOnlyThisCopysLink() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try box.link("plumb", to: box.ownHelpers.appendingPathComponent("plumb").path)
        try box.link("plumb-hook", to: box.otherHelpers.appendingPathComponent("plumb-hook").path)
        let model = box.model()

        let outcomes = model.uninstall()

        #expect(!box.exists("plumb"))
        #expect(box.target("plumb-hook") == box.otherHelpers.appendingPathComponent("plumb-hook").path)
        #expect(outcomes == [.removed(name: "plumb"),
                             .keptOtherCopy(link: box.bin.appendingPathComponent("plumb-hook").path, app: box.otherApp.path)])
        let message = try #require(model.message)
        #expect(message.hasPrefix("Removed: plumb."))
        #expect(message.contains("Left ~/.local/bin/plumb-hook alone because another copy of Plumb set it up"))
    }

    @Test func emptyFolderSaysNothingToRemove() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        let model = box.model()
        #expect(model.uninstall().isEmpty)
        #expect(model.message == "There was nothing to remove.")
        #expect(!model.failed)
    }

    @Test func removalThatFailsSaysSoInRed() throws {
        let box = try Sandbox()
        defer { box.cleanUp() }
        try box.link("plumb", to: box.ownHelpers.appendingPathComponent("plumb").path)
        // A folder the person can't change: the link can't be deleted.
        try FileManager.default.setAttributes([.posixPermissions: 0o555], ofItemAtPath: box.bin.path)
        defer { try? FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: box.bin.path) }
        let model = box.model()

        let outcomes = model.uninstall()

        #expect(outcomes == [.couldNotRemove(link: box.bin.appendingPathComponent("plumb").path)])
        #expect(box.exists("plumb"))
        #expect(model.failed)
        #expect(model.message?.contains("Couldn't remove ~/.local/bin/plumb.") == true)
    }
}
