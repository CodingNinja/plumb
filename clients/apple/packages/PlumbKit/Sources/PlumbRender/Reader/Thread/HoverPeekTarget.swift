import Foundation
import PlumbClient

/// What a hover is over (APP_DESIGN 4.5.9): a living reference to code, an internal document link, or a footnote
/// marker. Only references that resolve get a peek; a broken or external one has nothing to show.
enum PeekTarget: Equatable, Sendable {
    case code(path: String?, symbol: String?, line: Int?)
    case document(docUID: String)
    case footnote(label: String, blockID: String)

    /// The footnote marker's link target reads `[^label]` and carries the definition block as its anchor.
    static func resolve(_ link: LinkTarget) -> PeekTarget? {
        let resolution = link.resolution
        if link.rawTarget.hasPrefix("[^"), link.rawTarget.hasSuffix("]"), let blockID = resolution.anchor {
            let label = String(link.rawTarget.dropFirst(2).dropLast())
            return .footnote(label: label, blockID: blockID)
        }
        guard link.kind != .image, link.livingReference == .resolved else { return nil }
        if let docUID = resolution.docUID {
            return .document(docUID: docUID)
        }
        if resolution.path != nil || resolution.symbol != nil {
            return .code(path: resolution.path, symbol: resolution.symbol, line: resolution.line.map(Int.init))
        }
        return nil
    }

    /// The lines a peek of `line` asks for: two above, nine below (a screenful of context, bounded).
    static func lineRange(around line: Int) -> LineRange {
        LineRange(start: Int64(max(1, line - 2)), end: Int64(max(1, line - 2) + 11))
    }
}

/// The reference under a point of the installed text: its target and the UTF-16 range of the run it covers.
struct PeekHit: Equatable, Sendable {
    var target: LinkTarget
    /// UTF-16 range in the whole installed text.
    var range: Range<Int>

    /// The link run at a rendered (UTF-16) offset, or nil. Adjacent runs of one link (bold inside a link) are one hit.
    static func at(renderedOffset offset: Int, in document: RenderDocument) -> PeekHit? {
        guard let index = blockIndex(containing: offset, in: document) else { return nil }
        return hits(of: document.blocks[index]).first { $0.range.contains(offset) }
    }

    /// Every link run of the blocks that overlap `range` (rendered UTF-16 offsets), in text order. A run that starts
    /// before or ends after `range` is returned whole. Cursor rects and tooltips use it for the visible text only.
    static func hits(in document: RenderDocument, overlapping range: Range<Int>) -> [PeekHit] {
        let blocks = document.blocks
        var low = 0
        var high = blocks.count
        while low < high {
            let mid = (low + high) / 2
            if blocks[mid].renderedRange.upperBound <= range.lowerBound { low = mid + 1 } else { high = mid }
        }
        var result: [PeekHit] = []
        var index = low
        while index < blocks.count, blocks[index].renderedRange.lowerBound < range.upperBound {
            result += hits(of: blocks[index])
            index += 1
        }
        return result
    }

    private static func hits(of block: RenderDocument.Block) -> [PeekHit] {
        var segments: [PeekHit] = []
        var position = block.renderedRange.lowerBound
        for run in block.text.runs {
            let length = String(block.text[run.range].characters).utf16.count
            defer { position += length }
            guard let target = run[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self] else { continue }
            if let last = segments.last, last.target == target, last.range.upperBound == position {
                segments[segments.count - 1].range = last.range.lowerBound ..< position + length
            } else {
                segments.append(PeekHit(target: target, range: position ..< position + length))
            }
        }
        return segments
    }

    private static func blockIndex(containing offset: Int, in document: RenderDocument) -> Int? {
        let blocks = document.blocks
        var low = 0
        var high = blocks.count - 1
        while low <= high {
            let mid = (low + high) / 2
            let range = blocks[mid].renderedRange
            if offset < range.lowerBound {
                high = mid - 1
            } else if offset >= range.upperBound {
                low = mid + 1
            } else {
                return mid
            }
        }
        return nil
    }
}
