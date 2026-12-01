import Foundation
import PlumbClient
import PlumbDesign

/// Builds an HTML `<details>` block (the safe subset of APP_DESIGN §10.3, never executed): a bold summary line with the
/// body blocks indented under it. The body is always shown: the reader has no collapse state to rebuild from yet
/// (decisions/m6b-15-extras-model.md), and hiding text no one can open would lose it. There is no disclosure chevron:
/// one that cannot be clicked is a mark that promises something the block does not do (ENG-15,
/// decisions/qa-07b-details-no-chevron.md).
public struct DetailsExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a details block.
        case notDetails(kind: String)
    }

    /// The body is indented under the summary.
    static let bodyIndent: CGFloat = 22
    static let summaryGap: CGFloat = 4

    public let nested: RenderExtensions

    public init(nested: RenderExtensions = .core) {
        self.nested = nested
    }

    public var blockKinds: Set<RenderBlockKind> { [.details] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case let .details(details) = block.data else { throw BuildError.notDetails(kind: block.kind.rawValue) }
        let sheet = RenderStyleSheet(context: context)
        let children = ExtrasChildren(sheet: sheet, nested: nested, blockID: block.id, blockKind: .details, element: .body)
        var summary = children.paragraphStyle
        summary.strong = true
        var line = AttributedString()
        line += ExtrasInlineRenderer(sheet: sheet).render(details.summary, style: summary)
        var text = children.closed(line)
        let body = try children.text(of: details.children)
        let hasBody = !body.characters.isEmpty
        let indented = ExtrasText.restyleParagraphs(body, sheet: sheet) { paragraph, _, _ in
            ExtrasText.inset(paragraph, by: Self.bodyIndent)
        }
        if hasBody {
            text = ExtrasText.restyleParagraphs(text, sheet: sheet) { paragraph, _, _ in
                paragraph.paragraphSpacing = Self.summaryGap
            }
            text += indented
        }
        return RenderDocument.Block(id: block.id, kind: .details, sourceRange: block.range, sectionPath: block.sectionPath, text: text)
    }
}
