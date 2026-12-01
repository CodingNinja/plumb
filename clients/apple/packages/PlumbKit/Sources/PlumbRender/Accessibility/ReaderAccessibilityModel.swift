import Foundation
import PlumbDesign

/// The three VoiceOver rotors of the reader (APP_DESIGN §5.11, §5.7.6).
public enum ReaderRotorKind: String, CaseIterable, Sendable, Hashable {
    case headings
    case claims
    case findings
    /// Every link, code mention and footnote marker that opens or explains something (the "Links" rotor of Safari).
    case links
    /// Code blocks, tables and diagrams: the other things a reader jumps between.
    case code
    case tables
    case diagrams

    var title: String {
        // The findings rotor carries the page's name in the person's wording ("Things to check" for a reader).
        if self == .findings { return ReaderWording.current().findingsName }
        return ReaderAccessibilityText.string("rotor.\(rawValue)")
    }
}

/// One stop of a rotor: its spoken label and the installed (UTF-16) range VoiceOver moves to.
public struct ReaderRotorEntry: Sendable, Hashable {
    public var kind: ReaderRotorKind
    public var label: String
    public var renderedRange: Range<Int>
    /// The overlay's id (claims, findings), or the heading's block id.
    public var id: String
}

/// Where keyboard focus moves, front to back, around the reader (APP_DESIGN §5.11 "full keyboard navigation"): the
/// banner's actions, the header, the text, then the gutter pins.
public enum ReaderFocusRegion: Int, CaseIterable, Sendable, Comparable {
    case banner
    case header
    case text
    case pins

    public static func < (lhs: Self, rhs: Self) -> Bool { lhs.rawValue < rhs.rawValue }

    /// Tab goes forward and stops at the end (the next key view belongs to the window); Shift-Tab goes back.
    public func next() -> Self? { Self(rawValue: rawValue + 1) }
    public func previous() -> Self? { Self(rawValue: rawValue - 1) }
}

/// What the reader's rotors and accessibility elements say and hold, computed from the document and overlays
/// alone (so it is testable without a window).
@MainActor
public enum ReaderAccessibilityModel {
    /// The heading entries in document order: one per heading block, labelled with its text (or its anchor slug when
    /// the heading has no text).
    public static func headings(in document: RenderDocument) -> [ReaderRotorEntry] {
        let slugs = Dictionary(document.anchors.anchors.map { ($0.blockID, $0.slug) }, uniquingKeysWith: { first, _ in first })
        return document.blocks.compactMap { block in
            guard block.kind == .heading, !block.renderedRange.isEmpty else { return nil }
            let text = String(block.text.characters).trimmingCharacters(in: .whitespacesAndNewlines)
            let label = text.isEmpty ? (slugs[block.id] ?? "") : text
            return ReaderRotorEntry(kind: .headings, label: label, renderedRange: block.renderedRange, id: block.id)
        }
    }

    /// The claim and finding entries, in source order. With AI off, hypotheses are left out (the same filter the
    /// gutter applies, §4.5.24). Broken references are findings: they draw a FindingDot.
    public static func overlayEntries(_ kind: ReaderRotorKind, document: RenderDocument, overlays: [RenderOverlay], aiEnabled: Bool) -> [ReaderRotorEntry] {
        let filter = GutterAIFilter(aiEnabled: aiEnabled)
        let wanted = placed(overlays.filter(filter.admits), in: document)
        return wanted.compactMap { item in
            guard let marker = GutterMarkerKind(item.overlay) else { return nil }
            switch (kind, marker) {
            case (.claims, .claim), (.findings, .finding), (.findings, .brokenReference):
                return ReaderRotorEntry(kind: kind, label: markerLabel(marker, overlay: item.overlay), renderedRange: item.range, id: item.overlay.id)
            default:
                return nil
            }
        }
    }

    /// Every entry of a rotor.
    public static func entries(_ kind: ReaderRotorKind, document: RenderDocument, overlays: [RenderOverlay], aiEnabled: Bool) -> [ReaderRotorEntry] {
        switch kind {
        case .headings: headings(in: document)
        case .claims, .findings: overlayEntries(kind, document: document, overlays: overlays, aiEnabled: aiEnabled)
        case .links: linkEntries(in: document)
        case .code: blockEntries(.code, kinds: [.code], document: document)
        case .tables: blockEntries(.tables, kinds: [.table], document: document)
        case .diagrams: blockEntries(.diagrams, kinds: [.mermaid], document: document)
        }
    }

    /// One entry per block of the given kinds, in document order, labelled "Code block 2: first line" (the number keeps
    /// two blocks with the same first line apart).
    public static func blockEntries(_ rotor: ReaderRotorKind, kinds: Set<RenderDocument.BlockKind>, document: RenderDocument) -> [ReaderRotorEntry] {
        let prefix = ReaderAccessibilityText.string("block.\(rotor.rawValue)")
        var number = 0
        return document.blocks.compactMap { block in
            guard kinds.contains(block.kind), !block.renderedRange.isEmpty else { return nil }
            number += 1
            let first = String(block.text.characters).split(whereSeparator: \.isNewline).first.map { String($0).trimmingCharacters(in: .whitespaces) } ?? ""
            let name = String(format: prefix, number)
            let label = first.isEmpty ? name : name + ": " + String(first.prefix(60))
            return ReaderRotorEntry(kind: rotor, label: label, renderedRange: block.renderedRange, id: block.id)
        }
    }

    /// The links that go somewhere or say why they do not, in text order, labelled the way VoiceOver says a reference.
    public static func linkEntries(in document: RenderDocument) -> [ReaderRotorEntry] {
        references(in: document).enumerated().compactMap { index, reference in
            guard ReaderLinkAction.resolve(reference.target, currentDocUID: document.id.docUID) != .none else { return nil }
            return ReaderRotorEntry(kind: .links, label: referenceLabel(reference.target), renderedRange: reference.range, id: "link.\(index)")
        }
    }

    /// The overlays that have installed text, with their ranges, in source order (ties keep the given order).
    static func placed(_ overlays: [RenderOverlay], in document: RenderDocument) -> [(overlay: RenderOverlay, range: Range<Int>)] {
        let located = overlays.enumerated().compactMap { index, overlay -> (overlay: RenderOverlay, range: Range<Int>, index: Int)? in
            guard let range = renderedRange(of: overlay, in: document) else { return nil }
            return (overlay, range, index)
        }
        return located
            .sorted { $0.range.lowerBound == $1.range.lowerBound ? $0.index < $1.index : $0.range.lowerBound < $1.range.lowerBound }
            .map { ($0.overlay, $0.range) }
    }

    /// An overlay's installed range: its source span, or its block's text when it has no installed span of its own.
    static func renderedRange(of overlay: RenderOverlay, in document: RenderDocument) -> Range<Int>? {
        if let range = document.sourceMap.renderedRange(forSource: overlay.sourceRange), !range.isEmpty {
            return range
        }
        if let range = document.block(for: overlay)?.renderedRange, !range.isEmpty {
            return range
        }
        return nil
    }

    // MARK: Labels

    /// The spoken label of a gutter marker: state, then the daemon's reason, then "AI hypothesis, not verified"
    /// when the basis is an AI interpretation ("Claim: Evidence changed. trim_broadcast.cpp changed in <commit>").
    public static func markerLabel(_ marker: GutterMarkerKind, overlay: RenderOverlay) -> String {
        var parts = [marker.spokenLabel(reason: overlay.label)]
        if overlay.basis == .hypothesis {
            parts.append(ReaderAccessibilityText.string("marker.hypothesis"))
        }
        return parts.filter { !$0.isEmpty }.joined(separator: ". ")
    }

    /// The label of a marker with its place among the markers shown ("3 of 12").
    public static func markerLabel(_ marker: GutterMarkerKind, overlay: RenderOverlay, position: Int, of count: Int) -> String {
        let base = markerLabel(marker, overlay: overlay)
        return base + ". " + String(format: ReaderAccessibilityText.string("marker.position"), position, count)
    }

    /// A living reference as VoiceOver says it: "link to <path>", or "missing reference" when its target is gone.
    public static func referenceLabel(_ target: LinkTarget) -> String {
        let path = target.resolution.path ?? target.resolution.url ?? target.rawTarget
        switch target.livingReference {
        case .broken:
            return path.isEmpty
                ? ReaderAccessibilityText.string("reference.missing")
                : String(format: ReaderAccessibilityText.string("reference.missing.target"), path)
        case .resolved, .unchecked:
            return String(format: ReaderAccessibilityText.string("reference.link"), path.isEmpty ? ReaderAccessibilityText.string("rotor.reference.fallback") : path)
        }
    }

    /// Short text for a marker whose shape alone carries the state; shown and spoken with Differentiate Without Color
    /// (§5.11).
    public static func shortLabel(_ marker: GutterMarkerKind) -> String {
        switch marker {
        case let .claim(state): ReaderAccessibilityText.string("short.claim.\(state.rawValue)")
        case let .finding(severity): ReaderAccessibilityText.string("short.finding.\(severity.rawValue)")
        case .brokenReference: ReaderAccessibilityText.string("short.reference.broken")
        }
    }

    /// Every living reference in the installed text (resolved, broken and unchecked), in text order.
    public static func references(in document: RenderDocument) -> [(target: LinkTarget, range: Range<Int>)] {
        var result: [(LinkTarget, Range<Int>)] = []
        for block in document.blocks {
            var offset = block.renderedRange.lowerBound
            for run in block.text.runs {
                let length = block.text[run.range].characters.reduce(0) { $0 + $1.utf16.count }
                if let target = run[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self], length > 0 {
                    result.append((target, offset ..< offset + length))
                }
                offset += length
            }
        }
        return result
    }
}

enum ReaderAccessibilityText {
    static func string(_ key: String) -> String {
        Bundle.module.localizedString(forKey: key, value: nil, table: "ReaderAccessibility")
    }
}
