import CoreGraphics
import Foundation
import PlumbClient

/// The attachment kinds' view of an attachment descriptor: the TeX it carries and whether it sits in a line.
extension AttachmentDescriptor {
    /// The TeX source and placement of a `.math` attachment; nil for other kinds.
    var mathSource: (tex: String, isInline: Bool)? {
        guard kind == .math else { return nil }
        switch source {
        case let .block(block):
            guard case let .math(math) = block.data else { return nil }
            return (math.tex, false)
        case let .inline(inline):
            guard case let .math(math) = inline.data else { return nil }
            return (math.tex, true)
        }
    }
}

/// An inline attachment provider that knows how far its content hangs below the text baseline. The reader's
/// attachment bounds use it to align the attachment to the baseline (APP_DESIGN §10.3); providers that do not
/// conform are centred on the cap height as before.
public protocol InlineBaselineProviding: RenderAttachmentProvider {
    /// The distance from the baseline down to the bottom of the attachment, in points (positive below).
    @MainActor func baselineDescent(for attachment: AttachmentDescriptor, context: RenderContext) -> CGFloat
}
