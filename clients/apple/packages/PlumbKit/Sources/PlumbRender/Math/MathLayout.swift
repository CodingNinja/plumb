#if os(macOS)
    import AppKit
    import CoreGraphics
    import Foundation
    import PlumbDesign

    /// How one math attachment is set at a given width: the font size, what SwiftMath made of it (or why not), and the
    /// box the attachment occupies.
    @MainActor
    struct MathLayout {
        var tex: String
        var isInline: Bool
        var fontSize: CGFloat
        var typesetting: MathTypesetting
        var size: CGSize
        /// Below the baseline; zero for a block or a failure.
        var descent: CGFloat
        /// A display formula still wider than the page after shrinking: its right edge fades out instead of being cut.
        var overflows = false

        /// The attachment had no readable TeX at all (a descriptor of another kind).
        static let unreadable = MathLayout(tex: "", isInline: false, fontSize: 0, typesetting: .failed("not a formula"), size: .zero, descent: 0)

        init(tex: String, isInline: Bool, fontSize: CGFloat, typesetting: MathTypesetting, size: CGSize, descent: CGFloat) {
            self.tex = tex
            self.isInline = isInline
            self.fontSize = fontSize
            self.typesetting = typesetting
            self.size = size
            self.descent = descent
        }

        init?(attachment: AttachmentDescriptor, width: CGFloat, context: RenderContext) {
            guard let source = attachment.mathSource else { return nil }
            let sheet = MathTypesetter.sheet(for: context)
            // §5.3.2: math is 1.05x body.
            let nominal = sheet.spec(.math).size
            tex = source.tex
            isInline = source.isInline
            if source.isInline {
                fontSize = nominal
                typesetting = MathTypesetter.measure(tex: tex, size: nominal, inline: true)
                switch typesetting {
                case let .set(width, ascent, descent):
                    size = CGSize(width: width, height: ascent + descent)
                    self.descent = descent
                case .failed:
                    size = MathFailure.inlineSize(tex: tex, sheet: sheet)
                    descent = 0
                }
            } else {
                let natural = MathTypesetter.measure(tex: tex, size: nominal, inline: false)
                var chosen = nominal
                var result = natural
                if case let .set(naturalWidth, _, _) = natural, naturalWidth > width {
                    chosen = nominal * max(MathAttachmentProvider.minimumFit, width / naturalWidth)
                    result = MathTypesetter.measure(tex: tex, size: chosen, inline: false)
                }
                fontSize = chosen
                typesetting = result
                if case let .set(setWidth, _, _) = result, setWidth > width { overflows = true }
                descent = 0
                switch result {
                case let .set(_, ascent, descent):
                    size = CGSize(width: width, height: max(ascent + descent, nominal) + 2 * MathAttachmentProvider.blockPadding)
                case .failed:
                    size = CGSize(width: width, height: MathFailure.blockHeight(tex: tex, width: width, sheet: sheet))
                }
            }
        }
    }
#endif
