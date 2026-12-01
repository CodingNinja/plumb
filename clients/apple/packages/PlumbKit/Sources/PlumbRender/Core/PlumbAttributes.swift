import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit
#endif
#if canImport(UIKit)
    import UIKit
#endif

/// A link-like inline's target as the render tree resolved it (links, images, wikilinks, mentions, code mentions).
public struct LinkTarget: Sendable, Hashable {
    public enum Kind: String, CaseIterable, Sendable, Hashable {
        case link
        case image
        case wikilink
        case mention
        case codeMention
    }

    public var kind: Kind
    /// The target as written in the source (empty for mentions, which have no written target).
    public var rawTarget: String
    public var resolution: LinkResolution

    public init(kind: Kind, rawTarget: String, resolution: LinkResolution) {
        self.kind = kind
        self.rawTarget = rawTarget
        self.resolution = resolution
    }

    /// How the reader draws this reference.
    public var livingReference: LivingReferenceState { LivingReferenceState(resolution.status) }
}

/// How a living reference draws (APP_DESIGN §10.5): resolved targets get the dotted underline, broken ones the
/// dashed act underline and a FindingDot, unchecked ones (external URLs, outside the repository) neither.
public enum LivingReferenceState: String, CaseIterable, Sendable, Hashable {
    case resolved
    case broken
    case unchecked
}

/// The Plumb attributes every run of a RenderDocument carries (decisions/m6b-01-layout-contract.md). PlumbRender's
/// builder sets them; the TextKit view, overlays, the gutter and accessibility read them. The scope also includes
/// Foundation's and the platform's attributes, so `NSAttributedString(_:including: \.plumb)` keeps fonts and colours.
public extension AttributeScopes {
    struct PlumbAttributes: AttributeScope {
        public let sourceRange: SourceRangeAttribute
        public let blockID: BlockIDAttribute
        public let blockKind: BlockKindAttribute
        public let quoteDepth: QuoteDepthAttribute
        public let anchor: AnchorAttribute
        public let linkTarget: LinkTargetAttribute
        public let basis: BasisAttribute
        public let attachment: AttachmentAttribute
        public let foundation: FoundationAttributes
        #if os(macOS)
            public let appKit: AppKitAttributes
        #else
            public let uiKit: UIKitAttributes
        #endif
    }

    var plumb: PlumbAttributes.Type { PlumbAttributes.self }
}

public extension AttributeDynamicLookup {
    subscript<T: AttributedStringKey>(dynamicMember _: KeyPath<AttributeScopes.PlumbAttributes, T>) -> T {
        self[T.self]
    }
}

public extension AttributeScopes.PlumbAttributes {
    /// The run's source span in the raw file: UTF-8 byte offsets plus lines and byte columns (decisions/m6a-01-render-tree.md).
    /// A run whose text has as many UTF-8 bytes as its span is verbatim source; RenderDocument's SourceMap relies on it.
    enum SourceRangeAttribute: AttributedStringKey {
        public typealias Value = SourceRange
        public static let name = "plumb.sourceRange"
    }

    /// The render-tree id of the top-level block the run belongs to.
    enum BlockIDAttribute: AttributedStringKey {
        public typealias Value = String
        public static let name = "plumb.blockID"
    }

    /// The kind of the innermost block the run belongs to (layout fragments draw backgrounds and bars from it).
    enum BlockKindAttribute: AttributedStringKey {
        public typealias Value = RenderDocument.BlockKind
        public static let name = "plumb.blockKind"
    }

    /// Block-quote and callout nesting depth (1 for a top-level quote); the layout fragment draws one bar per level.
    enum QuoteDepthAttribute: AttributedStringKey {
        public typealias Value = Int
        public static let name = "plumb.quoteDepth"
    }

    /// The anchor slug a heading (or custom anchor) defines at this run.
    enum AnchorAttribute: AttributedStringKey {
        public typealias Value = String
        public static let name = "plumb.anchor"
    }

    /// Link target and resolution for links, images, wikilinks, mentions and code mentions (living references).
    enum LinkTargetAttribute: AttributedStringKey {
        public typealias Value = LinkTarget
        public static let name = "plumb.linkTarget"
    }

    /// The basis of derived content in the run (drawn through BasisStroke).
    enum BasisAttribute: AttributedStringKey {
        public typealias Value = DSBasis
        public static let name = "plumb.basis"
    }

    /// An inline attachment (for example inline math) at this run's attachment character.
    enum AttachmentAttribute: AttributedStringKey {
        public typealias Value = AttachmentDescriptor
        public static let name = "plumb.attachment"
    }
}
