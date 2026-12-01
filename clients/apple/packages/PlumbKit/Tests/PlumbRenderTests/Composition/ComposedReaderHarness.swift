import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// A diagram cache that answers every key with one vector drawing, so a composed reader never waits for WebKit and
/// every run draws the same well.
struct FixedDiagramCache: DiagramCache {
    let pdf: Data

    func data(forKey _: String) async -> Data? { pdf }
    func store(_: Data, forKey _: String) async {}
    func size(forKey _: String) -> CGSize? { nil }
    func storeSize(_: CGSize, forKey _: String) async {}
}

/// A reader session over fixtures-demo built with the standard composition (`ReaderComposition`) and the screen that
/// shows it.
@MainActor
struct ComposedReaderHarness {
    let backend: FixtureReaderBackend
    let session: ReaderSession
    let composition: ReaderComposition
    let clock: FakeReaderClock

    init(aiAvailable: Bool = true, context: RenderContext = .standard) throws {
        let backend = try FixtureReaderBackend()
        let clock = FakeReaderClock(DSSnapshotEnvironment.now)
        let diagrams = MermaidRenderer(cache: FixedDiagramCache(pdf: DiagramFixtures.vectorPDF(size: CGSize(width: 360, height: 120))))
        let composition = ReaderComposition(mermaid: diagrams)
        self.backend = backend
        self.clock = clock
        self.composition = composition
        session = ReaderSession(
            backend: backend,
            renderer: RenderService(),
            extensions: composition.extensions,
            positions: MemoryReadingPositionStore(),
            clock: clock,
            context: context,
            aiAvailable: aiAvailable
        )
    }

    func open(_ docUID: String) async {
        await backend.setAutoSnapshot(false)
        await session.open(scope: DemoDocs.scope, docUID: docUID)
        await session.settled()
    }

    func screen(actions: ReaderScreenActions = .none) -> ReaderScreen {
        ReaderScreen(session: session, composition: composition, actions: actions, clock: clock)
    }
}

/// Snapshots a screen in the four modes at the size given, after the reader text is installed and every Mermaid
/// well has its picture. `prepare` runs on each mode's reader before the picture (an unfolded card, for example).
@MainActor
func assertComposedSnapshot(
    _ screen: some View,
    named name: String,
    size: CGSize,
    prepare: @MainActor (ReaderTextView) -> Void = { _ in },
    fileID: StaticString = #fileID,
    filePath: StaticString = #filePath,
    testName: String = #function,
    line: UInt = #line,
    column: UInt = #column
) async {
    var hosted: [DSSnapshotMode: NSHostingView<AnyView>] = [:]
    for mode in DSSnapshotMode.allCases {
        let view = NSHostingView(rootView: AnyView(screen.snapshotEnvironment(mode)))
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = mode.appearance
        window.colorSpace = .sRGB
        view.frame = CGRect(origin: .zero, size: size)
        window.contentView = view
        view.layoutSubtreeIfNeeded()
        let installed = await waitUntil("text installed", timeout: .seconds(30)) {
            view.layoutSubtreeIfNeeded()
            return TextKitHarness.descendants(of: view, as: ReaderTextView.self).first.map { $0.installedBlocks > 0 } ?? false
        }
        if !installed {
            Issue.record("the reader text never installed for \(name) in \(mode.rawValue)")
        }
        if let reader = TextKitHarness.descendants(of: view, as: ReaderTextView.self).first {
            prepare(reader)
        }
        let drawn = await waitUntil("diagrams drawn", timeout: .seconds(30)) {
            view.layoutSubtreeIfNeeded()
            return TextKitHarness.descendants(of: view, as: MermaidWellView.self).allSatisfy { $0.state != .rendering }
        }
        if !drawn {
            Issue.record("a diagram never drew for \(name) in \(mode.rawValue)")
        }
        view.layoutSubtreeIfNeeded()
        window.contentView = nil
        window.close()
        hosted[mode] = view
    }
    assertDSSnapshot(
        of: { mode in hosted[mode] ?? NSView() },
        named: name, size: size, fileID: fileID, filePath: filePath, testName: testName, line: line, column: column
    )
}
