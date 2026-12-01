import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit
#elseif canImport(UIKit)
    import UIKit
#endif

/// Builds a code block as attributed text in the main flow (APP_DESIGN §10.3: selectable, findable; the card behind
/// it is drawn by CodeBackgroundDecoration). One paragraph per code line in SF Mono 13/20, so each line is its own
/// layout fragment and the card is drawn slice by slice. Token classes come from the render tree
/// (`code.highlights`, UTF-8 spans of the text, AM1 §7: one parser, in Go) and map to Color.ds.syntax.*; a block
/// without highlights, and a class the build does not know, stays reader.text. No highlighter lives here.
public struct CodeBlockExtension: RenderExtension {
    public enum BuildError: Error, Sendable, Equatable {
        /// The block handed over is not a code block.
        case notCode(kind: String)
    }

    public let catalog: CodeBlockCatalog

    public init(catalog: CodeBlockCatalog) {
        self.catalog = catalog
    }

    public var blockKinds: Set<RenderBlockKind> { [.code] }

    public func build(_ block: RenderBlock, context: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
        guard case let .code(code) = block.data else { throw BuildError.notCode(kind: block.kind.rawValue) }
        let sheet = RenderStyleSheet(context: context)
        let display = CodeDisplay.resolve(code, blockID: block.id, context: context)
        let styles = CodeParagraphStyles(sheet: sheet, wrap: context.wrapCode)
        let lines = CodeLines.split(display.text)
        var text = AttributedString()
        var lineStarts: [Int] = []
        var utf8Start = 0
        var utf16Start = 0
        var cursor = 0
        let highlights = display.highlights ?? []
        for (index, line) in lines.enumerated() {
            let last = index == lines.count - 1
            let style = RunStyle(
                element: .codeBlock,
                paragraph: styles.style(first: index == 0, last: last, line: line),
                blockID: block.id,
                blockKind: .code
            )
            lineStarts.append(utf16Start)
            let attributes = style.attributes(sheet: sheet, sourceRange: block.range)
            var run = AttributedString(String(line), attributes: attributes)
            Self.applyTokens(to: &run, line: line, lineStart: utf8Start, highlights: highlights, cursor: &cursor, base: attributes)
            var inserted = 0
            if context.wrapCode {
                inserted = Self.insertBreaks(into: &run, line: line, base: attributes)
            }
            text += run
            // The line break is source text of the block (so selection and the source map see it); the last one is
            // the paragraph separator the layout contract wants on every block.
            text += AttributedString("\n", attributes: last ? style.separatorAttributes(sheet: sheet) : attributes)
            utf8Start += line.utf8.count + 1
            utf16Start += line.utf16.count + inserted + 1
        }
        var info = CodeBlockInfo(
            blockID: block.id,
            language: code.language,
            source: code.text,
            formatted: display.formatted,
            canFormat: display.canFormat,
            formattedSource: display.formattedText,
            lineStarts: lineStarts,
            highlighted: !highlights.isEmpty,
            gap: sheet.spec(.codeBlock).spaceAfter,
            lineHeight: sheet.spec(.codeBlock).lineHeight
        )
        if !context.wrapCode {
            info.contentWidth = Self.widestLine(lines, font: sheet.typography.font(.codeBlock))
        }
        catalog.record(info)
        return RenderDocument.Block(id: block.id, kind: .code, sourceRange: block.range, sectionPath: block.sectionPath, text: text)
    }

    /// Puts the zero-width break marker after each `,` and `;` where the line may wrap (CodeWrap); returns how many.
    private static func insertBreaks(into run: inout AttributedString, line: Substring, base: AttributeContainer) -> Int {
        let offsets = CodeWrap.insertionOffsets(in: String(line))
        guard !offsets.isEmpty else { return 0 }
        let marker = AttributedString(String(CodeWrap.breakCharacter), attributes: base)
        var result = AttributedString()
        var scalarIndex = run.unicodeScalars.startIndex
        var units = 0
        var next = offsets.makeIterator()
        var target = next.next()
        var segmentStart = scalarIndex
        while scalarIndex < run.unicodeScalars.endIndex {
            if units == target {
                result += AttributedString(run[segmentStart ..< scalarIndex])
                result += marker
                segmentStart = scalarIndex
                target = next.next()
            }
            units += run.unicodeScalars[scalarIndex].utf16.count
            scalarIndex = run.unicodeScalars.index(after: scalarIndex)
        }
        result += AttributedString(run[segmentStart ..< run.unicodeScalars.endIndex])
        run = result
        return offsets.count
    }

    /// The natural width of the widest line. The font is monospaced, so only the longest line (by bytes) is measured.
    private static func widestLine(_ lines: [Substring], font: DSPlatformFont) -> CGFloat {
        guard let longest = lines.max(by: { $0.utf8.count < $1.utf8.count }) else { return 0 }
        return (String(longest) as NSString).size(withAttributes: [.font: font]).width
    }

    /// Colours the token spans that fall inside one line. Spans are in order and do not overlap, so `cursor` only
    /// moves forward across lines.
    private static func applyTokens(
        to run: inout AttributedString,
        line: Substring,
        lineStart: Int,
        highlights: [CodeHighlight],
        cursor: inout Int,
        base: AttributeContainer
    ) {
        let text = String(line)
        let lineEnd = lineStart + text.utf8.count
        while cursor < highlights.count, Int(highlights[cursor].end) <= lineStart {
            cursor += 1
        }
        var index = cursor
        while index < highlights.count, Int(highlights[index].start) < lineEnd {
            defer { index += 1 }
            let span = highlights[index]
            guard let color = CodeSyntax.color(for: span.token) else { continue }
            let from = max(Int(span.start), lineStart) - lineStart
            let to = min(Int(span.end), lineEnd) - lineStart
            guard from < to,
                  let lower = text.utf8.index(text.utf8.startIndex, offsetBy: from, limitedBy: text.utf8.endIndex),
                  let upper = text.utf8.index(text.utf8.startIndex, offsetBy: to, limitedBy: text.utf8.endIndex),
                  let lowerScalar = lower.samePosition(in: text.unicodeScalars),
                  let upperScalar = upper.samePosition(in: text.unicodeScalars),
                  let range = Range(lowerScalar ..< upperScalar, in: run)
            else { continue }
            run[range][PlatformAttributes.ForegroundColorAttribute.self] = color
        }
    }
}

/// The paragraph styles of a code block: the card's 14pt top padding on the first line, and on the last the bottom
/// padding plus the block gap. With "wrap" on, a line breaks at whitespace and at the zero-width markers CodeWrap
/// puts after `,` and `;` (word wrapping), with continuation lines hanging under the line's own indent
/// (decisions/lead-70-reader-code-blocks.md); with it off a line is clipped at the column and the card scrolls it
/// sideways. The sheet's own cache does not hold them, so the builder keeps them alive for the
/// whole block (RunStyle caches by object identity).
final class CodeParagraphStyles {
    private let base: NSParagraphStyle
    private let wrap: Bool
    private let padding = DS.Metric.codeBlockPaddingV
    private let gap: CGFloat
    private let columnWidth: CGFloat
    private var cache: [Key: NSParagraphStyle] = [:]

    private struct Key: Hashable {
        var first: Bool
        var last: Bool
        var indent: Int
    }

    init(sheet: RenderStyleSheet, wrap: Bool) {
        base = sheet.paragraphStyle(.codeBlock, indent: 0)
        self.wrap = wrap
        gap = sheet.spec(.codeBlock).spaceAfter
        let font = sheet.typography.font(.codeBlock)
        columnWidth = NSAttributedString(string: " ", attributes: [.font: font]).size().width
    }

    func style(first: Bool, last: Bool, line: Substring) -> NSParagraphStyle {
        // Only a wrapping block hangs its continuation lines.
        let indent = wrap ? CodeWrap.indentColumns(of: String(line.prefix(256))) : 0
        let key = Key(first: first, last: last, indent: indent)
        if let style = cache[key] { return style }
        let style = (base.mutableCopy() as? NSMutableParagraphStyle) ?? NSMutableParagraphStyle()
        style.lineBreakMode = wrap ? .byWordWrapping : .byClipping
        style.paragraphSpacingBefore = first ? padding : 0
        style.paragraphSpacing = last ? padding + gap : 0
        if wrap {
            style.headIndent = CGFloat(indent) * columnWidth
        }
        cache[key] = style
        return style
    }
}
