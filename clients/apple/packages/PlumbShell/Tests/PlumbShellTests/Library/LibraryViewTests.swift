import AppKit
import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import SwiftUI
import Testing

private typealias F = LibraryFixtures

/// The two screens build and lay out in every state (no crash, no empty hosting view); behaviour is in the model tests.
@MainActor
@Suite("Library views")
struct LibraryViewTests {
    private func render(_ view: some View) -> NSSize {
        let host = NSHostingView(rootView: view.frame(width: 900, height: 500))
        host.frame = NSRect(x: 0, y: 0, width: 900, height: 500)
        host.layoutSubtreeIfNeeded()
        return host.fittingSize
    }

    @Test("Documents: loading, empty, failed, a table without and with engine columns")
    func documents() async {
        let backend = LibraryTestBackend(documents: F.documents([F.row("a.md"), F.row("b.md")]))
        let loading = DocumentsModel(scope: F.scope, backend: backend)
        #expect(render(DocumentsDestination(model: loading, repoName: "telltale", documentOpening: nil)).width > 0)

        let empty = DocumentsModel(scope: F.scope, backend: LibraryTestBackend())
        empty.start()
        #expect(await eventually { empty.phase == .ready })
        #expect(render(DocumentsDestination(model: empty, repoName: nil, documentOpening: nil)).width > 0)
        empty.stop()

        // The failed state itself (how a model gets there is covered by the model tests).
        let failed = DocumentsModel(scope: F.scope, backend: backend)
        failed.phase = .failed(.connectionLost)
        #expect(render(DocumentsDestination(model: failed, repoName: "telltale", documentOpening: nil)).width > 0)

        let ready = DocumentsModel(scope: F.scope, backend: backend)
        ready.start()
        #expect(await eventually { ready.rows.count == 2 })
        #expect(render(DocumentsDestination(model: ready, repoName: "telltale", documentOpening: nil)).width > 0)
        var computed = F.row("c.md")
        computed.authority = AuthorityLabel(rawValue: "current")
        ready.apply(.documentListedV1(computed))
        #expect(ready.hasEngineColumns)
        #expect(render(DocumentsDestination(model: ready, repoName: "telltale", documentOpening: nil)).width > 0)
        ready.stop()
    }

    @Test("Timeline: empty, failed and a list with a commit, a working tree and an unknown kind")
    func timeline() async {
        let day = F.day
        let entries = [
            F.entry("wt", kind: "working_tree", at: day, docs: [F.change("TRIM.md")]),
            F.entry("c1", at: day.addingTimeInterval(-60), docs: [F.change("a.md", .added), F.change("b.md", .renamed)]),
            F.entry("s1", kind: "agent_session", at: day.addingTimeInterval(-3600)),
        ]
        let list = TimelineModel(scope: F.scope, backend: LibraryTestBackend(timeline: F.timeline(entries, next: "p2")))
        list.start()
        #expect(await eventually { list.phase == .ready })
        #expect(render(TimelineDestination(model: list, documentOpening: nil, now: day)).width > 0)
        list.stop()

        let empty = TimelineModel(scope: F.scope, backend: LibraryTestBackend())
        empty.start()
        #expect(await eventually { empty.phase == .ready })
        #expect(render(TimelineDestination(model: empty, documentOpening: nil, now: day)).width > 0)
        empty.stop()

        let failed = TimelineModel(scope: F.scope, backend: LibraryTestBackend())
        failed.phase = .failed(.connectionLost)
        #expect(render(TimelineDestination(model: failed, documentOpening: nil, now: day)).width > 0)
    }
}
