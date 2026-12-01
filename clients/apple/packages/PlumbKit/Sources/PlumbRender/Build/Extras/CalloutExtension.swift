import Foundation
import PlumbClient
import PlumbDesign

/// Builds a callout (`> [!NOTE]`, TIP, IMPORTANT, WARNING, CAUTION and Obsidian types) as text in the main flow
/// (APP_DESIGN §5.3.2, §10.3): a title line with the type's glyph, then the body blocks. The tree classifies the
/// callout (`callout_kind`, `raw_type`, the custom title); Swift never looks for `[!NOTE]`. The tinted card and its
/// 3pt bar are CalloutDecoration's (a layout fragment decoration, never a text attribute); the text is only inset so
/// it sits inside the card.
public struct CalloutExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a callout.
        case notCallout(kind: String)
    }

    /// The bar's width and the space between it and the text.
    static let barWidth: CGFloat = 3
    /// Text starts this far from the card's left edge, and ends `trailingInset` from its right edge.
    static let leadingInset: CGFloat = 16
    static let trailingInset: CGFloat = 14
    /// The card's top and bottom padding.
    static let verticalPadding: CGFloat = 12
    /// The space between the title line and the body.
    static let titleGap: CGFloat = 4

    public let catalog: ExtrasCatalog
    public let nested: RenderExtensions

    public init(catalog: ExtrasCatalog, nested: RenderExtensions = .core) {
        self.catalog = catalog
        self.nested = nested
    }

    public var blockKinds: Set<RenderBlockKind> { [.callout] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case let .callout(callout) = block.data else { throw BuildError.notCallout(kind: block.kind.rawValue) }
        let sheet = RenderStyleSheet(context: context)
        let style = CalloutStyle(callout)
        let gap = sheet.spec(.body).spaceAfter
        let children = ExtrasChildren(sheet: sheet, nested: nested, blockID: block.id, blockKind: .callout, element: .body)
        var title = children.paragraphStyle
        title.strong = true

        var glyph = title.attributes(sheet: sheet, sourceRange: nil)
        glyph[AttributeScopes.PlumbAttributes.AttachmentAttribute.self] = AttachmentDescriptor(
            kind: .calloutGlyph,
            id: "\(block.id)/glyph",
            placement: .inline,
            source: .block(block),
            sizeHint: ExtrasSymbolProvider.size(for: context)
        )
        var line = AttributedString(TaskMarkerAttachmentProvider.attachmentCharacter, attributes: glyph)
        line += AttributedString(" ", attributes: title.attributes(sheet: sheet, sourceRange: nil))
        if callout.title.isEmpty {
            line += AttributedString(style.defaultTitle, attributes: title.attributes(sheet: sheet, sourceRange: nil))
        } else {
            line += ExtrasInlineRenderer(sheet: sheet).render(callout.title, style: title)
        }
        var text = children.closed(line)
        text += try children.text(of: callout.children)

        let styled = ExtrasText.restyleParagraphs(text, sheet: sheet) { paragraph, first, last in
            ExtrasText.inset(paragraph, by: Self.leadingInset, tail: Self.trailingInset)
            if first {
                paragraph.paragraphSpacingBefore = Self.verticalPadding
                paragraph.paragraphSpacing = Self.titleGap
            }
            if last {
                paragraph.paragraphSpacing = Self.verticalPadding + gap
            }
        }
        catalog.record(CalloutInfo(blockID: block.id, style: style, gap: gap))
        return RenderDocument.Block(id: block.id, kind: .callout, sourceRange: block.range, sectionPath: block.sectionPath, text: styled)
    }
}
