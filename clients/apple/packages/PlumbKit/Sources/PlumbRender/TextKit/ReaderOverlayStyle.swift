import Foundation
import PlumbDesign
#if os(macOS)
    import AppKit
#else
    import UIKit
#endif

/// Maps overlays to TextKit 2 rendering attributes (APP_DESIGN §10.3: overlays are rendering attributes on
/// NSTextLayoutManager, so they toggle without re-rendering or re-installing the document). Rendering attributes
/// draw only colours and lines: foreground and background colour, underline and strikethrough style and colour.
/// Gutter markers are not attributes; FragmentDecorations draw them from the same overlays.
public protocol ReaderOverlayStyling: Sendable {
    /// The attributes for one overlay over its installed range; nil draws nothing in the text.
    @MainActor func renderingAttributes(for overlay: RenderOverlay) -> [NSAttributedString.Key: Any]?
}

/// The core reader's overlay style: search hits and diff highlights as background tints. Claims, findings and
/// living references draw nothing here: references are the builder's underlines, claim and finding markers are the
/// gutter's (m6b-10), and the Claims lens is a style m6b-10 installs over this one.
public struct ReaderOverlayStyle: ReaderOverlayStyling {
    /// Tint strength of a search hit, and of the hit the find bar is on.
    static let searchHitAlpha: CGFloat = 0.22
    static let currentSearchHitAlpha: CGFloat = 0.45
    /// Tint strength of a diff highlight.
    static let diffAlpha: CGFloat = 0.16

    public init() {}

    public static let standard = ReaderOverlayStyle()

    @MainActor public func renderingAttributes(for overlay: RenderOverlay) -> [NSAttributedString.Key: Any]? {
        Self.attributes(for: overlay.state, differentiate: Self.differentiateWithoutColor)
    }

    /// The tints, plus a shape cue when the user asked for one (Differentiate Without Colour, audit ENG-14), as Xcode
    /// marks changes with more than colour: added text is underlined, removed text struck through, changed text
    /// underlined with a dashed line, and the find bar's current hit is underlined as well as stronger.
    static func attributes(for state: RenderOverlay.State, differentiate: Bool) -> [NSAttributedString.Key: Any]? {
        switch state {
        case let .searchHit(current):
            var attributes: [NSAttributedString.Key: Any] = [.backgroundColor: tint(DSPlatformColor.ds.accent, current ? currentSearchHitAlpha : searchHitAlpha)]
            if differentiate, current {
                attributes[.underlineStyle] = NSUnderlineStyle.thick.rawValue
                attributes[.underlineColor] = DSPlatformColor.ds.accent
            }
            return attributes
        case let .diffHighlight(change):
            var attributes: [NSAttributedString.Key: Any] = [.backgroundColor: tint(diffColor(change), diffAlpha)]
            if differentiate {
                switch change {
                case .added:
                    attributes[.underlineStyle] = NSUnderlineStyle.single.rawValue
                    attributes[.underlineColor] = diffColor(change)
                case .changed:
                    attributes[.underlineStyle] = NSUnderlineStyle.single.union(.patternDash).rawValue
                    attributes[.underlineColor] = diffColor(change)
                case .removed:
                    attributes[.strikethroughStyle] = NSUnderlineStyle.single.rawValue
                    attributes[.strikethroughColor] = diffColor(change)
                }
            }
            return attributes
        case .claim, .finding, .reference:
            return nil
        }
    }

    @MainActor static var differentiateWithoutColor: Bool {
        #if os(macOS)
            NSWorkspace.shared.accessibilityDisplayShouldDifferentiateWithoutColor
        #else
            UIAccessibility.shouldDifferentiateWithoutColor
        #endif
    }

    /// `color` at `alpha`, resolved for the appearance it is drawn in (a plain `withAlphaComponent` on an asset colour
    /// resolves once, against the system appearance, and is wrong in a window whose appearance differs).
    static func tint(_ color: DSPlatformColor, _ alpha: CGFloat) -> DSPlatformColor {
        #if os(macOS)
            DSPlatformColor(name: nil) { appearance in
                var resolved = color
                appearance.performAsCurrentDrawingAppearance {
                    resolved = (color.usingColorSpace(.sRGB) ?? color).withAlphaComponent(alpha)
                }
                return resolved
            }
        #else
            DSPlatformColor { traits in color.resolvedColor(with: traits).withAlphaComponent(alpha) }
        #endif
    }

    static func diffColor(_ change: RenderOverlay.DiffChange) -> DSPlatformColor {
        switch change {
        case .added: DSPlatformColor.ds.signalOk
        case .changed: DSPlatformColor.ds.signalWatch
        case .removed: DSPlatformColor.ds.signalAct
        }
    }
}
