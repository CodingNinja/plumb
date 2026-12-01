import AppKit
import PlumbClient
@testable import PlumbRender
import Testing

/// The standard composition holds every piece of the reader, and a text view attached to it gets the gutter and the
/// code controls.
@MainActor
@Suite("Reader composition")
struct ReaderCompositionTests {
    @Test func everyBlockKindWithABuilderIsInstalled() {
        let extensions = ReaderComposition().extensions
        let built: [RenderBlockKind] = [.table, .math, .mermaid, .code, .callout, .details, .footnoteDefinition]
        for kind in built {
            #expect(extensions.builder(for: kind) != nil, "no builder for \(kind)")
        }
        // Headings, paragraphs, lists, quotes and the rule are the core builder's; raw HTML is shown as dimmed source.
        for kind: RenderBlockKind in [.heading, .paragraph, .list, .blockquote, .thematicBreak, .htmlRaw] {
            #expect(extensions.builder(for: kind) == nil, "\(kind) is built by the core")
        }
    }

    @Test func everyAttachmentKindTheBuildersEmitHasAProvider() {
        let extensions = ReaderComposition().extensions
        for kind: AttachmentKind in [.taskOpen, .taskDone, .table, .math, .mermaid, .calloutGlyph, .disclosure, .imageGlyph] {
            #expect(extensions.provider(for: kind) != nil, "no provider for \(kind)")
        }
    }

    @Test func theCodeAndCalloutCardsAreDecorations() {
        let decorations = ReaderComposition().extensions.decorations
        #expect(decorations.contains { $0 is CodeBackgroundDecoration })
        #expect(decorations.contains { $0 is CalloutDecoration })
        #expect(decorations.map(\.layer) == decorations.map(\.layer).sorted(), "backgrounds draw before the gutter")
    }

    @Test func standardIsTheDefaultCompositionsSet() {
        let standard = RenderExtensions.standard
        let own = ReaderComposition().extensions
        #expect(Set(standard.builders.keys) == Set(own.builders.keys))
        #expect(Set(standard.attachmentProviders.keys) == Set(own.attachmentProviders.keys))
        #expect(standard.decorations.count == own.decorations.count)
    }

    @Test func attachingGivesTheViewItsGutterAndCodeControls() {
        let composition = ReaderComposition()
        let reader = ReaderTextView(frame: CGRect(x: 0, y: 0, width: 900, height: 600), extensions: composition.extensions)
        let attachments = composition.attach(to: reader)
        #expect(attachments.gutter.reader === reader)
        #expect(reader.extensions.decorations.contains { ($0 as? GutterDecoration)?.gutter === attachments.gutter })
        #expect(attachments.gutter.hitView != nil)
        #expect(attachments.presenter.hoveredBlockID == nil)
    }

    @Test func aReaderScreenWithoutACompositionKeepsItsPlainExtensions() async throws {
        let harness = try ScreenHarness()
        let plain = harness.screen()
        #expect(plain.composition == nil)
        let composed = try ComposedReaderHarness().screen()
        #expect(composed.composition != nil)
    }
}
