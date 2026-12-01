import CoreGraphics
import Foundation
import PlumbClient
import PlumbDesign
#if os(macOS)
    import AppKit
#endif

/// Builds inline runs for an extension (tables, callouts, footnotes and details hold inlines). RenderService passes
/// itself, so every extension gets the same link, living-reference and source-range attributes as the core kinds.
public protocol InlineBuilding: Sendable {
    func attributedString(for inlines: [RenderInline], context: RenderContext) -> AttributedString
}

/// A per-kind block builder hook: RenderService hands every block whose kind is in `blockKinds` to the extension
/// instead of building it itself. Without an extension for a kind, RenderService shows the block's source text
/// dimmed (the honest fallback of APP_DESIGN §10.3, never a placeholder).
public protocol RenderExtension: Sendable {
    var blockKinds: Set<RenderBlockKind> { get }
    /// The built block: one per render-tree block, with the same id, and runs that carry `\.plumb.sourceRange`.
    func build(_ block: RenderBlock, context: RenderContext, inlines: any InlineBuilding) throws -> RenderDocument.Block
}

/// Draws one attachment kind (APP_DESIGN §10.3: attachment view providers, never NSTextTable). Views are made on the
/// main actor when TextKit lays the attachment out.
public protocol RenderAttachmentProvider: Sendable {
    var kind: AttachmentKind { get }
    /// The size the view needs at this width (the wide measure for block attachments, the line for inline ones).
    @MainActor func size(for attachment: AttachmentDescriptor, width: CGFloat, context: RenderContext) -> CGSize
    #if os(macOS)
        @MainActor func makeView(for attachment: AttachmentDescriptor, context: RenderContext) -> NSView
    #endif
}

/// The geometry of one layout fragment, as a FragmentDecoration sees it. All rects are in the fragment's own
/// coordinate space (the one `NSTextLayoutFragment.draw(at:in:)` draws in).
public struct DecorationFragment: Sendable, Hashable {
    public var blockID: String?
    public var blockKind: RenderDocument.BlockKind?
    /// Block-quote and callout nesting depth at the fragment's start.
    public var quoteDepth: Int
    /// The UTF-16 range of the installed text the fragment lays out.
    public var renderedRange: Range<Int>
    /// The fragment's own frame.
    public var frame: CGRect
    /// The typographic bounds of its first line (gutter markers align to it).
    public var firstLine: CGRect
    /// The 28pt gutter left of the text column, at the fragment's height.
    public var gutter: CGRect
    /// The text column (measure) and the wide measure, at the fragment's height.
    public var column: CGRect
    public var wideColumn: CGRect

    public init(
        blockID: String?,
        blockKind: RenderDocument.BlockKind?,
        quoteDepth: Int,
        renderedRange: Range<Int>,
        frame: CGRect,
        firstLine: CGRect,
        gutter: CGRect,
        column: CGRect,
        wideColumn: CGRect
    ) {
        self.blockID = blockID
        self.blockKind = blockKind
        self.quoteDepth = quoteDepth
        self.renderedRange = renderedRange
        self.frame = frame
        self.firstLine = firstLine
        self.gutter = gutter
        self.column = column
        self.wideColumn = wideColumn
    }
}

/// Background and gutter drawing per layout fragment (code backgrounds, callout tints, gutter markers). The
/// reader's layout fragment asks every installed decoration, in order, for each fragment it draws.
public protocol FragmentDecoration: Sendable {
    /// The layer the decoration draws in: backgrounds before the text, the gutter after it.
    var layer: DecorationLayer { get }
    /// Whether it draws anything for this fragment (cheap; called for every fragment on screen).
    @MainActor func applies(to fragment: DecorationFragment, overlays: [RenderOverlay]) -> Bool
    /// The rect it draws into, so the fragment can grow its rendering surface bounds.
    @MainActor func drawingBounds(for fragment: DecorationFragment) -> CGRect
    @MainActor func draw(_ fragment: DecorationFragment, overlays: [RenderOverlay], appearance: DSAppearance, in context: CGContext)
    /// A window the fragment's own text is drawn through (a code line scrolled sideways), or nil to draw it as laid out.
    @MainActor func textWindow(for fragment: DecorationFragment) -> DecorationTextWindow?
}

public extension FragmentDecoration {
    @MainActor func textWindow(for _: DecorationFragment) -> DecorationTextWindow? { nil }
}

/// The text of a fragment is clipped to `clip` (fragment coordinates) and shifted left by `offset`.
public struct DecorationTextWindow: Sendable, Hashable {
    public var clip: CGRect
    public var offset: CGFloat

    public init(clip: CGRect, offset: CGFloat) {
        self.clip = clip
        self.offset = offset
    }
}

public enum DecorationLayer: Int, Sendable, Hashable, Comparable {
    case background
    case gutter

    public static func < (lhs: DecorationLayer, rhs: DecorationLayer) -> Bool {
        lhs.rawValue < rhs.rawValue
    }
}

/// The installed extension set: block builders by kind, attachment providers by kind, and decorations in drawing
/// order. `.none` is the core reader only; the `.standard` composition belongs to PlumbRender's Composition
/// (m6b-26).
public struct RenderExtensions: Sendable {
    public private(set) var builders: [RenderBlockKind: any RenderExtension]
    public private(set) var attachmentProviders: [AttachmentKind: any RenderAttachmentProvider]
    public private(set) var decorations: [any FragmentDecoration]

    public static let none = RenderExtensions()

    /// Later entries win when two claim the same kind.
    public init(builders: [any RenderExtension] = [], attachmentProviders: [any RenderAttachmentProvider] = [], decorations: [any FragmentDecoration] = []) {
        self.builders = [:]
        self.attachmentProviders = [:]
        self.decorations = []
        for builder in builders {
            install(builder)
        }
        for provider in attachmentProviders {
            install(provider)
        }
        for decoration in decorations {
            install(decoration)
        }
    }

    public mutating func install(_ builder: any RenderExtension) {
        for kind in builder.blockKinds {
            builders[kind] = builder
        }
    }

    public mutating func install(_ provider: any RenderAttachmentProvider) {
        attachmentProviders[provider.kind] = provider
    }

    /// Decorations draw by layer, then in installation order.
    public mutating func install(_ decoration: any FragmentDecoration) {
        let index = decorations.firstIndex { $0.layer > decoration.layer } ?? decorations.endIndex
        decorations.insert(decoration, at: index)
    }

    public func builder(for kind: RenderBlockKind) -> (any RenderExtension)? {
        builders[kind]
    }

    public func provider(for kind: AttachmentKind) -> (any RenderAttachmentProvider)? {
        attachmentProviders[kind]
    }
}
