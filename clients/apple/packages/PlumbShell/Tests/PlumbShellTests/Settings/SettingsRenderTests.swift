import AppKit
import PlumbClient
@testable import PlumbShell
import SwiftUI
import Testing

/// Draws every Settings pane in light and dark to PNG for review (design/Renders/settings/). Only when
/// `PLUMB_RENDER_SETTINGS` names the folder to write to (`1` means the repository's design/Renders/settings): the
/// renders are for people to look at, not references to compare. A pane is drawn the way the window shows it, at its
/// fixed width and the height its content needs.
@MainActor
@Suite("Settings renders")
struct SettingsRenderTests {
    private static var outputFolder: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_SETTINGS"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders/settings", directoryHint: .isDirectory)
    }

    @Test(arguments: SettingsPane.allCases.filter { $0 != .checks })
    func renderPane(pane: SettingsPane) throws {
        guard let folder = Self.outputFolder else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        for (name, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try Self.png(of: SettingsPaneView(pane: pane), appearance: appearance)
            try png.write(to: folder.appending(path: "\(pane.rawValue)-\(name).png"))
        }
    }

    /// The Checks pane with Plumb's real catalogue, with a second made-up pack (so the layout is seen with more than
    /// one) and in its failed state.
    @Test func renderChecks() async throws {
        guard let folder = Self.outputFolder else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let real = try ChecksFixtures.catalogue()
        var many = real
        many.packs.append(ChecksFixtures.pack(id: "render-sample", title: "Sample pack (render only)", summary: "Shows the list with a second pack.", rules: Array(real.packs[0].rules.prefix(2))))
        let sentMany = many
        let firstQuiet = (ChecksGroup.groups(of: real.packs[0]).first?.rules ?? []).prefix(2).map(\.ruleID)
        let store = OffStore(off: Array(firstQuiet))
        let locked = OffStore(off: [], locked: true)
        let oldDaemon = ShellError(rpc: RPCError(code: -32601, message: "method not found"))
        let cases: [(String, ChecksCatalogueModel)] = [
            ("checks-loaded", ChecksCatalogueModel(load: { real }, readSettings: { store.read() }, writeSettings: { try store.write($0, revision: $1) })),
            ("checks-locked", ChecksCatalogueModel(load: { real }, readSettings: { locked.read() }, writeSettings: { try locked.write($0, revision: $1) })),
            ("checks-switches-need-restart", ChecksCatalogueModel(load: { real })),
            ("checks-two-packs", ChecksCatalogueModel(load: { sentMany })),
            ("checks-failed", ChecksCatalogueModel(load: { throw ShellError.connectionLost })),
            ("checks-needs-restart", ChecksCatalogueModel(load: { throw oldDaemon })),
        ]
        for (name, model) in cases {
            model.reload()
            for _ in 0 ..< 200 where model.phase == .loading || model.switches == .reading { await Task.yield() }
            for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
                let png = try Self.png(of: ChecksPane(model: model), appearance: appearance)
                try png.write(to: folder.appending(path: "\(name)-\(mode).png"))
            }
        }
    }

    static func png(of view: some View, appearance name: NSAppearance.Name) throws -> Data {
        let appearance = try #require(NSAppearance(named: name))
        let host = NSHostingView(rootView: view)
        host.appearance = appearance
        let size = host.fittingSize
        host.frame = CGRect(origin: .zero, size: size)
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.3))
        let bitmap = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: bitmap)
        window.close()
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }
}
