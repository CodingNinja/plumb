import AppKit
import PlumbClient
@testable import PlumbShell
import SwiftUI
import Testing

/// Draws Settings › Repositories in light and dark to PNG for review (design/Renders/repositories-pane/), only when
/// `PLUMB_RENDER_SETTINGS` is set (`1` means the repository's design/Renders/repositories-pane, anything else names a
/// folder). The renders are for people to look at, not references to compare.
@MainActor
@Suite("Repositories settings renders")
struct RepositoriesRenderTests {
    private static var outputFolder: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_SETTINGS"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true).appending(path: "repositories-pane", directoryHint: .isDirectory) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders/repositories-pane", directoryHint: .isDirectory)
    }

    @Test func renderStates() async throws {
        guard let folder = Self.outputFolder else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)

        let selected = RepositoriesModel(service: FakeRepositoriesService(), addRepository: { _ in })
        await selected.load()
        await selected.select("r1")

        let empty = RepositoriesModel(service: FakeRepositoriesService(rows: []), addRepository: { _ in })
        await empty.load()

        let away = RepositoriesModel(service: FakeRepositoriesService(listFailure: .connectionLost), addRepository: { _ in })
        await away.load()

        let renameService = FakeRepositoriesService()
        renameService.fail("rename")
        let renameFailed = RepositoriesModel(service: renameService, addRepository: { _ in })
        await renameFailed.load()
        await renameFailed.select("r1")
        await renameFailed.rename("r1", to: "Plumb app")

        let changeService = FakeRepositoriesService()
        changeService.fail("update")
        let changeFailed = RepositoriesModel(service: changeService, addRepository: { _ in })
        await changeFailed.load()
        await changeFailed.set("index.worktrees", to: SettingData(kind: .enum, string: "all"), repoID: "r2")

        let paused = RepositoriesModel(service: FakeRepositoriesService(), addRepository: { _ in })
        await paused.load()
        await paused.select("r3")

        let cases: [(String, RepositoriesModel, CGFloat)] = [
            ("list-selected", selected, RepositoriesPane.height),
            ("list-selected-full", selected, 1180),
            ("paused", paused, RepositoriesPane.height),
            ("empty", empty, RepositoriesPane.height),
            ("service-away", away, RepositoriesPane.height),
            ("rename-failed", renameFailed, RepositoriesPane.height),
            ("change-failed", changeFailed, RepositoriesPane.height),
        ]
        for (name, model, height) in cases {
            for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                let png = try SettingsRenderTests.png(of: RepositoriesPane(model: model, height: height), appearance: appearance)
                try png.write(to: folder.appending(path: "\(name)-\(mode).png"))
            }
        }

        // The Remove… confirmation is a system alert: drawn here from the same words the pane's alert uses.
        let row = try #require(selected.row("r1"))
        for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try Self.alertPNG(
                title: String(localized: ShellText.repositories("repos.remove.title \(row.name)")),
                message: String(localized: ShellText.repositories("repos.remove.message")),
                destructive: String(localized: ShellText.repositories("repos.remove.confirm")),
                cancel: String(localized: ShellText.repositories("repos.cancel")),
                appearance: appearance
            )
            try png.write(to: folder.appending(path: "remove-confirmation-\(mode).png"))
        }
    }

    private static func alertPNG(title: String, message: String, destructive: String, cancel: String, appearance name: NSAppearance.Name) throws -> Data {
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = title
        alert.informativeText = message
        let remove = alert.addButton(withTitle: destructive)
        remove.hasDestructiveAction = true
        remove.keyEquivalent = ""
        let cancelButton = alert.addButton(withTitle: cancel)
        cancelButton.keyEquivalent = "\r"
        alert.window.appearance = NSAppearance(named: name)
        alert.layout()
        let view = try #require(alert.window.contentView)
        view.layoutSubtreeIfNeeded()
        alert.window.displayIfNeeded()
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.3))
        let bitmap = try #require(view.bitmapImageRepForCachingDisplay(in: view.bounds))
        view.cacheDisplay(in: view.bounds, to: bitmap)
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }
}
