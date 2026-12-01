import CoreGraphics
import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit
#elseif canImport(UIKit)
    import UIKit
#endif

/// Builds a display-math block as one attachment line: the object replacement character carrying the attachment
/// descriptor, then the block's paragraph separator (APP_DESIGN §10.3). The TeX is not text in the flow; it travels
/// in the descriptor and `MathAttachmentProvider` typesets it. Inline math is built by the core inline renderer,
/// which emits the same descriptor with an inline placement when a `.math` provider is installed.
public struct MathExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a math block.
        case notMath(kind: String)
    }

    public init() {}

    public var blockKinds: Set<RenderBlockKind> { [.math] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case .math = block.data else { throw BuildError.notMath(kind: block.kind.rawValue) }
        let sheet = RenderStyleSheet(context: context)
        let descriptor = AttachmentDescriptor(
            kind: .math,
            id: block.id,
            placement: .block,
            source: .block(block),
            sizeHint: CGSize(width: sheet.typography.wideMeasure, height: sheet.spec(.math).lineHeight)
        )
        // The line takes the equation's height: the fixed reader line height would clip a tall formula.
        let paragraph = (sheet.paragraphStyle(.math, indent: 0).mutableCopy() as? NSMutableParagraphStyle) ?? NSMutableParagraphStyle()
        paragraph.minimumLineHeight = 0
        paragraph.maximumLineHeight = 0
        paragraph.alignment = .center
        let style = RunStyle(element: .math, paragraph: paragraph, blockID: block.id, blockKind: .math)
        var attributes = style.attributes(sheet: sheet, sourceRange: block.range)
        attributes[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = descriptor
        // The U+FFFC run is not the source text, so the SourceMap maps the whole span to it (as for an image).
        let text = AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: attributes)
            + AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
        return RenderDocument.Block(id: block.id, kind: .math, sourceRange: block.range, sectionPath: block.sectionPath, text: text, attachment: descriptor)
    }
}
