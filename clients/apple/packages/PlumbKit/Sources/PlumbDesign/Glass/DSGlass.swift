import SwiftUI

/// Liquid Glass for chrome only: toolbar, sidebar, floating controls, palette (APP_DESIGN §5.2).
/// Never in scroll content. Reduce Transparency substitutes `bg.raised` + a 1pt strong separator + the e2 shadow.
public extension View {
    func dsGlass(in shape: some Shape, tint: Color? = nil) -> some View {
        modifier(DSGlassModifier(shape: AnyShape(shape), tint: tint))
    }
}

private struct DSGlassModifier: ViewModifier {
    @Environment(\.dsOverrides) private var overrides
    @Environment(\.accessibilityReduceTransparency) private var systemReduceTransparency
    let shape: AnyShape
    let tint: Color?

    func body(content: Content) -> some View {
        if overrides.reduceTransparency ?? systemReduceTransparency {
            content
                .background(Color.ds.bgRaised, in: shape)
                .overlay { shape.stroke(Color.ds.separatorStrong, lineWidth: DS.Stroke.width) }
                .dsElevation(.e2, in: shape)
        } else {
            content.glassEffect(.regular.tint(tint), in: shape)
        }
    }
}
