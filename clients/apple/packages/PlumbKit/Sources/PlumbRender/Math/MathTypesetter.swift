#if os(macOS)
    import AppKit
    import CoreGraphics
    import Foundation
    import SwiftMath

    /// What SwiftMath makes of one formula: its box, split at the baseline, or why it could not be typeset.
    enum MathTypesetting: Equatable {
        case set(width: CGFloat, ascent: CGFloat, descent: CGFloat)
        case failed(String)

        var height: CGFloat {
            if case let .set(_, ascent, descent) = self { ascent + descent } else { 0 }
        }
    }

    /// Measures formulas with SwiftMath in Latin Modern Math (bundled with SwiftMath; licence in Resources/Math).
    /// Typesetting is cheap but runs on the main actor with the rest of the reader's attachments, so results are
    /// remembered by formula, size and mode.
    @MainActor
    enum MathTypesetter {
        private struct Key: Hashable {
            var tex: String
            var size: CGFloat
            var inline: Bool
        }

        /// Least recently used out first: a long document that passes the limit loses its oldest formulas, not all of them.
        private static var cache: [Key: (result: MathTypesetting, stamp: Int)] = [:]
        private static var clock = 0
        static let cacheLimit = 512
        private static var sheets: [RenderContext: RenderStyleSheet] = [:]

        /// The style sheet of a context, made once: building one per formula was most of a measure's cost.
        static func sheet(for context: RenderContext) -> RenderStyleSheet {
            if let known = sheets[context] { return known }
            if sheets.count >= 8 { sheets.removeAll() }
            let sheet = RenderStyleSheet(context: context)
            sheets[context] = sheet
            return sheet
        }

        /// Formulas currently remembered (for tests).
        static var cachedCount: Int { cache.count }

        /// Our own font manager: SwiftMath's shared `MTFontManager.manager` is a mutable static, which Swift 6 strict
        /// concurrency refuses to reference (V12, decisions/verify/V12.md).
        private static let fonts = MTFontManager()

        static func font(size: CGFloat) -> MTFont? {
            fonts.latinModernFont(withSize: size)
        }

        /// A label set up to draw `tex`: Latin Modern Math at `size`, text style inline, display style in a block.
        static func makeLabel(tex: String, size: CGFloat, inline: Bool) -> MTMathUILabel {
            let label = MTMathUILabel()
            label.fontSize = size
            if let latinModern = font(size: size) {
                label.font = latinModern
            }
            label.labelMode = inline ? .text : .display
            label.displayErrorInline = false
            label.latex = tex
            return label
        }

        static func measure(tex: String, size: CGFloat, inline: Bool) -> MathTypesetting {
            let key = Key(tex: tex, size: size, inline: inline)
            clock += 1
            if let known = cache[key] {
                cache[key] = (known.result, clock)
                return known.result
            }
            let result = typeset(tex: tex, size: size, inline: inline)
            if cache.count >= cacheLimit {
                // Drop the oldest eighth in one go, so the sort is paid once in a while, not on every call.
                for (old, _) in cache.sorted(by: { $0.value.stamp < $1.value.stamp }).prefix(cacheLimit / 8) { cache[old] = nil }
            }
            cache[key] = (result, clock)
            return result
        }

        private static func typeset(tex: String, size: CGFloat, inline: Bool) -> MathTypesetting {
            var parseError: NSError?
            guard MTMathListBuilder.build(fromString: tex, error: &parseError) != nil else {
                return .failed(parseError?.localizedDescription ?? "unreadable TeX")
            }
            let label = makeLabel(tex: tex, size: size, inline: inline)
            label.frame = CGRect(origin: .zero, size: label.fittingSize)
            label.layout()
            guard let display = label.displayList else { return .failed("nothing to typeset") }
            return .set(width: display.width.rounded(.up), ascent: display.ascent.rounded(.up), descent: display.descent.rounded(.up))
        }
    }
#endif
