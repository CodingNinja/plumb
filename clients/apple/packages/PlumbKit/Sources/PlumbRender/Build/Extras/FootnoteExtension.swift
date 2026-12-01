import Foundation
import PlumbClient
import PlumbDesign

/// Builds a footnote definition (APP_DESIGN §5.3.2: block 13/19 label.secondary, marker 0.7em superscript in
/// accent). The marker carries the label; the first paragraph follows it on the same line, further blocks below. The
/// hover preview of the marker is m6b-24's: it reads the block through the `[^label]` link target the references carry.
public struct FootnoteExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a footnote definition.
        case notFootnote(kind: String)
    }

    public let nested: RenderExtensions

    public init(nested: RenderExtensions = .core) {
        self.nested = nested
    }

    public var blockKinds: Set<RenderBlockKind> { [.footnoteDefinition] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case let .footnoteDefinition(footnote) = block.data else { throw BuildError.notFootnote(kind: block.kind.rawValue) }
        let sheet = RenderStyleSheet(context: context)
        let children = ExtrasChildren(sheet: sheet, nested: nested, blockID: block.id, blockKind: .footnoteDefinition, element: .footnoteBlock)
        let reference = RenderFootnoteRef(label: footnote.label, blockID: nil)
        var marker = ExtrasInlineRenderer(sheet: sheet).footnote(reference, range: block.range, style: children.paragraphStyle)
        // The label is not source text (the source reads `[^label]:`), so the marker carries no span.
        let whole = marker.startIndex ..< marker.endIndex
        marker[whole][AttributeScopes.PlumbAttributes.SourceRangeAttribute.self] = nil
        marker += AttributedString(" ", attributes: children.paragraphStyle.attributes(sheet: sheet, sourceRange: nil))

        var rest = footnote.children
        var text = AttributedString()
        if case let .paragraph(first)? = rest.first?.data {
            rest.removeFirst()
            text = children.closed(marker + ExtrasInlineRenderer(sheet: sheet).render(first.inlines, style: children.paragraphStyle))
        } else {
            text = children.closed(marker)
        }
        text += try children.text(of: rest)
        return RenderDocument.Block(id: block.id, kind: .footnoteDefinition, sourceRange: block.range, sectionPath: block.sectionPath, text: text)
    }
}
