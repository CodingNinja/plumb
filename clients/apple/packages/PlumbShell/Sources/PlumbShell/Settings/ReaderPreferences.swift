import CoreGraphics
import Foundation
import PlumbRender

/// How documents read, as Settings > General sets it: the type style and the text size. Every reader window builds its
/// first page with these and follows a change at once; the View menu (Zoom In, Zoom Out, Actual Size, Reader > Style)
/// writes the same two values, so the menu and Settings are always in step.
public enum ReaderPreferences {
    public static let styleKey = "reader.style"
    public static let textSizeKey = "reader.textSize"

    /// The sizes the reader allows, one point apart (the steps ⌘+ and ⌘− take).
    public static let textSizes: ClosedRange<CGFloat> = RenderContext.baseSizes
    public static let defaultTextSize: CGFloat = RenderContext.defaultBaseSize

    public static func style(in defaults: UserDefaults = .standard) -> RenderContext.Style {
        defaults.string(forKey: styleKey).flatMap(RenderContext.Style.init(rawValue:)) ?? .technical
    }

    /// The stored size, rounded to a whole step and kept inside the allowed range; 15 when nothing is stored.
    public static func textSize(in defaults: UserDefaults = .standard) -> CGFloat {
        guard let stored = defaults.object(forKey: textSizeKey) as? Double else { return defaultTextSize }
        return clamped(CGFloat(stored))
    }

    public static func clamped(_ size: CGFloat) -> CGFloat {
        min(max(size.rounded(), textSizes.lowerBound), textSizes.upperBound)
    }

    public static func setStyle(_ style: RenderContext.Style, in defaults: UserDefaults = .standard) {
        defaults.set(style.rawValue, forKey: styleKey)
    }

    public static func setTextSize(_ size: CGFloat, in defaults: UserDefaults = .standard) {
        defaults.set(Double(clamped(size)), forKey: textSizeKey)
    }

    /// What a reader window starts from.
    public static func context(in defaults: UserDefaults = .standard) -> RenderContext {
        RenderContext(baseSize: textSize(in: defaults), style: style(in: defaults))
    }
}
