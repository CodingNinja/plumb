import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

@Suite("Overlays and attributes")
struct OverlayAndAttributeTests {
    @Test func everyDemoOverlayMapsAndLandsInsideItsBlock() throws {
        let overlays = try CoreFixtures.decode(DocumentOverlays.self, "responses/reader/documents.overlays/src-trim-readme-md.json")
        #expect(overlays.overlays.isEmpty == false)
        var kinds: Set<RenderOverlay.Kind> = []
        for wire in overlays.overlays {
            let overlay = try #require(RenderOverlay(wire))
            kinds.insert(overlay.kind)
            #expect(overlay.blockID == wire.blockID)
            #expect(overlay.sourceRange == Int(wire.range.startOffset) ..< Int(wire.range.endOffset))
            #expect(overlay.basis == DSBasis(wire.basis))
            if let claimID = wire.claimID {
                #expect(overlay.id == claimID)
            }
            if case let .claim(state) = overlay.state, let status = wire.claimStatus {
                #expect(state == DSClaimState(status))
            }
        }
        #expect(kinds.contains(.claim))
        // Ids are unique within the set (the overlay API keys on them).
        let ids = overlays.overlays.compactMap(RenderOverlay.init).map(\.id)
        #expect(Set(ids).count == ids.count)
    }

    @Test func overlayKindsAreLocalisedFromTheRenderCoreCatalog() {
        #expect(RenderOverlay.Kind.claim.localizedName == "Claim")
        #expect(RenderOverlay.Kind.searchHit.localizedName == "Search result")
        // The value comes from the compiled catalog, not the inline default.
        let fromCatalog = Bundle.module.localizedString(forKey: "overlay.kind.diffHighlight", value: "missing", table: "RenderCore")
        #expect(fromCatalog == "Change")
    }

    @Test func plumbAttributesSurviveTheBridgeToNSAttributedString() throws {
        let range = SourceRange(startLine: 3, startColumn: 1, endLine: 3, endColumn: 6, startOffset: 40, endOffset: 45)
        let resolution = LinkResolution(status: .missingFile, path: "docs/gone.md")
        var text = AttributedString("Hello")
        text.plumb.sourceRange = range
        text.plumb.blockID = "b1"
        text.plumb.blockKind = .paragraph
        text.plumb.anchor = "hello"
        text.plumb.linkTarget = LinkTarget(kind: .link, rawTarget: "docs/gone.md", resolution: resolution)
        text.plumb.basis = .observed
        text.appKit.foregroundColor = .labelColor
        let bridged = try NSAttributedString(text, including: \.plumb)
        let attributes = bridged.attributes(at: 0, effectiveRange: nil)
        #expect(attributes[NSAttributedString.Key("plumb.sourceRange")] as? SourceRange == range)
        #expect(attributes[NSAttributedString.Key("plumb.blockID")] as? String == "b1")
        #expect((attributes[NSAttributedString.Key("plumb.linkTarget")] as? LinkTarget)?.livingReference == .broken)
        #expect(attributes[.foregroundColor] != nil)
        let back = try AttributedString(bridged, including: \.plumb)
        #expect(back.runs.first?.plumb.sourceRange == range)
        #expect(back.runs.first?.plumb.basis == .observed)
        #expect(back.runs.first?.plumb.blockKind == .paragraph)
    }

    @Test func extensionsInstallByKindAndDecorationsByLayer() {
        struct Builder: RenderExtension {
            let tag: String
            var blockKinds: Set<RenderBlockKind> { [.table, .mermaid] }
            func build(_ block: RenderBlock, context _: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
                RenderDocument.Block(
                    id: block.id,
                    kind: .init(block.kind),
                    sourceRange: block.range,
                    sectionPath: block.sectionPath,
                    text: AttributedString(tag)
                )
            }
        }
        struct Decoration: FragmentDecoration {
            let layer: DecorationLayer
            let tag: String
            func applies(to _: DecorationFragment, overlays _: [RenderOverlay]) -> Bool {
                true
            }

            func drawingBounds(for fragment: DecorationFragment) -> CGRect {
                fragment.frame
            }

            func draw(_: DecorationFragment, overlays _: [RenderOverlay], appearance _: DSAppearance, in _: CGContext) {}
        }
        #expect(RenderExtensions.none.builders.isEmpty)
        #expect(RenderExtensions.none.decorations.isEmpty)
        let extensions = RenderExtensions(
            builders: [Builder(tag: "first"), Builder(tag: "second")],
            decorations: [
                Decoration(layer: .gutter, tag: "g1"),
                Decoration(layer: .background, tag: "b1"),
                Decoration(layer: .gutter, tag: "g2"),
                Decoration(layer: .background, tag: "b2")
            ]
        )
        #expect((extensions.builder(for: .table) as? Builder)?.tag == "second")
        #expect(extensions.builder(for: .paragraph) == nil)
        #expect(extensions.decorations.compactMap { ($0 as? Decoration)?.tag } == ["b1", "b2", "g1", "g2"])
    }
}
