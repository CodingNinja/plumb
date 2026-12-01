#if os(macOS)
    import AppKit
    import CoreGraphics
    import Foundation
    import PlumbDesign

    /// The honest failure of a formula SwiftMath cannot read (APP_DESIGN §10.3): the TeX as written in SF Mono and a
    /// caption that says why there is no typeset formula.
    @MainActor
    enum MathFailure {
        /// A display failure sits in the same well as a failed diagram (§5.3.2): bg.sunken, radius 12, padding 16.
        static let radius: CGFloat = 12
        static let padding = DS.Space.l

        /// The plain sentence for a formula that cannot be set. The tool's own message is not here: it is the tooltip.
        static var caption: String {
            String(localized: "math.failure", table: "Math", bundle: .module)
        }

        /// The tooltip: the sentence, then what the typesetter said, for anyone who wants to fix the TeX.
        static func tooltip(message: String) -> String {
            caption + "\n" + String(localized: "math.failure.detail \(message)", table: "Math", bundle: .module)
        }

        static func source(_ tex: String, sheet: RenderStyleSheet, code: Bool = false) -> NSAttributedString {
            NSAttributedString(string: tex, attributes: [
                .font: code ? sheet.font(.inlineCode, code: true) : sheet.font(.codeBlock),
                .foregroundColor: DSPlatformColor.ds.labelPrimary,
            ])
        }

        static func captionText(sheet: RenderStyleSheet) -> NSAttributedString {
            NSAttributedString(string: caption, attributes: [
                .font: sheet.font(.footnoteBlock),
                .foregroundColor: DSPlatformColor.ds.labelSecondary,
            ])
        }

        private static let options: NSString.DrawingOptions = [.usesLineFragmentOrigin, .usesFontLeading]

        static func heights(tex: String, width: CGFloat, sheet: RenderStyleSheet) -> (source: CGFloat, caption: CGFloat) {
            let bounds = CGSize(width: max(width - 2 * padding, 1), height: .greatestFiniteMagnitude)
            return (
                source(tex, sheet: sheet).boundingRect(with: bounds, options: options).height.rounded(.up),
                captionText(sheet: sheet).boundingRect(with: bounds, options: options).height.rounded(.up)
            )
        }

        static func blockHeight(tex: String, width: CGFloat, sheet: RenderStyleSheet) -> CGFloat {
            let parts = heights(tex: tex, width: width, sheet: sheet)
            return parts.source + DS.Space.s + parts.caption + 2 * padding
        }

        /// An inline failure is the TeX in SF Mono, in the line; the sentence is its tooltip and VoiceOver label.
        static func inlineSize(tex: String, sheet: RenderStyleSheet) -> CGSize {
            let text = source(tex, sheet: sheet, code: true)
            return CGSize(width: text.size().width.rounded(.up), height: text.size().height.rounded(.up))
        }

        static func drawBlock(tex: String, sheet: RenderStyleSheet, in bounds: CGRect, appearance: NSAppearance) {
            DSPlatformColor.ds.bgSunken.setFill()
            NSBezierPath(roundedRect: bounds, xRadius: radius, yRadius: radius).fill()
            ReaderWellBorder.strokeIfNeeded(bounds, radius: radius, appearance: appearance)
            let inner = bounds.insetBy(dx: padding, dy: padding)
            let parts = heights(tex: tex, width: bounds.width, sheet: sheet)
            source(tex, sheet: sheet).draw(with: CGRect(x: inner.minX, y: inner.minY, width: inner.width, height: parts.source), options: options)
            captionText(sheet: sheet).draw(
                with: CGRect(x: inner.minX, y: inner.minY + parts.source + DS.Space.s, width: inner.width, height: parts.caption),
                options: options
            )
        }
    }
#endif
