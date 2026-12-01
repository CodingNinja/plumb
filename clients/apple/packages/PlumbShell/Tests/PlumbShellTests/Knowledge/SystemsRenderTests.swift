import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import SwiftUI
import Testing

/// b2-24 renders for review (quality bar 8): the Systems list (List and Coverage) and two System pages (Engine Trim
/// with every section, Trim calibration sparse) in light and dark, written as PNGs to design/Renders/systems/ (git
/// ignored). The data is the demo daemon's own answers, dumped by `PLUMB_DUMP_SYSTEMS=design/Renders/systems go test
/// -run TestDumpDemoSystems ./internal/demo/reader/`. Runs only with PLUMB_RENDER_SYSTEMS=1.
@MainActor
@Suite("Systems: renders")
struct SystemsRenderTests {
    private static var dir: URL {
        URL(fileURLWithPath: #filePath).deletingLastPathComponent().appending(path: "../../../../../../../design/Renders/systems").standardizedFileURL
    }

    private func load<T: Decodable>(_ name: String, as _: T.Type) throws -> T {
        try PlumbCoding.makeDecoder().decode(T.self, from: Data(contentsOf: Self.dir.appending(path: name)))
    }

    @Test("render the Systems list and two pages")
    func render() async throws {
        guard ProcessInfo.processInfo.environment["PLUMB_RENDER_SYSTEMS"] == "1" else { return }
        let list = try load("systems.json", as: SystemsListResult.self)
        let pages = try ["engine-trim", "trim-calibration"].reduce(into: [String: SystemsGetResult]()) {
            $0[$1] = try load("\($1).json", as: SystemsGetResult.self)
        }
        let rows = list.systems
        let model = KnowledgeListModel<SystemRow>(repoID: "r", backend: LibraryTestBackend()) { _ in ListPage(rows: rows, next: nil) }
        model.start()
        for _ in 0 ..< 200 where model.phase != .ready { try await Task.sleep(for: .milliseconds(10)) }
        let detail = KnowledgeDetailModel<SystemsGetResult> { key in
            guard let page = pages[key] else { throw CancellationError() }
            return page
        }
        let trim = try #require(model.entries.first { $0.row.key == "engine-trim" })
        let calibration = try #require(model.entries.first { $0.row.key == "trim-calibration" })
        let opening = DocumentOpening { _ in }
        let editor = EditorOpening { _ in }

        for (name, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            await snap("systems-list.\(name)", appearance, CGSize(width: 1280, height: 640)) {
                SystemsScreen(model: model, detail: detail, repoID: "r", documentOpening: opening, editorOpening: editor, selection: trim.id)
            }
            await detail.show(trim.row.key)
            await snap("system-page-engine-trim.\(name)", appearance, CGSize(width: 980, height: 1180)) {
                SystemPage(row: trim.row, model: detail, reloads: 0, repoID: "r", documentOpening: opening, editorOpening: editor)
            }
            await snap("system-page-engine-trim-narrow.\(name)", appearance, CGSize(width: 560, height: 1700)) {
                SystemPage(row: trim.row, model: detail, reloads: 0, repoID: "r", documentOpening: opening, editorOpening: editor)
            }
            await detail.show(calibration.row.key)
            await snap("system-page-trim-calibration.\(name)", appearance, CGSize(width: 980, height: 560)) {
                SystemPage(row: calibration.row, model: detail, reloads: 0, repoID: "r", documentOpening: opening, editorOpening: editor)
            }
        }
        model.stop()
    }

    private func snap(_ name: String, _ appearanceName: NSAppearance.Name, _ size: CGSize, @ViewBuilder _ content: () -> some View) async {
        let appearance = NSAppearance(named: appearanceName)
        let host = NSHostingView(rootView: content().frame(width: size.width, height: size.height).environment(\.locale, Locale(identifier: "en_US")))
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.titled], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        host.appearance = appearance
        host.frame = CGRect(origin: .zero, size: size)
        window.contentView = host
        window.orderFrontRegardless()
        for _ in 0 ..< 20 {
            try? await Task.sleep(for: .milliseconds(25))
            host.layoutSubtreeIfNeeded()
            host.displayIfNeeded()
        }
        defer { window.close() }
        guard let rep = host.bitmapImageRepForCachingDisplay(in: host.bounds) else { return }
        host.cacheDisplay(in: host.bounds, to: rep)
        guard let png = rep.representation(using: .png, properties: [:]) else { return }
        try? FileManager.default.createDirectory(at: Self.dir, withIntermediateDirectories: true)
        try? png.write(to: Self.dir.appending(path: "\(name).png"))
    }
}
