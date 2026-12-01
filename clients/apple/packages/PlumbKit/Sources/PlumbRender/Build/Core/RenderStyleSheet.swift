import CoreGraphics
import Foundation
import PlumbDesign
import Synchronization
#if canImport(AppKit)
    import AppKit
#elseif canImport(UIKit)
    import UIKit
#endif

/// The fonts, colours and paragraph styles of one RenderContext (APP_DESIGN §5.3.2, §5.4.1), resolved from
/// PlumbDesign's reader typography and colour tokens. Fonts are made once per variant for the whole process and
/// never released (SharedFonts), so a long document does not create a font per run and concurrent builds cannot
/// race AppKit's typeface cache. Not Sendable (platform fonts are not): each build makes or owns one.
final class RenderStyleSheet {
    /// The weight steps the reader uses: regular body, semibold headings, and one step up for strong text.
    enum Weight: Hashable {
        case regular
        case semibold
        case bold
    }

    /// The foreground colour roles runs use.
    enum ColorRole: Hashable {
        case text
        case secondary
        case accent
    }

    /// The colours the builder sets on runs. Named asset colours resolve per appearance when drawn.
    struct Colors {
        let text: DSPlatformColor
        let secondary: DSPlatformColor
        let tertiary: DSPlatformColor
        let accent: DSPlatformColor
        let act: DSPlatformColor
        let sunken: DSPlatformColor

        init() {
            let colors = DSPlatformColor.ds
            text = colors.readerText
            secondary = colors.labelSecondary
            tertiary = colors.labelTertiary
            accent = colors.accent
            act = colors.signalAct
            sunken = colors.bgSunken
        }

        func color(_ role: ColorRole) -> DSPlatformColor {
            switch role {
            case .text: text
            case .secondary: secondary
            case .accent: accent
            }
        }
    }

    private struct FontKey: Hashable {
        let size: CGFloat
        let design: DSFontDesign
        let weight: Weight
        let italic: Bool
    }

    let context: RenderContext
    let typography: DSReaderTypography
    let colors: Colors
    private var typeContainers: [TypeKey: AttributeContainer] = [:]
    private var visualContainers: [RunStyle.VisualKey: AttributeContainer] = [:]

    /// The platform attributes of runs that look alike, made once per sheet.
    func visualAttributes(for key: RunStyle.VisualKey, make: () -> AttributeContainer) -> AttributeContainer {
        if let cached = visualContainers[key] {
            return cached
        }
        let made = make()
        visualContainers[key] = made
        return made
    }

    private enum ParagraphKey: Hashable {
        case element(DSReaderElement, indent: CGFloat)
        case listItem(level: Int, loose: Bool, indent: CGFloat, last: Bool)
        case listContinuation(level: Int, loose: Bool, indent: CGFloat, last: Bool)
        case rule(indent: CGFloat)
    }

    private var paragraphs: [ParagraphKey: NSParagraphStyle] = [:]

    private func paragraph(_ key: ParagraphKey, make: () -> NSParagraphStyle) -> NSParagraphStyle {
        if let style = paragraphs[key] {
            return style
        }
        let style = make()
        paragraphs[key] = style
        return style
    }

    private struct TypeKey: Hashable {
        let font: ObjectIdentifier
        let paragraph: ObjectIdentifier
    }

    init(context: RenderContext) {
        self.context = context
        typography = DSReaderTypography(baseSize: context.baseSize, style: context.style == .editorial ? .editorial : .technical)
        colors = Colors()
    }

    func spec(_ element: DSReaderElement) -> DSReaderSpec {
        typography.spec(element)
    }

    /// The element's font, with emphasis (italic), strong (one weight step up) and inline code (SF Mono at 0.88em)
    /// applied on top.
    func font(_ element: DSReaderElement, italic: Bool = false, strong: Bool = false, code: Bool = false) -> DSPlatformFont {
        let spec = spec(element)
        let base: Weight = spec.weight == .regular ? .regular : .semibold
        let weight: Weight = strong ? (base == .regular ? .semibold : .bold) : base
        let size = code ? (spec.size * Self.inlineCodeScale).rounded(toPlaces: 2) : spec.size
        let design: DSFontDesign = code ? .mono : spec.design
        return font(FontKey(size: size, design: design, weight: weight, italic: (italic || spec.italic) && !code))
    }

    /// The font and paragraph style as platform attributes. Platform fonts and paragraph styles are not Sendable, so
    /// they enter the (Sendable) AttributedString the way NSAttributedString bridging does: through the attribute
    /// dictionary of the platform scope. Cached per font and paragraph style object; fonts come from the process-wide SharedFonts and paragraph styles
    /// from this sheet's own cache, both of which keep them alive, so an identifier is never reused while cached.
    func typeAttributes(font: DSPlatformFont, paragraph: NSParagraphStyle) -> AttributeContainer {
        let key = TypeKey(font: ObjectIdentifier(font), paragraph: ObjectIdentifier(paragraph))
        if let cached = typeContainers[key] {
            return cached
        }
        let made = Self.platformContainer([.font: font, .paragraphStyle: paragraph])
        typeContainers[key] = made
        return made
    }

    private static func platformContainer(_ attributes: [NSAttributedString.Key: Any]) -> AttributeContainer {
        do {
            return try AttributeContainer(attributes, including: \.plumb)
        } catch {
            preconditionFailure("font and paragraph style attributes always convert: \(error)")
        }
    }

    /// Inline code is 0.88em of the text around it (§5.3.2).
    static let inlineCodeScale: CGFloat = 0.88

    /// The paragraph style of an element, shifted right by `indent` (block-quote nesting).
    func paragraphStyle(_ element: DSReaderElement, indent: CGFloat) -> NSParagraphStyle {
        paragraph(.element(element, indent: indent)) { shifted(typography.paragraphStyle(element), by: indent) }
    }

    /// A list item's first paragraph: the marker hangs at the level's indent, text wraps at the next one.
    func listItemStyle(level: Int, loose: Bool, indent: CGFloat, last: Bool) -> NSParagraphStyle {
        paragraph(.listItem(level: level, loose: loose, indent: indent, last: last)) {
            makeListItemStyle(level: level, loose: loose, indent: indent, last: last)
        }
    }

    private func makeListItemStyle(level: Int, loose: Bool, indent: CGFloat, last: Bool) -> NSParagraphStyle {
        let style = shifted(typography.listParagraphStyle(level: level, loose: loose), by: indent)
        guard last, let mutable = style.mutableCopy() as? NSMutableParagraphStyle else { return style }
        mutable.paragraphSpacing = max(mutable.paragraphSpacing, spec(.body).spaceAfter)
        return mutable
    }

    /// A later paragraph of a list item: aligned with the item's text, no marker.
    func listContinuationStyle(level: Int, loose: Bool, indent: CGFloat, last: Bool) -> NSParagraphStyle {
        paragraph(.listContinuation(level: level, loose: loose, indent: indent, last: last)) {
            makeListContinuationStyle(level: level, loose: loose, indent: indent, last: last)
        }
    }

    private func makeListContinuationStyle(level: Int, loose: Bool, indent: CGFloat, last: Bool) -> NSParagraphStyle {
        let style = listItemStyle(level: level, loose: loose, indent: indent, last: last)
        guard let mutable = style.mutableCopy() as? NSMutableParagraphStyle else { return style }
        mutable.firstLineHeadIndent = mutable.headIndent
        return mutable
    }

    /// The left edge of a list level's text (where nested content and continuation paragraphs start).
    func listTextIndent(level: Int) -> CGFloat {
        typography.listIndentPerLevel * CGFloat(max(0, level) + 1)
    }

    /// The thematic break's paragraph: centred, 32/32 around it (§5.3.2); the 64pt rule is drawn by the layout
    /// fragment from the run's block kind.
    func ruleStyle(indent: CGFloat) -> NSParagraphStyle {
        paragraph(.rule(indent: indent)) { makeRuleStyle(indent: indent) }
    }

    private func makeRuleStyle(indent: CGFloat) -> NSParagraphStyle {
        let style = shifted(typography.paragraphStyle(.horizontalRule), by: indent)
        guard let mutable = style.mutableCopy() as? NSMutableParagraphStyle else { return style }
        mutable.alignment = .center
        return mutable
    }

    /// The paragraph-style attribute for one run of an extension's text, moved right by `indent`: the run's own
    /// style shifted, or the body style at that indent when it has none. Paragraph styles are not Sendable, so the
    /// run is read as an NSAttributedString and the result is returned as an attribute container.
    func shiftedParagraphAttributes(of run: AttributedString, by indent: CGFloat) -> AttributeContainer {
        let existing = (try? NSAttributedString(run, including: \.plumb))?.attribute(.paragraphStyle, at: 0, effectiveRange: nil) as? NSParagraphStyle
        let style = existing.map { shifted($0, by: indent) } ?? paragraphStyle(.body, indent: indent)
        return Self.platformContainer([.paragraphStyle: style])
    }

    private func shifted(_ style: NSParagraphStyle, by indent: CGFloat) -> NSParagraphStyle {
        guard indent != 0, let mutable = style.mutableCopy() as? NSMutableParagraphStyle else { return style }
        mutable.firstLineHeadIndent += indent
        mutable.headIndent += indent
        mutable.tabStops = style.tabStops.map { NSTextTab(textAlignment: $0.alignment, location: $0.location + indent, options: $0.options) }
        return mutable
    }

    private func font(_ key: FontKey) -> DSPlatformFont {
        SharedFonts.font(key)
    }

    /// The reader's fonts for the whole process: each made once, under one lock, and never released
    /// (decisions/lead-29-render-style-sheet-race.md). AppKit's typeface cache is not safe when the last font of a
    /// typeface is released on one thread while another thread makes a font of that typeface: the system font
    /// factories then return nil despite their non-null declaration, and the nil crashes the first cast that reads
    /// it (AttributeContainer, SIGSEGV). Builds run side by side off the main actor (RenderService, parallel tests),
    /// so keeping every font alive keeps every typeface alive. The set is small and bounded: base sizes step 13...21
    /// in whole points, times the reader's elements, designs, weights and italic.
    private enum SharedFonts {
        /// A made font, shared across threads. Platform fonts are immutable once made, and builds already hand them
        /// across actors inside the Sendable attributed strings of a RenderDocument.
        final class Made: @unchecked Sendable {
            let font: DSPlatformFont

            init(_ font: DSPlatformFont) {
                self.font = font
            }
        }

        private static let made = Mutex<[FontKey: Made]>([:])

        static func font(_ key: FontKey) -> DSPlatformFont {
            made.withLock { fonts in
                if let known = fonts[key] {
                    return known
                }
                let fresh = Made(makeFont(key))
                fonts[key] = fresh
                return fresh
            }.font
        }
    }

    private static func makeFont(_ key: FontKey) -> DSPlatformFont {
        #if canImport(AppKit)
            let weight: NSFont.Weight = switch key.weight {
            case .regular: .regular
            case .semibold: .semibold
            case .bold: .bold
            }
            let base = key.design == .mono ? NSFont.monospacedSystemFont(ofSize: key.size, weight: weight) : NSFont.systemFont(ofSize: key.size, weight: weight)
            guard key.design == .serif || key.italic else { return base }
            var descriptor = base.fontDescriptor
            if key.design == .serif {
                descriptor = descriptor.withDesign(.serif) ?? descriptor
            }
            if key.italic {
                descriptor = descriptor.withSymbolicTraits(descriptor.symbolicTraits.union(.italic))
            }
            return NSFont(descriptor: descriptor, size: key.size) ?? base
        #else
            let weight: UIFont.Weight = switch key.weight {
            case .regular: .regular
            case .semibold: .semibold
            case .bold: .bold
            }
            let base = key.design == .mono ? UIFont.monospacedSystemFont(ofSize: key.size, weight: weight) : UIFont.systemFont(ofSize: key.size, weight: weight)
            guard key.design == .serif || key.italic else { return base }
            var descriptor = base.fontDescriptor
            if key.design == .serif {
                descriptor = descriptor.withDesign(.serif) ?? descriptor
            }
            if key.italic {
                descriptor = descriptor.withSymbolicTraits(descriptor.symbolicTraits.union(.traitItalic)) ?? descriptor
            }
            return UIFont(descriptor: descriptor, size: key.size)
        #endif
    }
}

private extension CGFloat {
    func rounded(toPlaces places: Int) -> CGFloat {
        let factor = CGFloat(pow(10, Double(places)))
        return (self * factor).rounded() / factor
    }
}
