import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

extension SyntheticTree {
    /// A fenced Mermaid block over the synthetic source.
    mutating func mermaid(_ text: String) -> RenderBlock {
        let start = here
        markup("```mermaid\n\(text)\n```")
        let range = span(from: start)
        markup("\n\n")
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .mermaid(RenderMermaid(source: text, diagramKey: "k_\(text.count)")))
    }
}

/// MermaidExtension, the attachment provider and the well (APP_DESIGN §10.3, §5.3.2).
@Suite("Mermaid attachment", .serialized)
@MainActor
struct MermaidAttachmentTests {
    let cacheDirectory = DiagramFixtures.temporaryDirectory()

    func provider(zoomed: Zoomed = Zoomed()) -> MermaidAttachmentProvider {
        MermaidAttachmentProvider(
            renderer: MermaidRenderer(cache: FileDiagramCache(directory: cacheDirectory)),
            onZoom: { zoomed.requests.append($0) },
            onMeasured: { zoomed.measured.append(($0.id, $1)) }
        )
    }

    final class Zoomed {
        var requests: [MermaidZoomRequest] = []
        var measured: [(id: String, size: CGSize)] = []
    }

    func settle(_ well: MermaidWellView) async throws {
        let deadline = ContinuousClock.now + hangDeadline
        while well.state == .rendering, ContinuousClock.now < deadline {
            try await Task.sleep(for: .milliseconds(50))
        }
    }

    // MARK: The extension

    @Test func theExtensionBuildsOneAttachmentLine() async throws {
        var tree = SyntheticTree()
        let before = tree.quoteParagraph("Before.")
        let source = try DiagramFixtures.demoDiagram()
        let diagram = tree.mermaid(source)
        let after = tree.quoteParagraph("After.")
        let page = tree.page([before, diagram, after])
        let extensions = RenderExtensions(builders: [MermaidExtension()], attachmentProviders: [provider()])

        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: extensions)
        #expect(document.blocks.map(\.id) == [before.id, diagram.id, after.id])
        let block = try #require(document.block(id: diagram.id))
        #expect(block.kind == .mermaid)
        #expect(String(block.text.characters) == "\u{FFFC}\n")
        let attachment = try #require(block.attachment)
        #expect(attachment.kind == .mermaid)
        #expect(attachment.id == diagram.id)
        #expect(attachment.placement == .block)
        #expect(attachment.mermaidSource?.source == source)
        #expect(attachment.mermaidSource?.diagramKey == "k_\(source.count)")
        #expect(attachment.sourceRange == diagram.range)

        // The run carries the descriptor and the block's identity, so TextKit finds the provider and overlays find the block.
        let run = try #require(block.text.runs.first)
        #expect(run.plumb.attachment == attachment)
        #expect(run.plumb.blockID == diagram.id)
        #expect(run.plumb.blockKind == .mermaid)
        #expect(run.plumb.sourceRange == diagram.range)
        #expect(extensions.provider(for: .mermaid) != nil)
        #expect(extensions.builder(for: .mermaid) != nil)

        // The source map still reaches the diagram's span and its neighbours'.
        #expect(document.renderedRange(for: diagram.range) == block.renderedRange.lowerBound ..< block.renderedRange.lowerBound + 1)
    }

    @Test func theExtensionRefusesOtherKinds() throws {
        var tree = SyntheticTree()
        let paragraph = tree.quoteParagraph("Text.")
        #expect(throws: MermaidExtension.BuildError.notMermaid(kind: "paragraph")) {
            try MermaidExtension().build(paragraph, context: .standard, inlines: RenderInlineBuilder())
        }
    }

    // MARK: The provider and the well

    @Test func theProviderRendersTheDemoDiagramIntoTheWell() async throws {
        let zoomed = Zoomed()
        let provider = provider(zoomed: zoomed)
        var tree = SyntheticTree()
        let block = tree.mermaid(try DiagramFixtures.demoDiagram())
        let descriptor = AttachmentDescriptor(kind: .mermaid, id: block.id, placement: .block, source: .block(block), sizeHint: CGSize(width: 840, height: 96))

        #expect(provider.size(for: descriptor, width: 700, context: .standard) == CGSize(width: 700, height: 96))
        let view = provider.makeView(for: descriptor, context: .standard)
        let well = try #require(view as? MermaidWellView)
        #expect(well.state == .rendering)
        try await settle(well)

        guard case let .rendered(pdf, size) = well.state else {
            Issue.record("the well did not render: \(well.state)")
            return
        }
        #expect(MermaidRenderer.pageCount(of: pdf) == 1)
        #expect(size.width > 100)
        #expect(zoomed.measured.map(\.id) == [block.id])
        #expect(zoomed.measured.first?.size == size)
        // Measured: the next layout asks for the well around the real diagram.
        #expect(provider.size(for: descriptor, width: 840, context: .standard) == MermaidWellView.size(forDiagram: size, width: 840))

        well.onZoom?()
        #expect(zoomed.requests.count == 1)
        #expect(zoomed.requests.first?.pdf == pdf)
        #expect(zoomed.requests.first?.source == block.mermaidText)
        #expect(zoomed.requests.first?.blockID == block.id)
    }

    @Test func aBrokenDiagramShowsItsSourceAndTheHonestCaption() async throws {
        var tree = SyntheticTree()
        let source = "flowchart LR\n  A --> ((\n"
        let block = tree.mermaid(source)
        let descriptor = AttachmentDescriptor(kind: .mermaid, id: block.id, placement: .block, source: .block(block), sizeHint: nil)
        let well = try #require(provider().makeView(for: descriptor, context: .standard) as? MermaidWellView)
        try await settle(well)

        guard case let .failed(shownSource, message, canRetry) = well.state else {
            Issue.record("expected a failed well, got \(well.state)")
            return
        }
        #expect(shownSource == source)
        #expect(!message.isEmpty)
        // ENG-05: a plain sentence for people; the diagram tool's own words stay in the tooltip.
        #expect(!canRetry)
        #expect(well.accessibilityLabel() == "This diagram has a mistake, so it can't be drawn. Its code is shown above as written.")
        #expect(well.accessibilityLabel()?.contains(message) == false)
        #expect(well.toolTip?.contains(message) == true)
        well.onZoom?()
        #expect(well.state == .failed(source: shownSource, message: message, canRetry: false))
    }

    @Test func wellMetricsAreTheSpec() {
        #expect(MermaidWellView.radius == 12)
        #expect(MermaidWellView.padding == 16)
        // A diagram narrower than the measure keeps its size; a wider one is scaled to fit inside the padding.
        #expect(MermaidWellView.size(forDiagram: CGSize(width: 400, height: 100), width: 840) == CGSize(width: 840, height: 132))
        #expect(MermaidWellView.size(forDiagram: CGSize(width: 1000, height: 500), width: 532) == CGSize(width: 532, height: 282))
        let failed = MermaidWellView.size(for: .failed(source: "a\nb\nc", message: "bad", canRetry: false), width: 600, context: .standard)
        #expect(failed.height > 2 * MermaidWellView.padding + 3 * 13)
        #expect(NSAppearance(named: .darkAqua)?.isDark == true)
        #expect(NSAppearance(named: .aqua)?.isDark == false)
    }

    // MARK: Snapshots (four modes each)

    @Test func renderedWellInFourModes() {
        let pdf = DiagramFixtures.vectorPDF(size: CGSize(width: 320, height: 72))
        assertDSSnapshot(of: { _ in
            MermaidWellView(state: .rendered(pdf: pdf, size: CGSize(width: 320, height: 72)), context: .standard, width: 400)
        }, named: "well-rendered", size: CGSize(width: 400, height: 104))
    }

    @Test func failedWellInFourModes() {
        let state = MermaidWellState.failed(source: "flowchart LR\n  A --> ((\n  B --> C", message: "Parse error on line 2", canRetry: false)
        let size = MermaidWellView.size(for: state, width: 400, context: .standard)
        assertDSSnapshot(of: { _ in
            MermaidWellView(state: state, context: .standard, width: 400)
        }, named: "well-failed", size: size)
    }
}

extension RenderBlock {
    var mermaidText: String? {
        guard case let .mermaid(mermaid) = data else { return nil }
        return mermaid.source
    }
}
