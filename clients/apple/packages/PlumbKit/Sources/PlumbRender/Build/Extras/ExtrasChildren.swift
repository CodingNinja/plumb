import Foundation
import PlumbClient
import PlumbDesign

/// The body blocks of a callout, a footnote or a details block, built as text of the block that holds them.
struct ExtrasChildren {
    let sheet: RenderStyleSheet
    /// The extensions nested blocks (code, tables) go to; blocks of other kinds without one show as dimmed source,
    /// like the core builder's fallback.
    let nested: RenderExtensions
    let blockID: String
    let blockKind: RenderDocument.BlockKind
    /// The paragraph element of the body (`body`, or `footnoteBlock`).
    let element: DSReaderElement

    private var inlines: ExtrasInlineRenderer { ExtrasInlineRenderer(sheet: sheet) }

    var paragraphStyle: RunStyle {
        RunStyle(element: element, paragraph: sheet.paragraphStyle(element, indent: 0), blockID: blockID, blockKind: blockKind)
    }

    /// Paragraphs through the extras inline renderer (so images, keycaps, footnote markers and scripts draw in them);
    /// every other kind through the core builder.
    func text(of children: [RenderBlock]) throws -> AttributedString {
        let builder = RenderTreeBuilder(sheet: sheet, extensions: nested, anchors: AnchorTable([]))
        var out = AttributedString()
        for child in children {
            if case let .paragraph(paragraph) = child.data {
                out += closed(inlines.render(paragraph.inlines, style: paragraphStyle))
            } else {
                out += ExtrasText.stampingBlockID(try builder.block(child).text, blockID)
            }
        }
        return out
    }

    /// Ends a paragraph with its separator, styled like the paragraph.
    func closed(_ text: AttributedString) -> AttributedString {
        text + AttributedString("\n", attributes: paragraphStyle.separatorAttributes(sheet: sheet))
    }
}
