import CoreGraphics
import PlumbDesign

/// The reader's column geometry for one view width (APP_DESIGN §5.3.2): a text column (the measure, 560pt at base
/// 15, scaled with the base size, never wider) centred in the view, the 28pt gutter left of it, wide blocks (tables,
/// code, diagrams, images) up to 840pt centred on the column, and at least the platform's side padding outside the
/// gutter. Platform-neutral, so the iOS host (M10) uses the same numbers. All x values are in view coordinates.
public struct ReaderColumnLayout: Sendable, Hashable {
    /// Which side padding applies (§5.3.2: Mac 32, iPhone 20, iPad regular 40).
    public enum Idiom: String, Sendable, Hashable, CaseIterable {
        case mac
        case phone
        case pad

        public var sidePadding: CGFloat {
            switch self {
            case .mac: DS.Reader.sidePaddingMac
            case .phone: DS.Reader.sidePaddingPhone
            case .pad: DS.Reader.sidePaddingPad
            }
        }
    }

    public let width: CGFloat
    public let idiom: Idiom
    /// The text column's width: the scaled measure, or less when the view is too narrow for it.
    public let measure: CGFloat
    /// The wide blocks' width: the scaled wide measure, never narrower than the column, never into the side padding.
    public let wideMeasure: CGFloat
    public let gutterWidth: CGFloat
    public let sidePadding: CGFloat
    /// The text column's left edge.
    public let columnMinX: CGFloat

    /// The column is centred and the gutter sits inside the left margin, so the margin on each side is at least the
    /// side padding plus the gutter (keeping the column centred with the gutter on one side only).
    public init(width: CGFloat, context: RenderContext = .standard, idiom: Idiom = .mac) {
        let typography = DSReaderTypography(baseSize: context.baseSize)
        let width = max(0, width)
        self.width = width
        self.idiom = idiom
        sidePadding = idiom.sidePadding
        gutterWidth = DS.Reader.gutter
        let available = max(0, width - 2 * (sidePadding + gutterWidth))
        let measure = min(typography.measure, available).rounded(.down)
        self.measure = measure
        let wideAvailable = max(0, width - 2 * sidePadding)
        wideMeasure = max(measure, min(typography.wideMeasure, wideAvailable).rounded(.down))
        columnMinX = ((width - measure) / 2).rounded(.down)
    }

    public var columnMaxX: CGFloat { columnMinX + measure }
    public var columnMidX: CGFloat { columnMinX + measure / 2 }
    /// The gutter's left edge (its right edge is the column's left edge).
    public var gutterMinX: CGFloat { columnMinX - gutterWidth }
    /// The wide blocks' left edge (centred on the column).
    public var wideMinX: CGFloat { (columnMidX - wideMeasure / 2).rounded(.down) }
    /// How far a wide block reaches left of the column (what an attachment's view overhangs by).
    public var wideOverhang: CGFloat { columnMinX - wideMinX }
}
