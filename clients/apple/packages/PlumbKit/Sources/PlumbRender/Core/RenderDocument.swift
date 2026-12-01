import Foundation
import PlumbClient

/// A built document, ready to install into NSTextContentStorage (APP_DESIGN §8.5, §10.3). RenderService builds it off
/// the main actor from the RenderPages of documents.render; the main actor only installs it. Pages append in order:
/// the first page builds the document, later pages (RenderPage.next_cursor) append below it, so first paint never
/// waits for the rest.
///
/// Layout contract (decisions/m6b-01-layout-contract.md): one Block per top-level render-tree block, in page order;
/// the installed text is the blocks' `text` concatenated, and each Block's text carries its own trailing paragraph
/// separator. Every run carries `\.plumb.sourceRange`; the SourceMap is derived from those runs when blocks are added.
public struct RenderDocument: Sendable, Hashable {
    /// Identifies what was rendered; with the RenderContext it is the RenderService cache key.
    public struct ID: Sendable, Hashable {
        public var docUID: String
        public var contentOid: String
        public var rendererVersion: String
        /// The index snapshot of the first page (`_meta.snapshot_id`).
        public var snapshotID: String

        public init(docUID: String, contentOid: String, rendererVersion: String, snapshotID: String) {
            self.docUID = docUID
            self.contentOid = contentOid
            self.rendererVersion = rendererVersion
            self.snapshotID = snapshotID
        }

        public init(page: RenderPage) {
            self.init(docUID: page.docUID, contentOid: page.contentOid, rendererVersion: page.rendererVersion, snapshotID: page.meta.snapshotID)
        }
    }

    /// Every block kind of the plumb.v1 render tree (RenderBlockKind), as a closed enum builders switch over.
    public enum BlockKind: Sendable, Hashable {
        case heading
        case paragraph
        case blockquote
        case list
        case callout
        case code
        case mermaid
        case math
        case table
        case thematicBreak
        case details
        case htmlRaw
        case footnoteDefinition
        /// A kind from a newer daemon; the builder shows its source text dimmed (the honest fallback).
        case unrecognized(String)

        /// Every kind this build knows, in catalogue order.
        public static let known: [BlockKind] = [
            .heading, .paragraph, .blockquote, .list, .callout, .code, .mermaid, .math, .table, .thematicBreak, .details, .htmlRaw, .footnoteDefinition,
        ]

        public init(_ kind: RenderBlockKind) {
            switch kind {
            case .heading: self = .heading
            case .paragraph: self = .paragraph
            case .blockquote: self = .blockquote
            case .list: self = .list
            case .callout: self = .callout
            case .code: self = .code
            case .mermaid: self = .mermaid
            case .math: self = .math
            case .table: self = .table
            case .thematicBreak: self = .thematicBreak
            case .details: self = .details
            case .htmlRaw: self = .htmlRaw
            case .footnoteDefinition: self = .footnoteDefinition
            default: self = .unrecognized(kind.rawValue)
            }
        }

        /// The wire kind.
        public var renderBlockKind: RenderBlockKind {
            switch self {
            case .heading: .heading
            case .paragraph: .paragraph
            case .blockquote: .blockquote
            case .list: .list
            case .callout: .callout
            case .code: .code
            case .mermaid: .mermaid
            case .math: .math
            case .table: .table
            case .thematicBreak: .thematicBreak
            case .details: .details
            case .htmlRaw: .htmlRaw
            case .footnoteDefinition: .footnoteDefinition
            case let .unrecognized(raw): RenderBlockKind(rawValue: raw)
            }
        }
    }

    /// One top-level render-tree block, built.
    public struct Block: Sendable, Hashable, Identifiable {
        /// The render-tree block id (overlays, anchors, section diffs and the Thread refer to it).
        public let id: String
        public let kind: BlockKind
        public let sourceRange: SourceRange
        /// Heading titles of the enclosing sections, outermost first.
        public let sectionPath: [String]
        /// The block's runs with their Plumb attributes, ending with the block's paragraph separator.
        public let text: AttributedString
        /// Content drawn by an attachment provider instead of (or next to) text.
        public let attachment: AttachmentDescriptor?
        /// UTF-16 range of `text` inside the whole document (what NSTextContentStorage counts in).
        public internal(set) var renderedRange: Range<Int>

        public init(
            id: String,
            kind: BlockKind,
            sourceRange: SourceRange,
            sectionPath: [String],
            text: AttributedString,
            attachment: AttachmentDescriptor? = nil
        ) {
            self.id = id
            self.kind = kind
            self.sourceRange = sourceRange
            self.sectionPath = sectionPath
            self.text = text
            self.attachment = attachment
            renderedRange = 0 ..< 0
        }
    }

    /// What the first page says about the whole document.
    public struct Meta: Sendable, Hashable {
        public var frontmatter: RenderFrontmatter?
        /// Top-level blocks in the whole document (every page repeats it).
        public var totalBlocks: Int
        /// The first page's result meta (snapshot, generation, indexed at, stale).
        public var result: ResultMeta

        public init(frontmatter: RenderFrontmatter?, totalBlocks: Int, result: ResultMeta) {
            self.frontmatter = frontmatter
            self.totalBlocks = totalBlocks
            self.result = result
        }
    }

    public let id: ID
    public let meta: Meta
    public let anchors: AnchorTable
    public private(set) var blocks: [Block]
    public private(set) var sourceMap: SourceMap
    /// The cursor for the next documents.render page; nil once the last page is appended.
    public private(set) var nextCursor: String?
    /// UTF-16 length of the installed text so far.
    public private(set) var renderedLength: Int
    private var indexByBlockID: [String: Int]

    /// Builds the document from its first page and that page's built blocks (one per page block, same order).
    public init(firstPage page: RenderPage, blocks: [Block]) throws(RenderDocumentError) {
        id = ID(page: page)
        meta = Meta(frontmatter: page.frontmatter, totalBlocks: Int(page.totalBlocks), result: page.meta)
        anchors = AnchorTable(page.anchors)
        self.blocks = []
        sourceMap = SourceMap()
        nextCursor = nil
        renderedLength = 0
        indexByBlockID = [:]
        try add(page: page, blocks: blocks)
    }

    /// Appends the next page (fetched with `nextCursor`) and its built blocks.
    public mutating func append(page: RenderPage, blocks: [Block]) throws(RenderDocumentError) {
        guard nextCursor != nil else { throw .complete }
        guard page.docUID == id.docUID, page.contentOid == id.contentOid, page.rendererVersion == id.rendererVersion else {
            throw .pageMismatch(expected: id, docUID: page.docUID, contentOid: page.contentOid)
        }
        try add(page: page, blocks: blocks)
    }

    /// True once every page is appended.
    public var isComplete: Bool { nextCursor == nil }

    public func block(id blockID: String) -> Block? {
        indexByBlockID[blockID].map { blocks[$0] }
    }

    /// The top-level block an overlay sits in. The daemon names the innermost block (a list item's or a quote's
    /// paragraph); only top-level blocks exist here and the installed runs carry their ids, so an inner id falls back
    /// to the top-level block whose source span holds the overlay's start.
    public func block(for overlay: RenderOverlay) -> Block? {
        if let blockID = overlay.blockID, let block = block(id: blockID) {
            return block
        }
        return block(containingSourceOffset: overlay.sourceRange.lowerBound)
    }

    /// The top-level block whose UTF-8 source span holds `offset` (binary search; blocks are in source order).
    public func block(containingSourceOffset offset: Int) -> Block? {
        var low = 0, high = blocks.count
        while low < high {
            let mid = (low + high) / 2
            if Int(blocks[mid].sourceRange.endOffset) <= offset {
                low = mid + 1
            } else {
                high = mid
            }
        }
        guard low < blocks.count, Int(blocks[low].sourceRange.startOffset) <= offset else {
            return nil
        }
        return blocks[low]
    }

    /// The block an anchor slug points at, once its page is appended.
    public func block(anchor slug: String) -> Block? {
        anchors.blockID(for: slug).flatMap { block(id: $0) }
    }

    /// The installed (UTF-16) offset of a UTF-8 source offset; see SourceMap.
    public func renderedOffset(forSourceOffset offset: Int) -> Int? {
        sourceMap.renderedOffset(forSourceOffset: offset)
    }

    /// The installed (UTF-16) range covering a source span, for overlays and search hits.
    public func renderedRange(for range: SourceRange) -> Range<Int>? {
        sourceMap.renderedRange(forSource: Int(range.startOffset) ..< Int(range.endOffset))
    }

    private mutating func add(page: RenderPage, blocks newBlocks: [Block]) throws(RenderDocumentError) {
        let expected = page.blocks.map(\.id)
        let got = newBlocks.map(\.id)
        guard expected == got else { throw .blocksDoNotMatchPage(expected: expected, got: got) }
        var segments: [SourceMap.Segment] = []
        for var block in newBlocks {
            guard indexByBlockID[block.id] == nil else { throw .duplicateBlock(block.id) }
            let start = renderedLength
            let length = SourceMap.collectSegments(of: block.text, startingAt: start, into: &segments)
            block.renderedRange = start ..< start + length
            renderedLength += length
            indexByBlockID[block.id] = blocks.count
            blocks.append(block)
        }
        sourceMap.append(segments)
        nextCursor = page.nextCursor
    }
}

/// Why a page could not be added.
public enum RenderDocumentError: Error, Sendable, Equatable {
    /// The page belongs to another document, content or renderer version (refetch from the first page).
    case pageMismatch(expected: RenderDocument.ID, docUID: String, contentOid: String)
    /// The document already has its last page.
    case complete
    /// The built blocks are not the page's blocks one to one, in order.
    case blocksDoNotMatchPage(expected: [String], got: [String])
    /// A block id appeared twice.
    case duplicateBlock(String)
}

/// Every anchor of the document (the first page carries all of them): slug -> block id.
public struct AnchorTable: Sendable, Hashable {
    public let anchors: [RenderAnchor]
    private let bySlug: [String: String]

    public init(_ anchors: [RenderAnchor]) {
        self.anchors = anchors
        var map: [String: String] = [:]
        for anchor in anchors where map[anchor.slug] == nil {
            map[anchor.slug] = anchor.blockID
        }
        bySlug = map
    }

    public func blockID(for slug: String) -> String? {
        bySlug[slug]
    }
}

/// Maps UTF-8 source offsets (the wire's unit) to UTF-16 offsets of the installed text (TextKit's unit) and back,
/// per decisions/m6a-01-render-tree.md: one sorted table of runs, converting inside a run only, never walking from
/// the file start. Runs come from `\.plumb.sourceRange`; render-tree text inlines never overlap in the source, so
/// neither do the segments.
public struct SourceMap: Sendable, Hashable {
    /// One run of installed text and the source span it came from.
    public struct Segment: Sendable, Hashable {
        /// UTF-8 byte offsets into the raw file.
        public let source: Range<Int>
        /// UTF-16 offsets into the installed text.
        public let rendered: Range<Int>
        /// The run's text is the source text itself (same UTF-8 length), so offsets inside it map exactly. Other runs
        /// (decoded entities, inline code without its backticks) map to their start or end.
        public let verbatim: Bool
        /// The run's text, kept only for verbatim runs whose UTF-8 and UTF-16 lengths differ (non-ASCII).
        let text: String?

        func renderedOffset(forSource offset: Int, roundingUp: Bool) -> Int {
            guard verbatim else { return roundingUp || offset >= source.upperBound ? rendered.upperBound : rendered.lowerBound }
            let delta = offset - source.lowerBound
            guard let text else { return rendered.lowerBound + delta }
            var bytes = 0
            var units = 0
            for scalar in text.unicodeScalars {
                if bytes >= delta {
                    break
                }
                let next = bytes + scalar.utf8.count
                if next > delta, !roundingUp {
                    break
                }
                bytes = next
                units += scalar.utf16.count
            }
            return rendered.lowerBound + units
        }

        func sourceOffset(forRendered offset: Int) -> Int {
            guard verbatim else { return source.lowerBound }
            let delta = offset - rendered.lowerBound
            guard let text else { return source.lowerBound + delta }
            var bytes = 0
            var units = 0
            for scalar in text.unicodeScalars {
                let next = units + scalar.utf16.count
                if next > delta {
                    break
                }
                units = next
                bytes += scalar.utf8.count
            }
            return source.lowerBound + bytes
        }
    }

    /// In installed-text order.
    public private(set) var segments: [Segment] = []
    /// Indices into `segments`, ordered by source start.
    private var bySource: [Int] = []

    public init() {}

    /// The installed offset of a source offset. Inside a verbatim run it is exact (rounded down to a scalar); inside
    /// another run it is the run's start; in source the installed text does not show (markup such as `**`) it is
    /// the start of the next run. Nil past the last run.
    public func renderedOffset(forSourceOffset offset: Int) -> Int? {
        if let segment = segment(containingSource: offset) {
            return segment.renderedOffset(forSource: offset, roundingUp: false)
        }
        return firstSegment(startingAtOrAfterSource: offset)?.rendered.lowerBound
    }

    /// The installed range covering a source range: from the first run at or after its start to the end of the last
    /// run at or before its end. Nil when no installed text lies inside it.
    public func renderedRange(forSource range: Range<Int>) -> Range<Int>? {
        guard !range.isEmpty else { return nil }
        let lower: Int? = if let segment = segment(containingSource: range.lowerBound) {
            segment.renderedOffset(forSource: range.lowerBound, roundingUp: false)
        } else {
            firstSegment(startingAtOrAfterSource: range.lowerBound)?.rendered.lowerBound
        }
        let upper: Int? = if let segment = segment(containingSource: range.upperBound - 1) {
            segment.renderedOffset(forSource: range.upperBound, roundingUp: true)
        } else {
            lastSegment(endingAtOrBeforeSource: range.upperBound)?.rendered.upperBound
        }
        guard let lower, let upper, lower < upper else { return nil }
        return lower ..< upper
    }

    /// The source offset of an installed offset (reading position, selection). Nil outside every run, for example on
    /// a paragraph separator or an attachment character.
    public func sourceOffset(forRenderedOffset offset: Int) -> Int? {
        var low = 0
        var high = segments.count
        while low < high {
            let mid = (low + high) / 2
            if segments[mid].rendered.upperBound <= offset {
                low = mid + 1
            } else {
                high = mid
            }
        }
        guard low < segments.count, segments[low].rendered.contains(offset) else { return nil }
        return segments[low].sourceOffset(forRendered: offset)
    }

    mutating func append(_ new: [Segment]) {
        guard !new.isEmpty else { return }
        let firstNew = segments.count
        segments.append(contentsOf: new)
        let added = (firstNew ..< segments.count).sorted(by: sourceOrder)
        // Pages arrive in source order, so the new runs nearly always belong after every earlier one: then the index
        // list only grows at its end. Otherwise the two sorted lists are merged. Either way it is linear in the new
        // runs, not a re-sort of the whole document on every page (ENG-21).
        guard let last = bySource.last, let first = added.first, sourceOrder(first, last) else {
            bySource.append(contentsOf: added)
            return
        }
        var merged: [Int] = []
        merged.reserveCapacity(bySource.count + added.count)
        var left = 0, right = 0
        while left < bySource.count, right < added.count {
            if sourceOrder(added[right], bySource[left]) {
                merged.append(added[right]); right += 1
            } else {
                merged.append(bySource[left]); left += 1
            }
        }
        merged.append(contentsOf: bySource[left...])
        merged.append(contentsOf: added[right...])
        bySource = merged
    }

    /// Source start, then installed order.
    private func sourceOrder(_ lhs: Int, _ rhs: Int) -> Bool {
        segments[lhs].source.lowerBound != segments[rhs].source.lowerBound
            ? segments[lhs].source.lowerBound < segments[rhs].source.lowerBound
            : lhs < rhs
    }

    /// Number of runs whose source starts at or before `offset`.
    private func countStarting(atOrBefore offset: Int) -> Int {
        var low = 0
        var high = bySource.count
        while low < high {
            let mid = (low + high) / 2
            if segments[bySource[mid]].source.lowerBound <= offset {
                low = mid + 1
            } else {
                high = mid
            }
        }
        return low
    }

    private func segment(containingSource offset: Int) -> Segment? {
        let count = countStarting(atOrBefore: offset)
        guard count > 0 else { return nil }
        let segment = segments[bySource[count - 1]]
        return segment.source.contains(offset) ? segment : nil
    }

    private func firstSegment(startingAtOrAfterSource offset: Int) -> Segment? {
        let count = countStarting(atOrBefore: offset - 1)
        return count < bySource.count ? segments[bySource[count]] : nil
    }

    private func lastSegment(endingAtOrBeforeSource offset: Int) -> Segment? {
        let count = countStarting(atOrBefore: offset - 1)
        guard count > 0 else { return nil }
        let segment = segments[bySource[count - 1]]
        return segment.source.upperBound <= offset ? segment : nil
    }

    /// Appends one segment per run of `text` with a source range (runs that differ only in other attributes are one
    /// run here); returns the text's UTF-16 length.
    static func collectSegments(of text: AttributedString, startingAt start: Int, into segments: inout [Segment]) -> Int {
        var offset = start
        for (value, range) in text.runs[AttributeScopes.PlumbAttributes.SourceRangeAttribute.self] {
            let string = String(text[range].characters)
            let units = string.utf16.count
            if let value, units > 0 {
                let source = Int(value.startOffset) ..< max(Int(value.startOffset), Int(value.endOffset))
                let bytes = string.utf8.count
                let verbatim = bytes == source.count
                segments.append(Segment(
                    source: source,
                    rendered: offset ..< offset + units,
                    verbatim: verbatim,
                    text: verbatim && bytes != units ? string : nil
                ))
            }
            offset += units
        }
        return offset - start
    }
}
