import Foundation
import PlumbClient

/// Turns an evidence target (source lines) into text the reader can mark: first the UTF-8 byte range of the lines in
/// the raw file (from documents.source), then the UTF-16 range of the installed text, through the document's
/// SourceMap (the render tree's source ranges: AM1 7). Pure: nothing here touches a view.
public enum EvidenceSpan {
    /// The byte range of the target's lines, trimmed of the blanks around the first and last non-blank line (a
    /// finding that points at lines highlights their text, not their indentation or empty lines). Nil when any line
    /// is missing from `lines` (the file has fewer lines than the finding remembers) or all of them are blank.
    public static func sourceRange(for target: EvidenceTarget, lines: [SourceLine]) -> Range<Int>? {
        let wanted = evidenceLines(for: target, in: lines)
        guard wanted.count == target.lineEnd - target.lineStart + 1 else { return nil }
        let filled = wanted.filter { !isBlank($0.text) }
        guard let first = filled.first, let last = filled.last else { return nil }
        let lower = Int(first.startOffset) + leadingBlankBytes(first.text)
        let upper = Int(last.startOffset) + last.text.utf8.count - trailingBlankBytes(last.text)
        return lower < upper ? lower ..< upper : nil
    }

    /// The installed (UTF-16) range of `source` in `document`. Inline formatting (`**`, links, entities) is handled by
    /// the SourceMap: markup that is not shown falls outside the range. A code block is mapped line by line (its text
    /// is one run, so the SourceMap alone would give the whole block). Nil when no installed text lies inside it,
    /// which is also how a document that does not hold the lines yet (pages still arriving) answers.
    public static func renderedRange(for source: Range<Int>, lines: [SourceLine], in document: RenderDocument) -> Range<Int>? {
        if let code = codeRange(for: source, lines: lines, in: document) {
            return code
        }
        return document.sourceMap.renderedRange(forSource: source)
    }

    /// The nearest heading at or before `line` (1-based), as the block to open at when the evidence does not map.
    public static func nearestHeading(toLine line: Int, in document: RenderDocument) -> RenderDocument.Block? {
        document.blocks.last { $0.kind == .heading && Int($0.sourceRange.startLine) <= line }
            ?? document.blocks.first { $0.kind == .heading }
    }

    // MARK: Code blocks

    private static func codeRange(for source: Range<Int>, lines: [SourceLine], in document: RenderDocument) -> Range<Int>? {
        guard let block = document.block(containingSourceOffset: source.lowerBound), block.kind == .code,
              source.upperBound <= Int(block.sourceRange.endOffset)
        else {
            return nil
        }
        let touched = lines.filter { line in
            let start = Int(line.startOffset)
            return !isBlank(line.text) && start < source.upperBound && start + line.text.utf8.count > source.lowerBound
        }.sorted { $0.number < $1.number }
        guard let first = touched.first, let last = touched.last else { return nil }
        let text = String(block.text.characters)
        let rendered = lineRanges(of: text)
        let startLine = Int(block.sourceRange.startLine)
        // A fenced block's first source line is the fence; an indented one starts on its first code line.
        for fence in [1, 0] {
            let firstIndex = Int(first.number) - startLine - fence
            let lastIndex = Int(last.number) - startLine - fence
            guard firstIndex >= 0, lastIndex < rendered.count,
                  text.slice(rendered[firstIndex]) == first.text, text.slice(rendered[lastIndex]) == last.text
            else {
                continue
            }
            let lower = rendered[firstIndex].lowerBound + leadingBlankUnits(first.text)
            let upper = rendered[lastIndex].upperBound - trailingBlankUnits(last.text)
            guard lower < upper else { return nil }
            return block.renderedRange.lowerBound + lower ..< block.renderedRange.lowerBound + upper
        }
        return nil
    }

    /// The UTF-16 ranges of a text's lines, without their terminators.
    private static func lineRanges(of text: String) -> [Range<Int>] {
        var ranges: [Range<Int>] = []
        var start = 0
        var offset = 0
        for unit in text.utf16 {
            offset += 1
            if unit == 0x0A {
                ranges.append(start ..< offset - 1)
                start = offset
            }
        }
        if start < offset {
            ranges.append(start ..< offset)
        }
        return ranges
    }

    // MARK: Lines and blanks

    private static func evidenceLines(for target: EvidenceTarget, in lines: [SourceLine]) -> [SourceLine] {
        lines.filter { Int($0.number) >= target.lineStart && Int($0.number) <= target.lineEnd }.sorted { $0.number < $1.number }
    }

    private static func isBlank(_ text: String) -> Bool {
        text.unicodeScalars.allSatisfy(isBlank)
    }

    private static func isBlank(_ scalar: Unicode.Scalar) -> Bool {
        scalar == " " || scalar == "\t" || scalar == "\r"
    }

    private static func leadingBlankBytes(_ text: String) -> Int {
        text.unicodeScalars.prefix(while: isBlank).reduce(0) { $0 + $1.utf8.count }
    }

    private static func trailingBlankBytes(_ text: String) -> Int {
        text.unicodeScalars.reversed().prefix(while: isBlank).reduce(0) { $0 + $1.utf8.count }
    }

    private static func leadingBlankUnits(_ text: String) -> Int {
        text.unicodeScalars.prefix(while: isBlank).reduce(0) { $0 + $1.utf16.count }
    }

    private static func trailingBlankUnits(_ text: String) -> Int {
        text.unicodeScalars.reversed().prefix(while: isBlank).reduce(0) { $0 + $1.utf16.count }
    }
}

private extension String {
    /// The text at UTF-16 offsets.
    func slice(_ range: Range<Int>) -> String {
        let units = Array(utf16)
        return String(decoding: units[range], as: UTF16.self)
    }
}
