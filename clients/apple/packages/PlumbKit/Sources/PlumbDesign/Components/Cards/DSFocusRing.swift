import SwiftUI

/// The custom card focus ring (APP_DESIGN §5.11, V5): 3pt accent at a 2pt outset, its inner edge following the card's
/// radius plus 2 so it stays concentric (`DS.Radius.l + 2` on a 14pt card = 16). Drawn outside the card's bounds,
/// so a clipping ancestor would cut it; the cards' hosts must not clip.
public enum DSFocusRing {
    public static let width: CGFloat = 3
    public static let outset: CGFloat = 2

    /// Inner-edge radius of the ring around a shape of `cornerRadius`.
    public static func innerRadius(for cornerRadius: CGFloat) -> CGFloat { cornerRadius + outset }
    /// Radius of the outer edge.
    public static func outerRadius(for cornerRadius: CGFloat) -> CGFloat { cornerRadius + outset + width }
}

public extension View {
    /// Makes the view keyboard-focusable and draws the DS focus ring around it while it has focus. The system ring is
    /// switched off for this view because the custom ring replaces it.
    func dsFocusRing(cornerRadius: CGFloat = DS.Radius.l) -> some View {
        modifier(DSFocusRingModifier(cornerRadius: cornerRadius, forced: nil))
    }

    /// The ring drawn as if focus were `isFocused` (snapshots).
    internal func dsFocusRing(cornerRadius: CGFloat = DS.Radius.l, forced: Bool?) -> some View {
        modifier(DSFocusRingModifier(cornerRadius: cornerRadius, forced: forced))
    }
}

private struct DSFocusRingModifier: ViewModifier {
    let cornerRadius: CGFloat
    let forced: Bool?

    func body(content: Content) -> some View {
        Ring(cornerRadius: cornerRadius, forced: forced) { content }
            .focusable()
            .focusEffectDisabled()
    }

    /// Reads `isFocused`, which SwiftUI sets for the descendants of the focusable view.
    private struct Ring<Content: View>: View {
        @Environment(\.isFocused) private var isFocused
        let cornerRadius: CGFloat
        let forced: Bool?
        @ViewBuilder let content: Content

        var body: some View {
            content.overlay {
                if forced ?? isFocused {
                    let outer = DSFocusRing.outerRadius(for: cornerRadius)
                    let grow = DSFocusRing.outset + DSFocusRing.width
                    RoundedRectangle(cornerRadius: outer, style: .continuous)
                        .strokeBorder(Color.ds.accent, lineWidth: DSFocusRing.width)
                        .padding(-grow)
                        .allowsHitTesting(false)
                        .accessibilityHidden(true)
                }
            }
        }
    }
}
