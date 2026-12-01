import CoreGraphics
import PlumbClient

/// Kind of an attachment; selects the installed RenderAttachmentProvider. Open, so an extension can add a kind
/// without touching Core.
public struct AttachmentKind: RawRepresentable, Sendable, Hashable {
    public let rawValue: String
    public init(rawValue: String) {
        self.rawValue = rawValue
    }

    /// A table (attachment view provider hosting a SwiftUI Grid; never NSTextTable).
    public static let table = AttachmentKind(rawValue: "table")
    /// A Mermaid diagram drawn from its vector PDF.
    public static let mermaid = AttachmentKind(rawValue: "mermaid")
    /// Inline or display math.
    public static let math = AttachmentKind(rawValue: "math")
    /// A repository image.
    public static let image = AttachmentKind(rawValue: "image")
}

/// What the builder knows about content that is not text in the main flow (APP_DESIGN §10.3). A Sendable
/// description only: the view comes from the provider for `kind`, on the main actor, when TextKit lays it out.
public struct AttachmentDescriptor: Sendable, Hashable {
    /// Where the attachment sits.
    public enum Placement: String, Sendable, Hashable {
        /// Its own line, up to the wide measure (840).
        case block
        /// Inside a line, aligned to the baseline.
        case inline
    }

    /// The render-tree node the attachment shows. Providers read their data from it.
    public enum Source: Sendable, Hashable {
        case block(RenderBlock)
        case inline(RenderInline)
    }

    public var kind: AttachmentKind
    /// Stable within one RenderDocument: the block id, or the block id plus the inline's start offset.
    public var id: String
    public var placement: Placement
    public var source: Source
    /// The size the provider expects before it has measured, so layout does not jump.
    public var sizeHint: CGSize?

    public init(kind: AttachmentKind, id: String, placement: Placement, source: Source, sizeHint: CGSize? = nil) {
        self.kind = kind
        self.id = id
        self.placement = placement
        self.source = source
        self.sizeHint = sizeHint
    }

    /// The source span of the node.
    public var sourceRange: SourceRange {
        switch source {
        case let .block(block): block.range
        case let .inline(inline): inline.range
        }
    }
}
