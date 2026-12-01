import SwiftUI

/// The macOS UI type scale (APP_DESIGN §5.3.1). Knowledge-object titles use New York (`.serif`).
///
/// DS-06: every token whose size has a macOS text style is built from that style (same point size at the default
/// text size), so it grows and shrinks with the Text Size / `dynamicTypeSize` setting instead of staying fixed.
/// Nothing is smaller than 11 pt (the `badge` floor). `title1`, `headline` and `pageTitle` (20, 20 and 28 pt) have no
/// macOS text style of that size and stay fixed; decisions/qa-05-type-and-colour.md records why.
public struct DSFonts: Sendable {
    init() {}
    public var pageTitle: Font { .system(size: 28, weight: .semibold, design: .serif) }
    public var title1: Font { .system(size: 20, weight: .semibold) }
    public var title2: Font { .system(.title3, weight: .semibold) }
    public var cardTitleSerif: Font { .system(.title3, design: .serif, weight: .semibold) }
    public var title3: Font { .system(.headline, weight: .semibold) }
    public var body: Font { .system(.body) }
    public var bodyEmph: Font { .system(.body, weight: .medium) }
    public var callout: Font { .system(.callout) }
    public var caption: Font { .system(.subheadline) }
    public var captionMono: Font { .system(.subheadline, design: .monospaced) }
    public var sectionLabel: Font { .system(.subheadline, weight: .semibold) }
    public var badge: Font { .system(.subheadline, weight: .semibold) }
    public var metric: Font { .system(.title, weight: .semibold).monospacedDigit() }
    public var codeUI: Font { .system(.callout, design: .monospaced) }
    public var headline: Font { .system(size: 20, design: .serif) }
}

public extension Font {
    static var ds: DSFonts { DSFonts() }
}

/// Line heights from the same table (APP_DESIGN §5.3.1), applied with `.dsTextStyle(_:)`.
public enum DSLineHeight {
    public static let pageTitle: CGFloat = 34
    public static let title1: CGFloat = 25
    public static let title2: CGFloat = 20
    public static let cardTitleSerif: CGFloat = 20
    public static let title3: CGFloat = 17
    public static let body: CGFloat = 17
    public static let bodyEmph: CGFloat = 17
    public static let callout: CGFloat = 16
    public static let caption: CGFloat = 14
    public static let captionMono: CGFloat = 14
    public static let sectionLabel: CGFloat = 14
    public static let badge: CGFloat = 14
    public static let metric: CGFloat = 26
    public static let codeUI: CGFloat = 16
    public static let headline: CGFloat = 26
}

/// Tracking in points from the same table. `nil` means the system default.
public enum DSTracking {
    public static let badge: CGFloat = 0.2
    public static let metric: CGFloat = -0.2
    public static let captionMono: CGFloat = 0
    public static let codeUI: CGFloat = 0
}

/// Every token of the macOS UI type scale, with its font, line height and tracking.
public enum DSTextStyle: CaseIterable, Sendable {
    case pageTitle, title1, title2, cardTitleSerif, title3, body, bodyEmph, callout, caption
    case captionMono, sectionLabel, badge, metric, codeUI, headline

    public var font: Font {
        switch self {
        case .pageTitle: Font.ds.pageTitle
        case .title1: Font.ds.title1
        case .title2: Font.ds.title2
        case .cardTitleSerif: Font.ds.cardTitleSerif
        case .title3: Font.ds.title3
        case .body: Font.ds.body
        case .bodyEmph: Font.ds.bodyEmph
        case .callout: Font.ds.callout
        case .caption: Font.ds.caption
        case .captionMono: Font.ds.captionMono
        case .sectionLabel: Font.ds.sectionLabel
        case .badge: Font.ds.badge
        case .metric: Font.ds.metric
        case .codeUI: Font.ds.codeUI
        case .headline: Font.ds.headline
        }
    }

    public var pointSize: CGFloat {
        switch self {
        case .pageTitle: 28
        case .title1: 20
        case .title2, .cardTitleSerif: 15
        case .title3, .body, .bodyEmph: 13
        case .callout, .codeUI: 12
        case .caption, .captionMono, .sectionLabel, .badge: 11
        case .metric: 22
        case .headline: 20
        }
    }

    public var lineHeight: CGFloat {
        switch self {
        case .pageTitle: DSLineHeight.pageTitle
        case .title1: DSLineHeight.title1
        case .title2: DSLineHeight.title2
        case .cardTitleSerif: DSLineHeight.cardTitleSerif
        case .title3: DSLineHeight.title3
        case .body: DSLineHeight.body
        case .bodyEmph: DSLineHeight.bodyEmph
        case .callout: DSLineHeight.callout
        case .caption: DSLineHeight.caption
        case .captionMono: DSLineHeight.captionMono
        case .sectionLabel: DSLineHeight.sectionLabel
        case .badge: DSLineHeight.badge
        case .metric: DSLineHeight.metric
        case .codeUI: DSLineHeight.codeUI
        case .headline: DSLineHeight.headline
        }
    }

    /// Explicit tracking in points; `nil` is the system tracking for the size.
    public var tracking: CGFloat? {
        switch self {
        case .badge: DSTracking.badge
        case .metric: DSTracking.metric
        case .captionMono: DSTracking.captionMono
        case .codeUI: DSTracking.codeUI
        default: nil
        }
    }

    /// Numbers use monospaced digits (§5.3); the metric token builds it into its font.
    public var usesMonospacedDigits: Bool { self == .metric }

    /// Extra space between lines so a line occupies `lineHeight`, given the font's natural height.
    var lineSpacing: CGFloat {
        max(0, lineHeight - DSTextStyle.naturalLineHeight(pointSize: pointSize, design: design, weight: weight))
    }

    private var design: DSFontDesign {
        switch self {
        case .pageTitle, .cardTitleSerif, .headline: .serif
        case .captionMono, .codeUI: .mono
        default: .sans
        }
    }

    private var weight: DSFontWeight {
        switch self {
        case .pageTitle, .title1, .title2, .cardTitleSerif, .title3, .sectionLabel, .badge, .metric: .semibold
        case .bodyEmph: .medium
        default: .regular
        }
    }

    static func naturalLineHeight(pointSize: CGFloat, design: DSFontDesign, weight: DSFontWeight) -> CGFloat {
        let font = DSPlatformFontFactory.font(size: pointSize, weight: weight, design: design, italic: false)
        return (font.ascender - font.descender + font.leading).rounded(.up)
    }
}

public extension View {
    /// Applies a type-scale token: font, line height (as line spacing) and tracking.
    func dsTextStyle(_ style: DSTextStyle) -> some View {
        modifier(DSTextStyleModifier(style: style))
    }
}

private struct DSTextStyleModifier: ViewModifier {
    let style: DSTextStyle

    func body(content: Content) -> some View {
        let styled = content.font(style.font).lineSpacing(style.lineSpacing)
        if let tracking = style.tracking {
            styled.tracking(tracking)
        } else {
            styled
        }
    }
}
