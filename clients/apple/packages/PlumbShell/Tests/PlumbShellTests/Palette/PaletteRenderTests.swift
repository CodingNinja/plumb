import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import SwiftUI
import Testing

/// Draws the palette in light and dark to PNG for review (design/Renders/palette/): the empty field with recent items,
/// results across every section, a text search with section hits, no results, and the notices. Only when
/// `PLUMB_RENDER_PALETTE` is set (`1` is the repository's design/Renders/palette); the renders are for people to look at.
@MainActor
@Suite("Palette renders")
struct PaletteRenderTests {
    private static var outputFolder: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_PALETTE"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders/palette", directoryHint: .isDirectory)
    }

    private struct RenderScene: Sendable {
        var name: String
        var query: String
        var offline = false
        var indexing = false
        var recents = false
        var checkoutOnly = false
    }

    private nonisolated static let scenes: [RenderScene] = [
        RenderScene(name: "recent", query: "", recents: true),
        RenderScene(name: "empty", query: ""),
        RenderScene(name: "results", query: "trim"),
        RenderScene(name: "text-search", query: "calibration persisted", indexing: true),
        RenderScene(name: "commands", query: ">"),
        RenderScene(name: "no-results", query: "zzzzzz"),
        RenderScene(name: "offline", query: "trim", offline: true, checkoutOnly: true),
    ]

    @Test(arguments: scenes.map(\.name))
    func render(name: String) async throws {
        guard let folder = Self.outputFolder, let scene = Self.scenes.first(where: { $0.name == name }) else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let model = try await Self.model(scene)
        for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try Self.png(of: Backdrop(model: model), appearance: appearance)
            try png.write(to: folder.appending(path: "\(name)-\(mode).png"))
        }
    }

    private static func model(_ scene: RenderScene) async throws -> PaletteModel {
        var source = StubPaletteSource()
        source.hits = { query in
            guard query.contains("trim") || query.contains("calibration") else { return [] }
            return [
                PaletteFixtures.hit(.section, doc: "d_cal", path: "docs/engine/TRIM_CAL.md", title: "Trim calibration", heading: "2. Persistence", anchor: "persistence", snippet: "…the calibration offset is persisted to NVRAM on shutdown, so it survives a power cycle…", terms: ["calibration", "persisted"]),
                PaletteFixtures.hit(.section, doc: "d_ctl", path: "docs/engine/TRIM_CONTROL.md", title: "Trim control", heading: "4. Open questions", anchor: "open", snippet: "…calibration is not yet persisted; see D-17…", terms: ["calibration", "persisted"]),
                PaletteFixtures.hit(.section, doc: "d_trim", path: "docs/engine/TRIM_CONTROL.md", title: "Trim control", heading: "Trim limits", anchor: "limits", snippet: "The controller limits the trim rate to 4 % per second.", terms: ["trim"]),
            ]
        }
        let suite = UUID().uuidString
        let defaults = UserDefaults(suiteName: suite) ?? .standard
        let model = PaletteModel(
            source: source,
            context: {
                PaletteContext(repoID: "r_tell", scope: PaletteFixtures.scope, repoRoot: "/repo", title: "telltale · main", textSearchMatchesScope: !scene.checkoutOnly)
            },
            commands: { PaletteFixtures.commands },
            isOffline: { scene.offline },
            isIndexing: { scene.indexing },
            defaults: defaults
        )
        model.open()
        if scene.recents {
            for item in [PaletteFixtures.commands[0], PaletteItem(id: "doc:d_ctl", kind: .document, title: "Trim control", detail: "docs/engine/TRIM_CONTROL.md", target: .document(docUID: "d_ctl", path: "docs/engine/TRIM_CONTROL.md", anchor: nil))]
                + PaletteFixtures.catalog.systems.prefix(1).map({ PaletteItem(id: "system:\($0.key)", kind: .system, title: $0.title, detail: "Implemented", target: .system(key: $0.key)) }) {
                model.recordRecent(item)
            }
            model.open()
        }
        for _ in 0 ..< 300 where model.isCatalogLoading { try await Task.sleep(for: .milliseconds(10)) }
        model.query = scene.query
        for _ in 0 ..< 300 where model.isSearching || (!scene.query.isEmpty && model.settledCount == nil) { try await Task.sleep(for: .milliseconds(10)) }
        return model
    }

    /// A window-like backdrop, so the glass has something behind it.
    private struct Backdrop: View {
        let model: PaletteModel

        var body: some View {
            ZStack(alignment: .top) {
                Color.ds.bgContent
                VStack(alignment: .leading, spacing: 10) {
                    ForEach(0 ..< 14, id: \.self) { row in
                        RoundedRectangle(cornerRadius: 4).fill(Color.ds.separator).frame(width: CGFloat(300 + (row * 37) % 380), height: 10)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(40)
                // Liquid Glass does not draw into an offscreen bitmap, so the renders show the panel as Reduce Transparency
                // draws it (a solid raised surface with a border and shadow): the real window shows glass.
                PalettePanel(model: model).padding(.top, 60)
                    .environment(\.dsOverrides, DSAppearanceOverrides(reduceTransparency: true))
            }
            .frame(width: 800, height: 560)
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
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.4))
        let bitmap = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
        host.cacheDisplay(in: host.bounds, to: bitmap)
        window.close()
        return try #require(bitmap.representation(using: .png, properties: [:]))
    }
}
