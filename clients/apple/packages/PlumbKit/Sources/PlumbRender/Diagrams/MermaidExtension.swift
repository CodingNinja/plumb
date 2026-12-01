import CoreGraphics
import Foundation
import PlumbClient
import PlumbDesign

/// Builds a Mermaid block as one attachment line: the object replacement character carrying the attachment
/// descriptor, then the block's paragraph separator (APP_DESIGN §10.3: Mermaid is an image attachment). The diagram
/// source is not text in the flow; it travels in the descriptor, and `MermaidAttachmentProvider` draws it.
public struct MermaidExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a Mermaid block.
        case notMermaid(kind: String)
    }

    /// The height of the well before the diagram has been measured, so layout does not jump much.
    public static let placeholderHeight: CGFloat = 96

    public init() {}

    public var blockKinds: Set<RenderBlockKind> { [.mermaid] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case .mermaid = block.data else { throw BuildError.notMermaid(kind: block.kind.rawValue) }
        let descriptor = AttachmentDescriptor(
            kind: .mermaid,
            id: block.id,
            placement: .block,
            source: .block(block),
            sizeHint: CGSize(width: DS.Reader.wideMeasure, height: Self.placeholderHeight)
        )
        let sheet = RenderStyleSheet(context: context)
        let style = RunStyle(element: .body, paragraph: sheet.paragraphStyle(.body, indent: 0), blockID: block.id, blockKind: .mermaid)
        var attributes = style.attributes(sheet: sheet, sourceRange: block.range)
        attributes[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = descriptor
        // The U+FFFC run is not the source text (3 UTF-8 bytes against the block's span), so the SourceMap maps the
        // whole span to it, which is what overlays and search want for an image.
        let text = AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: attributes)
            + AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
        return RenderDocument.Block(id: block.id, kind: .mermaid, sourceRange: block.range, sectionPath: block.sectionPath, text: text, attachment: descriptor)
    }
}

extension AttachmentDescriptor {
    /// The Mermaid source and wire diagram key of a `.mermaid` attachment; nil for other kinds.
    var mermaidSource: (source: String, diagramKey: String)? {
        guard case let .block(block) = source, case let .mermaid(mermaid) = block.data else { return nil }
        return (mermaid.source, mermaid.diagramKey)
    }
}
