import Foundation
import PlumbClient
import PlumbDesign
import Synchronization

/// What the render tree says about one code block, kept for the parts that draw or act outside the text: the
/// background decoration (language label, line numbers, which line a fragment is) and the copy button (the exact
/// source text). Filled by CodeBlockExtension while it builds the block.
public struct CodeBlockInfo: Sendable, Hashable {
    public var blockID: String
    /// The info string's language, lower case; empty when none or unknown.
    public var language: String
    /// The block's code exactly as the render tree holds it (what Copy puts on the pasteboard).
    public var source: String
    /// The formatted view is showing (the block's text is then the pretty-printed JSON, not the source).
    public var formatted: Bool = false
    /// The block is JSON that parses: the As written / Formatted switch and "Copy formatted" are offered.
    public var canFormat: Bool = false
    /// The pretty-printed text, for "Copy formatted".
    public var formattedSource: String?
    /// The widest line's natural width in points when the block scrolls sideways (wrap off); nil while it wraps.
    public var contentWidth: CGFloat?
    /// Where each line starts in the block's installed text (UTF-16, relative to the block's first character).
    public var lineStarts: [Int]
    /// Whether the render tree carried token spans for it.
    public var highlighted: Bool
    /// The space after the card (the block gap), which the last line's paragraph spacing holds after the padding.
    public var gap: CGFloat
    /// The code line height the block is laid out with (scaled with the base size).
    public var lineHeight: CGFloat

    public var lineCount: Int { lineStarts.count }

    /// The 0-based line holding a block-relative UTF-16 offset (the last line for an offset past the end).
    public func line(atRelativeOffset offset: Int) -> Int {
        var low = 0, high = lineStarts.count
        while high - low > 1 {
            let mid = (low + high) / 2
            if lineStarts[mid] <= offset {
                low = mid
            } else {
                high = mid
            }
        }
        return low
    }
}

/// What the reader asks of its host from a code block: the host (the ReaderSession) rebuilds the document with it.
public enum CodeAction: Sendable, Equatable {
    /// Show one JSON block pretty-printed (true) or as written (false).
    case setFormatted(blockID: String, formatted: Bool)
    /// Wrap long code lines (true) or scroll them sideways (false), for every code block.
    case setWrap(Bool)
}

/// The reader state the decoration and the hover controls need and a Sendable value cannot hold: the installed
/// document (to place a block in the installed text) and the current overlays. The reader view supplies it.
public struct CodeHostSnapshot: Sendable {
    public var document: RenderDocument?
    public var overlays: [RenderOverlay]

    public init(document: RenderDocument?, overlays: [RenderOverlay]) {
        self.document = document
        self.overlays = overlays
    }
}

/// Shared between CodeBlockExtension (writes while building, off the main actor), CodeBackgroundDecoration (reads
/// while drawing) and CodeBlockPresenter (reads on hover and copy).
public final class CodeBlockCatalog: Sendable {
    public typealias Host = @MainActor @Sendable () -> CodeHostSnapshot

    private struct State {
        var blocks: [String: CodeBlockInfo] = [:]
        /// How far each block is scrolled sideways, in points.
        var scrolls: [String: CGFloat] = [:]
        var host: Host?
    }

    private let state = Mutex(State())

    public init() {}

    public func info(for blockID: String) -> CodeBlockInfo? {
        state.withLock { $0.blocks[blockID] }
    }

    public func scroll(for blockID: String) -> CGFloat {
        state.withLock { $0.scrolls[blockID] ?? 0 }
    }

    public func setScroll(_ x: CGFloat, for blockID: String) {
        state.withLock { $0.scrolls[blockID] = x }
    }

    func record(_ info: CodeBlockInfo) {
        state.withLock { $0.blocks[info.blockID] = info }
    }

    /// The reader state source; set when a presenter attaches to a reader.
    func setHost(_ host: Host?) {
        state.withLock { $0.host = host }
    }

    @MainActor var hostSnapshot: CodeHostSnapshot? {
        state.withLock { $0.host }?()
    }

    /// Line numbers show when a claim, a finding or a living reference (the evidence kinds) points into the block,
    /// matched by block id or by an overlapping source span. Search hits and diff tints never turn them on.
    public static func showsLineNumbers(blockID: String, blockRange: Range<Int>?, overlays: [RenderOverlay]) -> Bool {
        overlays.contains { overlay in
            switch overlay.kind {
            case .claim, .finding, .reference:
                if let id = overlay.blockID {
                    return id == blockID
                }
                guard let blockRange else { return false }
                return overlay.sourceRange.overlaps(blockRange)
            case .searchHit, .diffHighlight:
                return false
            }
        }
    }
}

/// Token classes of the render tree mapped to Color.ds.syntax.* (APP_DESIGN §5.4.9).
public enum CodeSyntax {
    /// The colour of a token class; nil for plain and for classes this build does not know (the run keeps
    /// reader.text), which is how a newer daemon's extra classes degrade.
    public static func color(for token: SyntaxToken) -> DSPlatformColor? {
        let colors = DSPlatformColor.ds
        switch token {
        case .keyword: return colors.syntaxKeyword
        case .string: return colors.syntaxString
        case .number: return colors.syntaxNumber
        case .comment: return colors.syntaxComment
        case .type: return colors.syntaxType
        case .function: return colors.syntaxFunction
        case .property: return colors.syntaxProperty
        default: return nil
        }
    }
}

/// The code text split into lines the way the block lays them out: one paragraph per line.
enum CodeLines {
    /// The lines of a code block's text. The terminating newline ends the last line instead of starting another;
    /// empty text is one empty line, so the block still has a paragraph to draw its background in.
    static func split(_ text: String) -> [Substring] {
        var body = Substring(text)
        if body.hasSuffix("\n") {
            body = body.dropLast()
        }
        return body.split(separator: "\n", omittingEmptySubsequences: false)
    }
}

/// The geometry of the code background, relative to the text column's left edge (x = 0).
struct CodeGeometry {
    static let cornerRadius: CGFloat = 10
    static let languageInset: CGFloat = 12
    static let languageTop: CGFloat = 5

    /// How far the card reaches left and right of the column: out to the wide measure, never less than the 16pt
    /// padding, and with line numbers at least the gutter.
    static func reach(column: CGRect, wide: CGRect, gutterWidth: CGFloat, numbers: Bool) -> (left: CGFloat, right: CGFloat) {
        let padding = DS.Metric.codeBlockPaddingH
        return (max(column.minX - wide.minX, numbers ? gutterWidth : padding, padding), max(wide.maxX - column.maxX, padding))
    }
}
