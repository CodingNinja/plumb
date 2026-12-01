import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// The whole reader as the app composes it (`ReaderComposition`: every provider and decoration), on the fixtures-demo
/// "Reader elements" document, which has every block kind and inline style: header, text, gutter, code cards, tables,
/// math, diagrams, callouts. Each picture is taken in the four appearance modes at the two window widths of the
/// acceptance check (1440 and 960).
@MainActor
@Suite("Composed reader snapshots", .serialized)
struct ComposedReaderSnapshotTests {
    nonisolated static let widths: [CGFloat] = [1440, 960]
    /// A screen of text; the tall page below shows the whole document.
    static func screen(_ width: CGFloat) -> CGSize { CGSize(width: width, height: 900) }
    static func tall(_ width: CGFloat) -> CGSize { CGSize(width: width, height: 3600) }

    @Test(arguments: widths)
    func everyBlockKindAndInlineStyle(_ width: CGFloat) async throws {
        let harness = try ComposedReaderHarness()
        await harness.open(DemoDocs.readerElements)
        #expect(harness.session.state == .loaded)
        await assertComposedSnapshot(harness.screen(), named: "elements-\(Int(width))", size: Self.tall(width))
    }

    /// A text view the way the app composes it, over the gutter fixture page (every marker state, one paragraph each).
    static func reader(
        _ fixture: GutterFixture,
        size: CGSize,
        mode: DSSnapshotMode,
        lens: Bool,
        prepare: (ReaderTextView) -> Void = { _ in }
    ) -> NSView {
        let composition = ReaderComposition()
        let reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: composition.extensions)
        let overrides = mode.overrides
        reader.dsAppearance = DSAppearance(
            reduceMotion: overrides.reduceMotion ?? false,
            reduceTransparency: overrides.reduceTransparency ?? false,
            increaseContrast: overrides.increaseContrast ?? false,
            differentiateWithoutColor: overrides.differentiateWithoutColor ?? false
        )
        let attachments = composition.attach(to: reader)
        do {
            let prepared = try ReaderInstallableText.prepare(fixture.document, context: .standard, extensions: reader.extensions)
            try reader.install(prepared, document: fixture.document)
        } catch {
            Issue.record(error)
        }
        attachments.gutter.show(fixture.everyMarker)
        attachments.gutter.isClaimsLensOn = lens
        // An accessory (the unfolded card) is placed against laid-out text, so the view lives in a window while it is
        // made; the snapshot then hosts it in its own.
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.appearance = mode.appearance
        window.colorSpace = .sRGB
        window.contentView = reader
        Self.settle(reader, in: window)
        prepare(reader)
        Self.settle(reader, in: window)
        window.contentView = nil
        window.close()
        return reader
    }

    static func settle(_ reader: ReaderTextView, in window: NSWindow) {
        for _ in 0 ..< 3 {
            reader.layoutSubtreeIfNeeded()
            reader.layoutViewport()
            window.displayIfNeeded()
            reader.displayIfNeeded()
            RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.02))
        }
    }

    @Test(arguments: widths, [false, true])
    func everyMarkerState(_ width: CGFloat, lens: Bool) async throws {
        let fixture = try await GutterFixture.make()
        let size = CGSize(width: width, height: 900)
        assertDSSnapshot(of: { mode in Self.reader(fixture, size: size, mode: mode, lens: lens) }, named: "markers-lens-\(lens ? "on" : "off")-\(Int(width))", size: size)
    }

    @Test(arguments: widths)
    func evidenceCardUnfolded(_ width: CGFloat) async throws {
        let fixture = try await GutterFixture.make()
        let size = CGSize(width: width, height: 900)
        let block = try #require(fixture.blockIDs["state-changed"])
        let model = EvidenceCardModel(EvidenceFixtures.claim(.evidenceChanged, ai: true), formatting: EvidenceFixtures.formatting)
        assertDSSnapshot(of: { mode in
            Self.reader(fixture, size: size, mode: mode, lens: false) { reader in
                #expect(reader.insertAccessory(EvidenceCardView(model, voiceOverRunning: { false }), id: "evidence-card", below: block))
            }
        }, named: "card-\(Int(width))", size: size)
    }

    @Test(arguments: widths)
    func editorialStyle(_ width: CGFloat) async throws {
        let harness = try ComposedReaderHarness(context: RenderContext(style: .editorial))
        await harness.open(DemoDocs.readerElements)
        await assertComposedSnapshot(harness.screen(), named: "editorial-\(Int(width))", size: Self.screen(width))
    }

    @Test(arguments: widths, [CGFloat(13), 21])
    func baseSize(_ width: CGFloat, base: CGFloat) async throws {
        let harness = try ComposedReaderHarness(context: RenderContext(baseSize: base))
        await harness.open(DemoDocs.readerElements)
        await assertComposedSnapshot(harness.screen(), named: "base-\(Int(base))-\(Int(width))", size: Self.screen(width))
    }

    @Test(arguments: widths)
    func archivalPaper(_ width: CGFloat) async throws {
        let harness = try ComposedReaderHarness(context: RenderContext(archival: true))
        await harness.open(DemoDocs.readerElements)
        await assertComposedSnapshot(harness.screen(), named: "archival-\(Int(width))", size: Self.screen(width))
    }
}
