import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// The core-blocks page through a plain TextKit 2 NSTextView (not the reader view, which is m6b-05's), in the four
/// appearance modes: it pins fonts, colours, spacing, markers and underlines as the builder emits them. Block-quote
/// bars and the rule line are drawn by the reader's layout fragment, so they do not show here.
@MainActor
@Suite("Core blocks snapshot")
struct CoreBlocksSnapshotTests {
    static let size = CGSize(width: 640, height: 980)

    @Test func coreBlocksPageInFourModes() async throws {
        let built = CoreBlocksPage.make()
        let document = try await RenderService().build(firstPage: built.page, context: .standard, extensions: .core)
        let text = try Self.installable(document)
        assertDSSnapshot(of: { _ in Self.textView(text) }, named: "core-blocks", size: Self.size)
    }

    /// The installed text, with task markers drawn by the core provider's symbols (the reader hosts the provider's
    /// view instead).
    static func installable(_ document: RenderDocument) throws -> NSAttributedString {
        let text = NSMutableAttributedString()
        for block in document.blocks {
            try text.append(NSAttributedString(block.text, including: \.plumb))
        }
        let key = NSAttributedString.Key(AttributeScopes.PlumbAttributes.AttachmentAttribute.name)
        var markers: [(NSRange, AttachmentDescriptor)] = []
        text.enumerateAttribute(key, in: NSRange(location: 0, length: text.length)) { value, range, _ in
            if let descriptor = value as? AttachmentDescriptor {
                markers.append((range, descriptor))
            }
        }
        for (range, descriptor) in markers.reversed() {
            let provider = TaskMarkerAttachmentProvider(done: descriptor.kind == .taskDone)
            let attachment = NSTextAttachment()
            let side = TaskMarkerAttachmentProvider.size(for: .standard).width
            attachment.image = tinted(provider.symbolName, side: side)
            attachment.bounds = CGRect(x: 0, y: -2, width: side, height: side)
            let replacement = NSMutableAttributedString(attachment: attachment)
            replacement.addAttributes(text.attributes(at: range.location, effectiveRange: nil), range: NSRange(location: 0, length: replacement.length))
            text.replaceCharacters(in: range, with: replacement)
        }
        return text
    }

    /// The symbol in accent, drawn monochrome (the checkmark stays a knockout) and resolved at draw time, so it
    /// follows the view's appearance.
    static func tinted(_ symbol: String, side: CGFloat) -> NSImage {
        let symbolImage = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)?
            .withSymbolConfiguration(NSImage.SymbolConfiguration(pointSize: side, weight: .regular))
        return NSImage(size: CGSize(width: side, height: side), flipped: false) { rect in
            symbolImage?.draw(in: rect)
            NSColor.ds.accent.set()
            rect.fill(using: .sourceAtop)
            return true
        }
    }

    static func textView(_ text: NSAttributedString) -> NSView {
        let view = NSTextView(usingTextLayoutManager: true)
        precondition(view.textLayoutManager != nil, "the harness must stay on TextKit 2")
        view.frame = CGRect(origin: .zero, size: size)
        view.isEditable = false
        view.isSelectable = true
        view.drawsBackground = true
        view.backgroundColor = NSColor.ds.bgReader
        view.textContainerInset = CGSize(width: DS.Reader.sidePaddingMac, height: DS.Space.l)
        view.textContainer?.widthTracksTextView = true
        view.textContentStorage?.textStorage?.setAttributedString(text)
        return view
    }
}
