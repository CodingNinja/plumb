import Foundation
import PlumbClient
import PlumbDesign
#if canImport(AppKit)
    import AppKit
#elseif canImport(UIKit)
    import UIKit
#endif

/// Edits on built text that need platform attributes (paragraph styles, fonts), which are not Sendable and so are
/// changed through NSAttributedString and bridged back with the Plumb scope (the way RenderStyleSheet bridges them).
enum ExtrasText {
    /// Calls `edit` for every paragraph of `text` with its mutable paragraph style, whether it is the first and
    /// whether it is the last. A paragraph without a style gets the body style.
    static func restyleParagraphs(
        _ text: AttributedString,
        sheet: RenderStyleSheet,
        edit: (NSMutableParagraphStyle, _ first: Bool, _ last: Bool) -> Void
    ) -> AttributedString {
        guard !text.characters.isEmpty, let bridged = try? NSAttributedString(text, including: \.plumb) else { return text }
        let mutable = NSMutableAttributedString(attributedString: bridged)
        var paragraphs: [NSRange] = []
        (mutable.string as NSString).enumerateSubstrings(in: NSRange(location: 0, length: mutable.length), options: .byParagraphs) { _, _, enclosing, _ in
            paragraphs.append(enclosing)
        }
        for (index, range) in paragraphs.enumerated() {
            let existing = mutable.attribute(.paragraphStyle, at: range.location, effectiveRange: nil) as? NSParagraphStyle
            let style = (existing ?? sheet.paragraphStyle(.body, indent: 0)).mutableCopy() as? NSMutableParagraphStyle ?? NSMutableParagraphStyle()
            edit(style, index == 0, index == paragraphs.count - 1)
            mutable.addAttribute(.paragraphStyle, value: style, range: range)
        }
        return (try? AttributedString(mutable, including: \.plumb)) ?? text
    }

    /// Moves every paragraph right by `indent` (head, first line and tab stops) and pulls the right edge in by `tail`.
    static func inset(_ style: NSMutableParagraphStyle, by indent: CGFloat, tail: CGFloat = 0) {
        style.firstLineHeadIndent += indent
        style.headIndent += indent
        style.tabStops = style.tabStops.map { NSTextTab(textAlignment: $0.alignment, location: $0.location + indent, options: $0.options) }
        if tail != 0 {
            style.tailIndent = (style.tailIndent > 0 ? style.tailIndent : 0) - tail
        }
    }

    /// Scales the font of every run by `scale` and raises it by `baseline` points (superscript and subscript).
    static func scaleFonts(_ text: AttributedString, by scale: CGFloat, baseline: CGFloat) -> AttributedString {
        guard !text.characters.isEmpty, let bridged = try? NSAttributedString(text, including: \.plumb) else { return text }
        let mutable = NSMutableAttributedString(attributedString: bridged)
        mutable.enumerateAttribute(.font, in: NSRange(location: 0, length: mutable.length)) { value, range, _ in
            guard let font = value as? DSPlatformFont else { return }
            let scaled: DSPlatformFont? = DSPlatformFont(descriptor: font.fontDescriptor, size: (font.pointSize * scale * 100).rounded() / 100)
            if let scaled {
                mutable.addAttribute(.font, value: scaled, range: range)
            }
        }
        mutable.addAttribute(.baselineOffset, value: baseline, range: NSRange(location: 0, length: mutable.length))
        return (try? AttributedString(mutable, including: \.plumb)) ?? text
    }

    /// Raises (or lowers) every run of `text` by `baseline` points.
    static func offsetBaseline(_ text: AttributedString, by baseline: CGFloat) -> AttributedString {
        guard !text.characters.isEmpty, let bridged = try? NSAttributedString(text, including: \.plumb) else { return text }
        let mutable = NSMutableAttributedString(attributedString: bridged)
        mutable.addAttribute(.baselineOffset, value: baseline, range: NSRange(location: 0, length: mutable.length))
        return (try? AttributedString(mutable, including: \.plumb)) ?? text
    }

    /// Sets the colour of every run of `text`.
    static func colored(_ text: AttributedString, _ color: DSPlatformColor) -> AttributedString {
        var text = text
        let whole = text.startIndex ..< text.endIndex
        text[whole][PlatformAttributes.ForegroundColorAttribute.self] = color
        return text
    }

    /// Stamps the block id on every run of `text` (children built as top-level blocks of their own carry their own
    /// id, but belong to the extension block that holds them).
    static func stampingBlockID(_ text: AttributedString, _ blockID: String) -> AttributedString {
        var text = text
        let whole = text.startIndex ..< text.endIndex
        text[whole][AttributeScopes.PlumbAttributes.BlockIDAttribute.self] = blockID
        return text
    }
}
