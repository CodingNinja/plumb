import CoreGraphics
import Foundation
import PlumbDesign
#if os(macOS)
    import AppKit
#endif

/// Draws `.math` attachments with SwiftMath in Latin Modern Math at 1.05x body (APP_DESIGN §5.3.2, §10.3): inline
/// formulas in text style on the line's baseline, display formulas centred on the measure. A formula SwiftMath
/// cannot read is shown as its TeX in SF Mono with an honest caption, never as a blank.
public struct MathAttachmentProvider: InlineBaselineProviding {
    public let kind = AttachmentKind.math

    /// A display formula is never scaled below this share of its size; a wider one is clipped at the wide measure.
    static let minimumFit: CGFloat = 0.6
    /// Air above and below a display formula.
    static let blockPadding = DS.Space.s

    public init() {}

    @MainActor public func size(for attachment: AttachmentDescriptor, width: CGFloat, context: RenderContext) -> CGSize {
        #if os(macOS)
            guard let layout = MathLayout(attachment: attachment, width: width, context: context) else {
                return attachment.sizeHint ?? .zero
            }
            return layout.size
        #else
            return attachment.sizeHint ?? .zero
        #endif
    }

    @MainActor public func baselineDescent(for attachment: AttachmentDescriptor, context: RenderContext) -> CGFloat {
        #if os(macOS)
            guard let layout = MathLayout(attachment: attachment, width: DS.Reader.wideMeasure, context: context), layout.isInline else { return 0 }
            return layout.descent
        #else
            return 0
        #endif
    }

    #if os(macOS)
        @MainActor public func makeView(for attachment: AttachmentDescriptor, context: RenderContext) -> NSView {
            let width = attachment.sizeHint?.width ?? DS.Reader.wideMeasure
            guard let layout = MathLayout(attachment: attachment, width: width, context: context) else {
                return MathView(layout: .unreadable, context: context)
            }
            return MathView(layout: layout, context: context)
        }
    #endif
}
