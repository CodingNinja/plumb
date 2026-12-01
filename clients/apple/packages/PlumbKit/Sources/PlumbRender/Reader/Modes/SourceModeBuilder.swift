import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit
#elseif canImport(UIKit)
    import UIKit
#endif

/// Turns the raw file's lines (documents.source) into a RenderDocument for the same ReaderTextView: SF Mono, a line
/// number in front of every line, one block per line so pages of lines append below what is on screen without
/// moving it (APP_DESIGN §4.5.9: Source is read-only, highlighted, with line numbers; the only mode over 2 MB, and
/// progressive). Colour comes only from the SourceStructure (render-tree block kinds, ranges, link runs and code
/// tokens): a heading line is keyword-coloured and semibold, frontmatter and fence lines are comment-coloured, code
/// lines take the core's token classes, links take the accent. Nothing here reads markdown.
///
/// Every run of a line carries its source range, so the document's SourceMap converts a reading position between
/// Rendered and Source mode exactly. The line number is text without a source range (decisions/m6b-19-source-gutter.md).
public struct SourceModeBuilder: Sendable {
    /// The `next_cursor` of the document's synthetic pages while more lines are coming. It never goes to the wire:
    /// the lines are paged by the PagedLoader's own cursors.
    public static let continuation = "source-continues"
    public static let rendererVersion = "plumb-source-1"

    public let structure: SourceStructure
    public let context: RenderContext
    public let docUID: String
    public let contentOid: String
    /// Lines in the whole file; it fixes the number gutter's width, so later pages never reflow the lines above.
    public let totalLines: Int
    public let meta: ResultMeta

    public init(structure: SourceStructure, context: RenderContext, docUID: String, contentOid: String, totalLines: Int, meta: ResultMeta) {
        self.structure = structure
        self.context = context
        self.docUID = docUID
        self.contentOid = contentOid
        self.totalLines = totalLines
        self.meta = meta
    }

    /// The document of the first page of lines. `hasMore` keeps it open for `appending`.
    public func firstDocument(lines: [SourceLine], hasMore: Bool) throws(RenderDocumentError) -> RenderDocument {
        let built = build(lines: lines, hasMore: hasMore)
        return try RenderDocument(firstPage: built.page, blocks: built.blocks)
    }

    /// The document with the next page of lines below it.
    public func appending(lines: [SourceLine], to document: RenderDocument, hasMore: Bool) throws(RenderDocumentError) -> RenderDocument {
        let built = build(lines: lines, hasMore: hasMore)
        var next = document
        try next.append(page: built.page, blocks: built.blocks)
        return next
    }

    /// The document of all the lines given, as one page.
    public func document(lines: [SourceLine], hasMore: Bool) throws(RenderDocumentError) -> RenderDocument {
        try firstDocument(lines: lines, hasMore: hasMore)
    }

    // MARK: Building

    private func build(lines: [SourceLine], hasMore: Bool) -> (page: RenderPage, blocks: [RenderDocument.Block]) {
        let sheet = RenderStyleSheet(context: context)
        let font = sheet.font(.codeBlock)
        let digits = max(String(max(totalLines, Int(lines.last?.number ?? 0))).count, 2)
        let gutterWidth = Self.advance(of: font) * CGFloat(digits + 2)
        let paragraph = Self.paragraphStyle(sheet.paragraphStyle(.codeBlock, indent: 0), headIndent: gutterWidth)
        let palette = Palette(sheet: sheet)
        var blocks: [RenderDocument.Block] = []
        var tree: [RenderBlock] = []
        blocks.reserveCapacity(lines.count)
        tree.reserveCapacity(lines.count)
        for line in lines {
            let id = "L\(line.number)"
            let bytes = line.text.utf8.count
            let range = SourceRange(
                startLine: line.number,
                startColumn: 1,
                endLine: line.number,
                endColumn: Int64(bytes + 1),
                startOffset: line.startOffset,
                endOffset: line.startOffset + Int64(bytes)
            )
            let span = structure.block(containingOffset: Int(line.startOffset))
            let heading = span?.role == .heading
            var style = RunStyle(element: .codeBlock, paragraph: paragraph, blockID: id, blockKind: .paragraph)
            var gutter = AttributedString(Self.gutter(number: line.number, digits: digits), attributes: style.attributes(sheet: sheet, sourceRange: nil))
            style.strong = heading
            gutter.foregroundColorAttribute = palette.gutter
            var text = AttributedString(line.text, attributes: style.attributes(sheet: sheet, sourceRange: range))
            highlight(&text, line: line, bytes: bytes, span: span, palette: palette)
            let separator = AttributedString("\n", attributes: style.separatorAttributes(sheet: sheet))
            blocks.append(RenderDocument.Block(
                id: id,
                kind: .paragraph,
                sourceRange: range,
                sectionPath: span?.sectionPath ?? [],
                text: gutter + text + separator
            ))
            tree.append(RenderBlock(id: id, range: range, sectionPath: span?.sectionPath ?? [], data: .paragraph(RenderParagraph(inlines: []))))
        }
        let page = RenderPage(
            docUID: docUID,
            contentOid: "source:" + contentOid,
            rendererVersion: Self.rendererVersion,
            anchors: [],
            blocks: tree,
            totalBlocks: Int64(totalLines),
            nextCursor: hasMore ? Self.continuation : nil,
            meta: meta
        )
        return (page, blocks)
    }

    private func highlight(
        _ text: inout AttributedString,
        line: SourceLine,
        bytes: Int,
        span: SourceStructure.BlockSpan?,
        palette: Palette
    ) {
        guard let span, bytes > 0 else { return }
        let offset = Int(line.startOffset)
        switch span.role {
        case .heading:
            text.foregroundColorAttribute = palette.heading
        case .frontmatter:
            text.foregroundColorAttribute = palette.comment
        case let .code(index):
            highlightCode(&text, line: line, block: structure.codeBlocks[index], span: span, palette: palette)
        case .plain:
            for link in structure.links(in: offset ..< offset + bytes) {
                Self.color(&text, utf8: link.lowerBound - offset ..< link.upperBound - offset, with: palette.link)
            }
        }
    }

    /// Code lines take the core's token classes; the fence lines around them (the lines of the block that are not
    /// code lines) take the comment colour. Which source line is which code line follows from the block's line count
    /// against the code's line count, and a line is coloured only when it equals the code line it stands for (a
    /// fence inside a list item or an indented block is not at column 0, so it stays plain).
    private func highlightCode(
        _ text: inout AttributedString,
        line: SourceLine,
        block: SourceStructure.CodeBlock,
        span: SourceStructure.BlockSpan,
        palette: Palette
    ) {
        let count = block.lines.count
        let fenced = span.lineCount != count
        let position = Int(line.number) - span.startLine - (fenced ? 1 : 0)
        guard position >= 0, position < count else {
            text.foregroundColorAttribute = palette.comment
            return
        }
        guard block.lines[position] == line.text else { return }
        let start = block.lineStarts[position]
        let end = start + line.text.utf8.count
        var low = 0
        var high = block.tokens.count
        while low < high {
            let mid = (low + high) / 2
            if block.tokens[mid].range.upperBound <= start {
                low = mid + 1
            } else {
                high = mid
            }
        }
        var index = low
        while index < block.tokens.count, block.tokens[index].range.lowerBound < end {
            let token = block.tokens[index]
            if let color = CodeSyntax.color(for: token.token) {
                Self.color(&text, utf8: max(token.range.lowerBound, start) - start ..< min(token.range.upperBound, end) - start, with: color)
            }
            index += 1
        }
    }

    // MARK: Pieces

    struct Palette {
        let gutter: DSPlatformColor
        let heading: DSPlatformColor
        let comment: DSPlatformColor
        let link: DSPlatformColor

        init(sheet: RenderStyleSheet) {
            gutter = sheet.colors.tertiary
            heading = CodeSyntax.color(for: .keyword) ?? sheet.colors.text
            comment = CodeSyntax.color(for: .comment) ?? sheet.colors.secondary
            link = sheet.colors.accent
        }
    }

    static func gutter(number: Int64, digits: Int) -> String {
        let value = String(number)
        return String(repeating: " ", count: max(0, digits - value.count)) + value + "  "
    }

    private static func advance(of font: DSPlatformFont) -> CGFloat {
        NSAttributedString(string: "0", attributes: [.font: font]).size().width
    }

    private static func paragraphStyle(_ base: NSParagraphStyle, headIndent: CGFloat) -> NSParagraphStyle {
        let style = (base.mutableCopy() as? NSMutableParagraphStyle) ?? NSMutableParagraphStyle()
        style.firstLineHeadIndent = 0
        style.headIndent = headIndent
        style.paragraphSpacing = 0
        style.paragraphSpacingBefore = 0
        style.lineBreakMode = .byCharWrapping
        return style
    }

    /// Colours the part of `text` that holds the UTF-8 byte range (clamped to the text; the range of a verbatim line).
    private static func color(_ text: inout AttributedString, utf8 range: Range<Int>, with color: DSPlatformColor) {
        let string = String(text.characters)
        let bytes = string.utf8
        guard range.lowerBound >= 0, range.lowerBound < range.upperBound, range.upperBound <= bytes.count,
              let lower = bytes.index(bytes.startIndex, offsetBy: range.lowerBound, limitedBy: bytes.endIndex),
              let upper = bytes.index(bytes.startIndex, offsetBy: range.upperBound, limitedBy: bytes.endIndex),
              let lowerScalar = lower.samePosition(in: string.unicodeScalars),
              let upperScalar = upper.samePosition(in: string.unicodeScalars),
              let target = Range(lowerScalar ..< upperScalar, in: text)
        else { return }
        text[target].foregroundColorAttribute = color
    }
}

private extension AttributedString {
    var foregroundColorAttribute: DSPlatformColor? {
        get { self[PlatformAttributes.ForegroundColorAttribute.self] }
        set { self[PlatformAttributes.ForegroundColorAttribute.self] = newValue }
    }
}

private extension AttributedSubstring {
    var foregroundColorAttribute: DSPlatformColor? {
        get { self[PlatformAttributes.ForegroundColorAttribute.self] }
        set { self[PlatformAttributes.ForegroundColorAttribute.self] = newValue }
    }
}
