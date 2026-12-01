import SwiftUI
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// Reader elements that carry their own type spec (APP_DESIGN §5.3.2).
public enum DSReaderElement: CaseIterable, Sendable {
    case body, h1, h2, h3, h4, h5, h6, listItem, blockQuote, codeBlock, inlineCode
    case tableCell, tableHeader, footnoteMarker, footnoteBlock, math, horizontalRule
}

public enum DSReaderStyle: Sendable, Hashable { case technical, editorial }

/// One element's metrics at a given base size. All values are in points.
public struct DSReaderSpec: Sendable, Equatable {
    public var size: CGFloat
    public var lineHeight: CGFloat
    public var spaceBefore: CGFloat
    public var spaceAfter: CGFloat
    public var design: DSFontDesign
    public var weight: DSFontWeight
    public var italic: Bool
    /// Drawn in `label.secondary` rather than `reader.text`.
    public var secondary: Bool
}

/// Reader type for a base size (13...21) and style; everything scales from base 15 (rhythm in em).
public struct DSReaderTypography: Sendable, Equatable {
    public static let baseSizes: ClosedRange<CGFloat> = 13 ... 21
    public static let defaultBaseSize: CGFloat = 15
    /// List indent per level at base 15.
    static let listIndent: CGFloat = 22
    static let quoteIndent: CGFloat = 16

    public let baseSize: CGFloat
    public let style: DSReaderStyle

    public init(baseSize: CGFloat = DSReaderTypography.defaultBaseSize, style: DSReaderStyle = .technical) {
        self.baseSize = min(max(baseSize, Self.baseSizes.lowerBound), Self.baseSizes.upperBound)
        self.style = style
    }

    /// Scale factor against the design base of 15pt.
    public var scale: CGFloat { baseSize / Self.defaultBaseSize }

    // MARK: Layout metrics

    /// Text column width, 560 at base 15.
    public var measure: CGFloat { DS.Reader.measure * scale }
    /// Tables, code, diagrams, images: 840 at base 15.
    public var wideMeasure: CGFloat { DS.Reader.wideMeasure * scale }
    public var listIndentPerLevel: CGFloat { Self.listIndent * scale }
    public var tightItemSpacing: CGFloat { 4 * scale }
    public var looseItemSpacing: CGFloat { 10 * scale }
    public var quoteIndent: CGFloat { Self.quoteIndent * scale }
    /// Bullet markers per nesting level (cycles).
    public static let listMarkers: [String] = ["\u{2022}", "\u{25E6}", "\u{25AA}"]
    public static func listMarker(level: Int) -> String { listMarkers[max(0, level) % listMarkers.count] }

    // MARK: Specs

    /// The metrics of `element` at this base size and style.
    public func spec(_ element: DSReaderElement) -> DSReaderSpec {
        let s = scale
        func make(_ size: CGFloat, _ line: CGFloat, before: CGFloat = 0, after: CGFloat = 0, design: DSFontDesign = .sans,
                  weight: DSFontWeight = .regular, italic: Bool = false, secondary: Bool = false) -> DSReaderSpec {
            DSReaderSpec(size: size * s, lineHeight: line * s, spaceBefore: before * s, spaceAfter: after * s,
                         design: design, weight: weight, italic: italic, secondary: secondary)
        }
        let editorial = style == .editorial
        let headingDesign: DSFontDesign = editorial ? .serif : .sans
        let bodySize: CGFloat = editorial ? 16 : 15
        let bodyLine: CGFloat = editorial ? 26 : 24
        let bodyDesign: DSFontDesign = editorial ? .serif : .sans
        switch element {
        case .body: return make(bodySize, bodyLine, after: 14, design: bodyDesign)
        case .h1: return make(30, 36, design: .serif, weight: .semibold)
        case .h2: return make(21, 28, before: 36, after: 10, design: headingDesign, weight: .semibold)
        case .h3: return make(17, 24, before: 28, after: 8, design: headingDesign, weight: .semibold)
        case .h4: return make(15, 22, before: 22, after: 6, design: headingDesign, weight: .semibold)
        case .h5, .h6: return make(13, 18, before: 18, after: 4, weight: .semibold, secondary: true)
        case .listItem: return make(bodySize, bodyLine, design: bodyDesign)
        case .blockQuote: return make(bodySize, bodyLine, after: 14, design: bodyDesign, italic: editorial, secondary: true)
        case .codeBlock: return make(13, 20, after: 14, design: .mono)
        case .inlineCode: return make(bodySize * 0.88, bodyLine, design: .mono)
        case .tableCell: return make(13, 18, design: .sans)
        case .tableHeader: return make(13, 18, weight: .semibold, secondary: true)
        case .footnoteMarker: return make(bodySize * 0.7, bodyLine, secondary: false)
        case .footnoteBlock: return make(13, 19, after: 4, secondary: true)
        case .math: return make(bodySize * 1.05, bodyLine, after: 14, design: bodyDesign)
        case .horizontalRule: return make(bodySize, bodyLine, before: 32, after: 32)
        }
    }

    // MARK: Platform fonts and paragraph styles

    public func font(_ element: DSReaderElement) -> DSPlatformFont {
        let spec = spec(element)
        return DSPlatformFontFactory.font(size: spec.size, weight: spec.weight, design: spec.design, italic: spec.italic)
    }

    /// Paragraph style: fixed line height, spacing before/after, hyphenation off.
    public func paragraphStyle(_ element: DSReaderElement) -> NSParagraphStyle {
        let spec = spec(element)
        let paragraph = NSMutableParagraphStyle()
        paragraph.minimumLineHeight = spec.lineHeight
        paragraph.maximumLineHeight = spec.lineHeight
        paragraph.paragraphSpacingBefore = spec.spaceBefore
        paragraph.paragraphSpacing = spec.spaceAfter
        paragraph.hyphenationFactor = 0
        paragraph.lineBreakMode = element == .codeBlock ? .byClipping : .byWordWrapping
        if element == .blockQuote {
            paragraph.headIndent = quoteIndent
            paragraph.firstLineHeadIndent = quoteIndent
        }
        return paragraph
    }

    /// Paragraph style for a list item at nesting `level` (0-based): the marker hangs at the
    /// level's indent and the text wraps at the next one.
    public func listParagraphStyle(level: Int, loose: Bool) -> NSParagraphStyle {
        let paragraph = (paragraphStyle(.listItem).mutableCopy() as? NSMutableParagraphStyle) ?? NSMutableParagraphStyle()
        let lead = listIndentPerLevel * CGFloat(max(0, level))
        paragraph.firstLineHeadIndent = lead
        paragraph.headIndent = lead + listIndentPerLevel
        paragraph.tabStops = [NSTextTab(textAlignment: .left, location: lead + listIndentPerLevel)]
        paragraph.paragraphSpacing = loose ? looseItemSpacing : tightItemSpacing
        return paragraph
    }
}

public extension DS.Reader {
    /// Minimum side padding around the column (§5.3.2).
    static let sidePaddingMac: CGFloat = 32
    static let sidePaddingPhone: CGFloat = 20
    static let sidePaddingPad: CGFloat = 40
}

/// iOS / iPadOS reader sizes at the Large Dynamic Type setting (§5.3.3). Values only: the iOS
/// reader view work is M10, which scales these with `@ScaledMetric(relativeTo:)`.
public enum DSReaderTypographyIOS {
    public enum Scaling: Sendable { case body, title, title2, title3, callout, subheadline }

    public struct Entry: Sendable, Equatable {
        public let size: CGFloat
        public let lineHeight: CGFloat
        public let design: DSFontDesign
        public let scalesWith: Scaling
    }

    public static let bodyTechnical = Entry(size: 17, lineHeight: 27, design: .sans, scalesWith: .body)
    public static let bodyEditorial = Entry(size: 18, lineHeight: 28, design: .serif, scalesWith: .body)
    public static let h1 = Entry(size: 28, lineHeight: 34, design: .serif, scalesWith: .title)
    public static let h2 = Entry(size: 22, lineHeight: 28, design: .sans, scalesWith: .title2)
    public static let h3 = Entry(size: 19, lineHeight: 25, design: .sans, scalesWith: .title3)
    public static let code = Entry(size: 15, lineHeight: 22, design: .mono, scalesWith: .callout)
    public static let table = Entry(size: 15, lineHeight: 20, design: .sans, scalesWith: .subheadline)
}
