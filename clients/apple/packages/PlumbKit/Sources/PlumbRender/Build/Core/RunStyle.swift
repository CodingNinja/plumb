import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit

    /// The platform attribute scope TextKit reads fonts, colours and paragraph styles from.
    typealias PlatformAttributes = AttributeScopes.AppKitAttributes
#elseif canImport(UIKit)
    import UIKit

    typealias PlatformAttributes = AttributeScopes.UIKitAttributes
#endif

/// The style one run is drawn in, as the builder walks the tree: the reader element it belongs to, the inline
/// styles around it, and the Plumb attributes every run carries (decisions/m6b-01-layout-contract.md).
struct RunStyle {
    /// The colour roles of §5.4.1: body text, secondary (quotes, H5-H6, markers, checked tasks, dimmed source), and
    /// accent for links. Accent never means a state (§5.4.1): living-reference state is the underline.
    enum Tone {
        case text
        case secondary
        case accent
    }

    var element: DSReaderElement
    var paragraph: NSParagraphStyle
    var tone: Tone = .text
    var italic = false
    var strong = false
    var strikethrough = false
    var code = false
    var link: LinkTarget?
    var blockID: String
    var blockKind: RenderDocument.BlockKind
    var quoteDepth = 0
    var anchor: String?
    /// Dimmed source (the §10.3 fallback for kinds without an extension) and checked task text: every run in it
    /// is label.secondary, links included.
    var dimmed = false

    /// The attributes of a run of text with this style. `sourceRange` is nil only for text the tree does not hold
    /// (list markers, paragraph separators).
    func attributes(sheet: RenderStyleSheet, sourceRange: SourceRange?) -> AttributeContainer {
        var container = sheet.visualAttributes(for: visualKey(sheet: sheet)) { platformAttributes(sheet: sheet) }
        container[AttributeScopes.PlumbAttributes.SourceRangeAttribute.self] = sourceRange
        container[AttributeScopes.PlumbAttributes.BlockIDAttribute.self] = blockID
        container[AttributeScopes.PlumbAttributes.BlockKindAttribute.self] = blockKind
        if quoteDepth > 0 {
            container[AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self] = quoteDepth
        }
        container[AttributeScopes.PlumbAttributes.AnchorAttribute.self] = anchor
        container[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self] = link
        return container
    }

    /// Everything that decides how the run looks (not what it is), so runs that look alike share one container.
    struct VisualKey: Hashable {
        let element: DSReaderElement
        let italic: Bool
        let strong: Bool
        let code: Bool
        let strikethrough: Bool
        let color: RenderStyleSheet.ColorRole
        let reference: LivingReferenceState?
        /// A broken link with a sure guess at the file meant (ReaderLinkProbable): drawn dotted, in the tint.
        let probable: Bool
        /// Paragraph styles come from the sheet's cache, which keeps them alive while the key is in use.
        let paragraph: ObjectIdentifier
    }

    private func visualKey(sheet: RenderStyleSheet) -> VisualKey {
        VisualKey(
            element: element,
            italic: italic,
            strong: strong,
            code: code,
            strikethrough: strikethrough,
            color: colorRole(sheet: sheet),
            reference: link?.livingReference,
            probable: isHighConfidenceProbable,
            paragraph: ObjectIdentifier(paragraph)
        )
    }

    private var isHighConfidenceProbable: Bool {
        guard let link, let suggestion = ReaderLinkProbable.suggestion(for: link) else { return false }
        return ReaderLinkProbable.isHighConfidence(suggestion)
    }

    private func platformAttributes(sheet: RenderStyleSheet) -> AttributeContainer {
        var container = sheet.typeAttributes(font: sheet.font(element, italic: italic, strong: strong, code: code), paragraph: paragraph)
        container[PlatformAttributes.ForegroundColorAttribute.self] = sheet.colors.color(colorRole(sheet: sheet))
        if code {
            container[PlatformAttributes.BackgroundColorAttribute.self] = sheet.colors.sunken
        }
        if strikethrough {
            container[PlatformAttributes.StrikethroughStyleAttribute.self] = NSUnderlineStyle.single
        }
        switch link?.livingReference {
        case .resolved:
            container[PlatformAttributes.UnderlineStyleAttribute.self] = NSUnderlineStyle.single.union(.patternDot)
            container[PlatformAttributes.UnderlineColorAttribute.self] = sheet.colors.tertiary
        case .broken where isHighConfidenceProbable:
            container[PlatformAttributes.UnderlineStyleAttribute.self] = NSUnderlineStyle.single.union(.patternDot)
            container[PlatformAttributes.UnderlineColorAttribute.self] = sheet.colors.color(.accent)
        case .broken:
            container[PlatformAttributes.UnderlineStyleAttribute.self] = NSUnderlineStyle.thick.union(.patternDash)
            container[PlatformAttributes.UnderlineColorAttribute.self] = sheet.colors.act
        case .unchecked, nil:
            break
        }
        return container
    }

    /// The attributes of a block's closing paragraph separator: the paragraph's style, no source span or link.
    func separatorAttributes(sheet: RenderStyleSheet) -> AttributeContainer {
        var plain = self
        plain.link = nil
        plain.anchor = nil
        plain.code = false
        plain.strikethrough = false
        return plain.attributes(sheet: sheet, sourceRange: nil)
    }

    private func colorRole(sheet: RenderStyleSheet) -> RenderStyleSheet.ColorRole {
        if dimmed {
            return .secondary
        }
        switch tone {
        case .text: return sheet.spec(element).secondary ? .secondary : .text
        case .secondary: return .secondary
        case .accent: return .accent
        }
    }
}
