import Foundation
import PlumbDesign

/// One overlay on the reading surface: claims, findings, living references, search hits and diff highlights. The
/// reader applies overlays as rendering attributes on NSTextLayoutManager, so they toggle without re-rendering
/// (APP_DESIGN §10.3). Named RenderOverlay because the wire type plumb.v1 `ReaderOverlay` (generated) is what
/// documents.overlays returns; Presentation+Generated.swift maps one onto the other.
public struct RenderOverlay: Sendable, Hashable, Identifiable {
    public enum Kind: String, CaseIterable, Sendable, Hashable {
        case claim
        case finding
        case reference
        case searchHit
        case diffHighlight
    }

    /// The kind with its state.
    public enum State: Sendable, Hashable {
        case claim(DSClaimState)
        case finding(DSSeverity)
        case reference(LivingReferenceState)
        /// `current` is the hit the find bar is on.
        case searchHit(current: Bool)
        case diffHighlight(DiffChange)

        public var kind: Kind {
            switch self {
            case .claim: .claim
            case .finding: .finding
            case .reference: .reference
            case .searchHit: .searchHit
            case .diffHighlight: .diffHighlight
            }
        }
    }

    public enum DiffChange: String, CaseIterable, Sendable, Hashable {
        case added
        case changed
        case removed
    }

    /// Unique within one overlay set (claim id, finding id, or a derived id for references, hits and diffs).
    public var id: String
    public var state: State
    /// UTF-8 byte offsets into the raw file, like every SourceRange; RenderDocument maps them to installed text.
    public var sourceRange: Range<Int>
    /// The block it belongs to, when known (gutter markers sit at paragraph level).
    public var blockID: String?
    public var basis: DSBasis
    /// Short VoiceOver text from the daemon, if it sent one.
    public var label: String?

    public init(id: String, state: State, sourceRange: Range<Int>, blockID: String? = nil, basis: DSBasis, label: String? = nil) {
        self.id = id
        self.state = state
        self.sourceRange = sourceRange
        self.blockID = blockID
        self.basis = basis
        self.label = label
    }

    public var kind: Kind { state.kind }
}

public extension RenderOverlay.Kind {
    /// The kind's name for accessibility and menus.
    var localizedName: String {
        switch self {
        case .claim: String(localized: "overlay.kind.claim", table: "RenderCore", bundle: .module)
        case .finding: ReaderWording.current().overlayFinding
        case .reference: String(localized: "overlay.kind.reference", table: "RenderCore", bundle: .module)
        case .searchHit: String(localized: "overlay.kind.searchHit", table: "RenderCore", bundle: .module)
        case .diffHighlight: String(localized: "overlay.kind.diffHighlight", table: "RenderCore", bundle: .module)
        }
    }
}
