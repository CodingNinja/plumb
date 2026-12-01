import CoreGraphics
import Foundation
import PlumbClient
import PlumbDesign
#if os(macOS)
    import AppKit
#endif

public extension AttachmentKind {
    /// A callout's glyph in its tint (APP_DESIGN §5.3.2).
    static let calloutGlyph = AttachmentKind(rawValue: "callout.glyph")
    /// The disclosure chevron of a `<details>` block.
    static let disclosure = AttachmentKind(rawValue: "details.disclosure")
    /// The image glyph in front of an image's alt-text caption (no image bytes are available to the reader yet).
    static let imageGlyph = AttachmentKind(rawValue: "image.glyph")
}

/// What one symbol attachment shows.
struct ExtrasSymbol: Sendable, Hashable {
    enum Color: Sendable, Hashable {
        case tint(CalloutStyle.Tint)
        case secondary
    }

    var name: String
    var color: Color
    var label: String
}

/// Draws the small SF Symbol attachments of this folder: a callout's glyph, a details chevron and an image's glyph. The
/// builder puts an inline attachment character with a descriptor of the provider's kind where the symbol goes; the
/// descriptor's source says which symbol (the callout's type, the details block's `open`, the image's state).
public struct ExtrasSymbolProvider: RenderAttachmentProvider {
    public let kind: AttachmentKind

    public init(kind: AttachmentKind) {
        self.kind = kind
    }

    /// One provider per attachment kind of this folder.
    public static let all = [ExtrasSymbolProvider(kind: .calloutGlyph), ExtrasSymbolProvider(kind: .disclosure), ExtrasSymbolProvider(kind: .imageGlyph)]

    /// The glyph is a square one body size wide, like a task marker.
    public static func size(for context: RenderContext) -> CGSize {
        let side = DSReaderTypography(baseSize: context.baseSize, style: context.style == .editorial ? .editorial : .technical).spec(.body).size
        return CGSize(width: side, height: side)
    }

    static func symbol(for descriptor: AttachmentDescriptor) -> ExtrasSymbol {
        switch (descriptor.kind, descriptor.source) {
        case let (.calloutGlyph, .block(block)):
            if case let .callout(callout) = block.data {
                let style = CalloutStyle(callout)
                return ExtrasSymbol(name: style.symbolName, color: .tint(style.tint), label: style.glyphLabel)
            }
        case let (.disclosure, .block(block)):
            if case .details = block.data {
                return ExtrasSymbol(name: "chevron.down", color: .secondary, label: String(localized: "details.disclosure", table: "Extras", bundle: .module))
            }
        case let (.imageGlyph, .inline(inline)):
            if case let .image(image) = inline.data {
                return ExtrasSymbol(
                    name: image.remoteBlocked ? "network.slash" : "photo",
                    color: .secondary,
                    label: image.remoteBlocked ? String(localized: "image.remoteBlocked", table: "Extras", bundle: .module) : String(localized: "image.glyph", table: "Extras", bundle: .module)
                )
            }
        default:
            break
        }
        return ExtrasSymbol(name: "questionmark.square", color: .secondary, label: "")
    }

    @MainActor public func size(for _: AttachmentDescriptor, width _: CGFloat, context: RenderContext) -> CGSize {
        Self.size(for: context)
    }

    #if os(macOS)
        @MainActor public func makeView(for attachment: AttachmentDescriptor, context: RenderContext) -> NSView {
            let symbol = Self.symbol(for: attachment)
            let side = Self.size(for: context).width
            let image = NSImage(systemSymbolName: symbol.name, accessibilityDescription: symbol.label)?
                .withSymbolConfiguration(NSImage.SymbolConfiguration(pointSize: side * 0.9, weight: .regular))
            let view = NSImageView(frame: CGRect(origin: .zero, size: Self.size(for: context)))
            view.image = image
            view.contentTintColor = switch symbol.color {
            case let .tint(tint): tint.color
            case .secondary: DSPlatformColor.ds.labelSecondary
            }
            view.imageScaling = .scaleProportionallyDown
            view.setAccessibilityLabel(symbol.label)
            return view
        }
    #endif
}
