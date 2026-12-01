import CoreGraphics

/// Everything besides the render tree that changes how a document is built (APP_DESIGN §5.3.2, §10.3). It is part
/// of the RenderService cache key, so it is a small Hashable value.
public struct RenderContext: Sendable, Hashable {
    /// The reader's type style.
    public enum Style: String, CaseIterable, Sendable, Hashable {
        /// SF Pro body (the default).
        case technical
        /// New York body.
        case editorial
    }

    /// The base sizes the reader allows; text size commands step through this range.
    public static let baseSizes: ClosedRange<CGFloat> = 13 ... 21
    public static let defaultBaseSize: CGFloat = 15

    /// Body size in points, always inside `baseSizes`.
    public let baseSize: CGFloat
    public var style: Style
    /// Historical, superseded and archived documents draw on bg.readerArchival.
    public var archival: Bool
    /// Wrap long code lines (at whitespace and after `,` or `;`, never inside a token) instead of scrolling them
    /// sideways, which is the default (APP_DESIGN §5.3.2).
    public var wrapCode: Bool
    /// Per code block, the reader's choice between the text as written and the pretty-printed view (JSON). A
    /// block with no entry gets the default (`CodeDisplay.defaultsToFormatted`).
    public var codeFormat: [String: Bool]
    /// The code blocks a claim, finding or living reference points into. Line numbers there mean the original
    /// lines, so their default is the text as written.
    public var codeAnchored: Set<String>
    /// The title the reader header shows (DocumentDetail.title). A level-1 heading whose text equals it is not
    /// repeated in the body (APP_DESIGN §5.3.2); nil keeps every heading.
    public var documentTitle: String?

    /// `baseSize` is clamped into `baseSizes`.
    public init(
        baseSize: CGFloat = RenderContext.defaultBaseSize,
        style: Style = .technical,
        archival: Bool = false,
        wrapCode: Bool = false,
        codeFormat: [String: Bool] = [:],
        codeAnchored: Set<String> = [],
        documentTitle: String? = nil
    ) {
        self.baseSize = min(max(baseSize, Self.baseSizes.lowerBound), Self.baseSizes.upperBound)
        self.style = style
        self.archival = archival
        self.wrapCode = wrapCode
        self.codeFormat = codeFormat
        self.codeAnchored = codeAnchored
        self.documentTitle = documentTitle
    }

    /// The same context with another base size (clamped).
    public func withBaseSize(_ size: CGFloat) -> RenderContext {
        RenderContext(baseSize: size, style: style, archival: archival, wrapCode: wrapCode, codeFormat: codeFormat, codeAnchored: codeAnchored, documentTitle: documentTitle)
    }

    public static let standard = RenderContext()
}
