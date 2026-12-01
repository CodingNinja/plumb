import CoreGraphics
import Foundation
import PlumbDesign

/// What the reader's 28pt gutter draws for one overlay (APP_DESIGN §4.5.9, §5.7.6): a claim marker in its state, a
/// FindingDot in its severity, or a FindingDot for a living reference whose target no longer exists (§4.5.9 line
/// 939). Search hits, diff highlights and resolved references draw nothing in the gutter.
public enum GutterMarkerKind: Sendable, Hashable {
    case claim(DSClaimState)
    case finding(DSSeverity)
    case brokenReference

    /// A broken reference's FindingDot draws in `signal.act`, the tone of a high-severity finding.
    public static let brokenReferenceSeverity: DSSeverity = .high

    public init?(_ overlay: RenderOverlay) {
        switch overlay.state {
        case let .claim(state): self = .claim(state)
        case let .finding(severity): self = .finding(severity)
        case .reference(.broken): self = .brokenReference
        case .reference, .searchHit, .diffHighlight: return nil
        }
    }

    /// The marker's spoken label (VoiceOver and the navigation announcement).
    @MainActor public func spokenLabel(reason: String?) -> String {
        switch self {
        case let .claim(state): state.spokenLabel(reason: reason)
        case let .finding(severity): FindingDot.spokenLabel(severity, reason: reason)
        case .brokenReference: FindingDot.spokenLabel(Self.brokenReferenceSeverity, reason: reason)
        }
    }
}

/// Which overlays the reader shows with AI turned off (APP_DESIGN §4.5.24: no ✦ pins; deterministic claim pins are
/// unchanged). Only hypothesis content goes: AI-extracted claims and anything whose basis is an AI interpretation.
public struct GutterAIFilter: Sendable, Hashable {
    public var aiEnabled: Bool

    public init(aiEnabled: Bool) {
        self.aiEnabled = aiEnabled
    }

    public func admits(_ overlay: RenderOverlay) -> Bool {
        aiEnabled || !Self.isHypothesis(overlay)
    }

    public static func isHypothesis(_ overlay: RenderOverlay) -> Bool {
        // Only the basis says whether AI produced it. "Not checked yet" (`aiUnchecked`) is a deterministic state, so
        // a claim in it stays when AI is off unless its basis is an AI interpretation (audit RDR-10).
        switch overlay.state {
        case .claim, .finding: overlay.basis == .hypothesis
        case .reference, .searchHit, .diffHighlight: false
        }
    }
}

/// One laid-out line of a paragraph, as the gutter sees it: its UTF-16 range in the paragraph's text, its
/// typographic bounds in the layout fragment's coordinates, and the y the markers centre on (the text's optical
/// middle: the baseline minus half the cap height).
public struct GutterLine: Sendable, Hashable {
    public var characterRange: Range<Int>
    public var bounds: CGRect
    public var markerMidY: CGFloat

    public init(characterRange: Range<Int>, bounds: CGRect, markerMidY: CGFloat) {
        self.characterRange = characterRange
        self.bounds = bounds
        self.markerMidY = markerMidY
    }
}

/// An overlay with a gutter marker, placed in its paragraph: `start` is the UTF-16 offset in the paragraph's text
/// where its installed range begins (0 for block-level overlays with no installed range).
public struct GutterItem: Sendable, Hashable {
    public var overlay: RenderOverlay
    public var kind: GutterMarkerKind
    public var start: Int

    public init(overlay: RenderOverlay, kind: GutterMarkerKind, start: Int) {
        self.overlay = overlay
        self.kind = kind
        self.start = start
    }
}

/// The markers of the sentences that begin on one line: at most three markers, then "+n" below them
/// (§5.7.6, the same split as ClaimMarkerStack).
public struct GutterGroup: Sendable, Hashable {
    /// The line the group's sentences begin on.
    public var lineIndex: Int
    /// Every item of the group, in source order; the first `markerRects.count` are drawn as markers.
    public var items: [GutterItem]
    public var markerRects: [CGRect]
    /// Where "+n" draws, when more than three markers share the line.
    public var moreRect: CGRect?

    public var shownItems: ArraySlice<GutterItem> { items.prefix(markerRects.count) }
    public var hiddenItems: ArraySlice<GutterItem> { items.dropFirst(markerRects.count) }
    public var hiddenCount: Int { items.count - markerRects.count }

    /// Everything the group draws.
    public var bounds: CGRect {
        let rects = markerRects + (moreRect.map { [$0] } ?? [])
        return rects.dropFirst().reduce(rects.first ?? .null) { $0.union($1) }
    }
}

/// Gutter geometry, platform-neutral so the iOS reader (M10) lays out the same pins. Markers are 8pt, centred on
/// the first line of the sentence they belong to (§5.7.6), in a row right-aligned 2pt short of the text column so
/// they never touch the text; three markers fill the 28pt gutter exactly. "+n" sits right-aligned under the row.
@MainActor
public enum GutterLayout {
    public static let markerSide: CGFloat = DS.Metric.gutterMarker
    /// The gap between the marker row and the text column.
    public static let textInset: CGFloat = DS.Space.xxs
    /// The gap between the marker row and "+n" below it.
    public static let moreGap: CGFloat = DS.Space.xxs

    /// The space between markers: what the gutter has left once three markers and the inset are in, so the row
    /// always fits (1pt at the 28pt gutter).
    public static func markerSpacing(gutterWidth: CGFloat) -> CGFloat {
        let limit = CGFloat(ClaimMarkerStack.limit)
        return max(0, (gutterWidth - textInset - limit * markerSide) / (limit - 1))
    }

    /// The y a line's marker row is centred on. A text line centres on the first line's cap height; a block attachment
    /// (a table, a diagram) sits on the baseline of its own line, so the baseline is the bottom of the block and a pin
    /// centred there would land on its last row. Its pins go to the top instead, level with the block's first row.
    public static func markerMidY(top: CGFloat, baseline: CGFloat, capHeight: CGFloat, isBlockAttachment: Bool) -> CGFloat {
        isBlockAttachment ? top + blockTopInset + capHeight : baseline - capHeight / 2
    }

    /// Roughly the first row's padding above its text: where a block attachment's pins start below its top edge.
    static let blockTopInset: CGFloat = TableMetrics.verticalPadding

    /// The UTF-16 offsets where the paragraph's sentences begin (always including 0).
    public static func sentenceStarts(in text: String) -> [Int] {
        let string = text as NSString
        var starts: [Int] = [0]
        string.enumerateSubstrings(in: NSRange(location: 0, length: string.length), options: [.bySentences, .substringNotRequired]) { _, range, _, _ in
            if range.location > 0 {
                starts.append(range.location)
            }
        }
        return starts
    }

    /// The start of the sentence holding `offset`.
    public static func sentenceStart(of offset: Int, in starts: [Int]) -> Int {
        starts.last { $0 <= offset } ?? 0
    }

    /// The index of the line holding `offset` (the last line for offsets past the end).
    public static func lineIndex(of offset: Int, in lines: [GutterLine]) -> Int? {
        guard !lines.isEmpty else {
            return nil
        }
        return lines.firstIndex { $0.characterRange.contains(offset) } ?? lines.lastIndex { $0.characterRange.lowerBound <= offset } ?? 0
    }

    /// Groups the items by the line their sentence begins on and places their markers in `gutter` (the fragment's
    /// gutter rect). `moreSize` measures "+n" for a hidden count.
    public static func groups(
        items: [GutterItem],
        sentenceStarts: [Int],
        lines: [GutterLine],
        gutter: CGRect,
        moreSize: (Int) -> CGSize
    ) -> [GutterGroup] {
        var byLine: [Int: [GutterItem]] = [:]
        for item in items {
            let start = sentenceStart(of: item.start, in: sentenceStarts)
            guard let line = lineIndex(of: start, in: lines) else {
                continue
            }
            byLine[line, default: []].append(item)
        }
        return byLine.keys.sorted().map { line in
            let ordered = (byLine[line] ?? []).enumerated().sorted { lhs, rhs in
                lhs.element.start == rhs.element.start ? lhs.offset < rhs.offset : lhs.element.start < rhs.element.start
            }.map(\.element)
            return place(ordered, line: line, midY: lines[line].markerMidY, gutter: gutter, moreSize: moreSize)
        }
    }

    static func place(_ items: [GutterItem], line: Int, midY: CGFloat, gutter: CGRect, moreSize: (Int) -> CGSize) -> GutterGroup {
        let split = ClaimMarkerStack.split(count: items.count)
        let spacing = markerSpacing(gutterWidth: gutter.width)
        let right = gutter.maxX - textInset
        let top = (midY - markerSide / 2).rounded()
        let rects = (0 ..< split.shown).map { index in
            let fromRight = CGFloat(split.shown - index)
            let x = right - fromRight * markerSide - (fromRight - 1) * spacing
            return CGRect(x: x.rounded(.down), y: top, width: markerSide, height: markerSide)
        }
        var more: CGRect?
        if split.more > 0 {
            let size = moreSize(split.more)
            more = CGRect(x: (right - size.width).rounded(.down), y: top + markerSide + moreGap, width: size.width.rounded(.up), height: size.height.rounded(.up))
        }
        return GutterGroup(lineIndex: line, items: items, markerRects: rects, moreRect: more)
    }
}
