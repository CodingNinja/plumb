import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import SwiftUI
import Testing

/// Draws the Timeline, light and dark, to design/Renders/timeline/. Only with PLUMB_RENDER_TIMELINE=1.
@MainActor
@Suite("Timeline renders (qa-04)")
struct TimelineRenderTests {
    @Test("render the timeline")
    func render() async throws {
        guard ProcessInfo.processInfo.environment["PLUMB_RENDER_TIMELINE"] == "1" else { return }
        var folder = URL(fileURLWithPath: #filePath)
        for _ in 0 ..< 9 { folder.deleteLastPathComponent() }
        folder = folder.appending(path: "design/Renders/timeline", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)

        let now = Date(timeIntervalSince1970: 1_800_000_000)
        let entries = [
            LibraryFixtures.entry("wt", kind: "working_tree", at: now, docs: [LibraryFixtures.change("docs/TRIM.md")]),
            LibraryFixtures.entry("c3", at: now.addingTimeInterval(-3600), subject: "Rewrite the trim specification", docs: [LibraryFixtures.change("docs/specs/TRIM_CONTROL.md"), LibraryFixtures.change("README.md", .added)]),
            LibraryFixtures.entry("c2", at: now.addingTimeInterval(-7200), subject: "Tidy the build (no documents)"),
            LibraryFixtures.entry("m1", kind: "branch_merged", at: now.addingTimeInterval(-90000)),
            LibraryFixtures.entry("c1", at: now.addingTimeInterval(-100_000), subject: "Remove the old notes", docs: [LibraryFixtures.change("notes/old.md", .deleted)]),
        ]
        let backend = LibraryTestBackend(timeline: LibraryFixtures.timeline(entries))
        let model = TimelineModel(scope: LibraryFixtures.scope, backend: backend)
        model.start()
        #expect(await eventually { model.phase == .ready })
        let view = TimelineDestination(model: model, documentOpening: nil, now: now)
        for (mode, appearance) in [("light", NSAppearance.Name.aqua), ("dark", .darkAqua)] {
            let png = try DocumentsRenderTests.png(of: view, size: CGSize(width: 900, height: 520), appearance: appearance)
            try png.write(to: folder.appending(path: "timeline-\(mode).png"))
        }
        model.stop()
    }
}
