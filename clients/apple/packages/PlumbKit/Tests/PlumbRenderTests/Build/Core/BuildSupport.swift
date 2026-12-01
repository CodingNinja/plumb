import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender

/// Reads a built block the way TextKit will: as an NSAttributedString with the Plumb scope (fonts, colours,
/// paragraph styles and the plumb.* keys).
struct BuiltText {
    let attributed: AttributedString
    let ns: NSAttributedString

    init(_ block: RenderDocument.Block) throws {
        try self.init(block.text)
    }

    init(_ text: AttributedString) throws {
        attributed = text
        ns = try NSAttributedString(text, including: \.plumb)
    }

    var string: String { ns.string }

    /// The UTF-16 location of the first occurrence of `text`.
    func location(of text: String) -> Int? {
        let found = (ns.string as NSString).range(of: text)
        return found.location == NSNotFound ? nil : found.location
    }

    func attributes(at text: String) -> [NSAttributedString.Key: Any] {
        guard let location = location(of: text) else { return [:] }
        return ns.attributes(at: location, effectiveRange: nil)
    }

    func font(at text: String) -> NSFont? {
        attributes(at: text)[.font] as? NSFont
    }

    func color(at text: String) -> String? {
        (attributes(at: text)[.foregroundColor] as? NSColor).map(Self.name(of:))
    }

    func background(at text: String) -> String? {
        (attributes(at: text)[.backgroundColor] as? NSColor).map(Self.name(of:))
    }

    func underline(at text: String) -> (style: Int, color: String?)? {
        let attributes = attributes(at: text)
        guard let style = attributes[.underlineStyle] as? Int else { return nil }
        return (style, (attributes[.underlineColor] as? NSColor).map(Self.name(of:)))
    }

    func paragraph(at text: String) -> NSParagraphStyle? {
        attributes(at: text)[.paragraphStyle] as? NSParagraphStyle
    }

    /// A Plumb attribute at the first occurrence of `text`.
    func plumb<K: AttributedStringKey>(_ key: K.Type, at text: String) -> K.Value? where K.Value: Sendable {
        guard let range = attributed.range(of: text) else { return nil }
        return attributed[range].runs.first.flatMap { $0[key] }
    }

    /// The design-system name of an asset colour ("DS/reader.text").
    static func name(of color: NSColor) -> String {
        color.type == .catalog ? color.colorNameComponent : color.description
    }
}

enum DSName {
    static let text = "DS/reader.text"
    static let secondary = "DS/label.secondary"
    static let tertiary = "DS/label.tertiary"
    static let accent = "DS/accent"
    /// The accent follows the system accent colour (qa-05, HIG): text drawn in it reads back as the system colour's name.
    static let systemAccent = "controlAccentColor"
    static let act = "DS/signal.act"
    static let sunken = "DS/bg.sunken"
}

extension NSFont {
    var isItalic: Bool { fontDescriptor.symbolicTraits.contains(.italic) }
    var isMonospaced: Bool { fontDescriptor.symbolicTraits.contains(.monoSpace) }
    var weight: NSFont.Weight {
        let traits = fontDescriptor.object(forKey: .traits) as? [NSFontDescriptor.TraitKey: Any]
        return NSFont.Weight((traits?[.weight] as? NSNumber)?.doubleValue ?? 0)
    }
}

extension RenderDocument {
    /// The installed text, as TextKit counts it (UTF-16).
    var installedUTF16: [UInt16] {
        Array(blocks.map { String($0.text.characters) }.joined().utf16)
    }
}

/// Every text-carrying inline of a block tree with the text the tree holds for it, in reading order.
enum TreeWalk {
    static func blocks(_ blocks: [RenderBlock]) -> [RenderBlock] {
        blocks.flatMap { block -> [RenderBlock] in
            switch block.data {
            case let .blockquote(quote): [block] + Self.blocks(quote.children)
            case let .list(list): [block] + list.items.flatMap { Self.blocks($0.children) }
            case let .callout(callout): [block] + Self.blocks(callout.children)
            case let .details(details): [block] + Self.blocks(details.children)
            case let .footnoteDefinition(footnote): [block] + Self.blocks(footnote.children)
            default: [block]
            }
        }
    }

    static func inlines(of block: RenderBlock) -> [RenderInline] {
        switch block.data {
        case let .paragraph(paragraph): paragraph.inlines
        case let .heading(heading): heading.inlines
        default: []
        }
    }

    /// Inlines whose run text is verbatim source (text and mentions), through spans and links.
    static func verbatim(_ inlines: [RenderInline]) -> [(RenderInline, String)] {
        inlines.flatMap { inline -> [(RenderInline, String)] in
            switch inline.data {
            case let .text(text): [(inline, text.text)]
            case let .mention(mention): [(inline, mention.text)]
            case let .emphasis(span), let .strong(span), let .strikethrough(span): verbatim(span.children)
            case let .link(link): verbatim(link.children)
            case let .htmlInline(html): verbatim(html.children)
            default: []
            }
        }
    }

    /// Every inline, through children.
    static func all(_ inlines: [RenderInline]) -> [RenderInline] {
        inlines.flatMap { inline -> [RenderInline] in
            switch inline.data {
            case let .emphasis(span), let .strong(span), let .strikethrough(span): [inline] + all(span.children)
            case let .link(link): [inline] + all(link.children)
            case let .htmlInline(html): [inline] + all(html.children)
            default: [inline]
            }
        }
    }
}
