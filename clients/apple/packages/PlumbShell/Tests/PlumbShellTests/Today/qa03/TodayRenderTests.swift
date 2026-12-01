import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import SwiftUI
import Testing

/// Draws the Today screen (the briefing, the one-item stage, the ending, a state) in light and dark to PNG for review
/// (design/Renders/today/). Only when `PLUMB_RENDER_TODAY` is set (`1` means the repository's design/Renders/today):
/// the renders are for people to look at, not references.
@MainActor
@Suite("Today renders (qa-03)", .serialized)
struct TodayRenderTests {
    private static var outputFolder: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_TODAY"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 9 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders/today", directoryHint: .isDirectory)
    }

    private func write(_ view: some View, named name: String, size: CGSize, to folder: URL) throws {
        for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try TodayRenderTests.png(of: view, size: size, appearance: appearance)
            try png.write(to: folder.appending(path: "\(name)-\(mode).png"))
        }
    }

    @Test("render the briefing, the stage, the ending and a state")
    func render() async throws {
        guard let folder = Self.outputFolder else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let fixtures = try await TodayScreenFixtures.load()
        let size = CGSize(width: 900, height: 760)

        let list = fixtures.data()
        try write(BriefingScreen(data: list, now: ShellSnapshot.now), named: "briefing", size: size, to: folder)

        var expanded = list
        expanded.later.isExpanded = true
        expanded.resolved.isExpanded = true
        // The fixtures hold no Later or Resolved rows of their own: reuse the first cards' rows so the row layout is drawn.
        let rows = fixtures.model.needsYou.suffix(3).map { TodayViewDataBuilder.row($0, context: fixtures.model.viewDataContext) }
        expanded.later.rows = Array(rows)
        expanded.resolved.rows = Array(rows.prefix(2))
        try write(BriefingScreen(data: expanded, now: ShellSnapshot.now), named: "briefing-sections", size: CGSize(width: 900, height: 1900), to: folder)

        if let first = fixtures.model.handful.first {
            fixtures.model.openEntry(first.id)
            let focused = fixtures.data()
            try write(BriefingScreen(data: focused, now: ShellSnapshot.now), named: "stage", size: size, to: folder)
            fixtures.model.closeEntry()
        }

        var loading = fixtures.empty()
        loading.status = .loading
        try write(BriefingScreen(data: loading, now: ShellSnapshot.now), named: "loading", size: size, to: folder)
    }

    static func png(of view: some View, size: CGSize, appearance name: NSAppearance.Name) throws -> Data {
        let appearance = try #require(NSAppearance(named: name))
        let host = NSHostingView(rootView: view.frame(width: size.width, height: size.height).background(Color(nsColor: .windowBackgroundColor)))
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.contentView = host
        host.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.6))
        host.layoutSubtreeIfNeeded()
        let bitmap = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: bitmap)
        window.close()
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }
}
