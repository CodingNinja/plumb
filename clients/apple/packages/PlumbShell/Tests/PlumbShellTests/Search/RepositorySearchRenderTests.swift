import AppKit
import PlumbDesign
@testable import PlumbShell
import SwiftUI
import Testing

/// Draws the toolbar search and the list's no-results page in light and dark to design/Renders/search/ when
/// `PLUMB_RENDER_SEARCH` is set (`1` is the repository's folder). For people to look at.
@MainActor
@Suite("Search renders")
struct RepositorySearchRenderTests {
    private static var folder: URL? {
        guard let value = ProcessInfo.processInfo.environment["PLUMB_RENDER_SEARCH"], !value.isEmpty else { return nil }
        if value != "1" { return URL(fileURLWithPath: value, isDirectory: true) }
        var url = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 8 { url.deleteLastPathComponent() }
        return url.appending(path: "design/Renders/search", directoryHint: .isDirectory)
    }

    private struct Strip: View {
        let window: WindowModel
        var body: some View {
            HStack(spacing: 12) {
                Text(verbatim: "telltale  \u{203A}  docs").font(.ds.body.weight(.semibold))
                Spacer()
                Label { Text(ShellText.find("find.repo.prompt")) } icon: { Image(systemName: "magnifyingglass") }
                    .padding(.horizontal, 10).padding(.vertical, 5)
                    .background(Capsule().fill(.quaternary))
            }
            .padding(12).frame(width: 640).background(Color(nsColor: .windowBackgroundColor))
        }
    }

    @Test func render() throws {
        guard let folder = Self.folder else { return }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let suite = UserDefaults(suiteName: UUID().uuidString) ?? .standard
        let window = WindowModel(route: WindowRoute(repo: .repo(id: "r_tell"), destination: .folder(path: "docs")), defaults: suite)
        for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            try PaletteRenderTests.png(of: Strip(window: window), appearance: appearance).write(to: folder.appending(path: "toolbar-\(mode).png"))
            let empty = SearchEmptyView(query: "calibrashun", clear: {}).frame(width: 640, height: 320).background(Color(nsColor: .windowBackgroundColor))
            try PaletteRenderTests.png(of: empty, appearance: appearance).write(to: folder.appending(path: "no-results-\(mode).png"))
        }
    }
}
