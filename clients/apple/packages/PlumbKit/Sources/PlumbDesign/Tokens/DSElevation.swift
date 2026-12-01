import SwiftUI

public extension DS {
    /// Elevation for the content layer (APP_DESIGN §5.5). Dark mode separates cards by surface lightness more than shadow,
    /// so the dark opacities only need to be heavier to show at all.
    enum Elevation: CaseIterable, Sendable {
        /// None, plus a 0.5pt separator (default cards).
        case e0
        /// y1 blur3 (hover).
        case e1
        /// y4 blur12 (drag; the Reduce Transparency stand-in for glass).
        case e2
        /// y12 blur32 (custom panels when glass is off).
        case e3

        public struct Shadow: Sendable, Equatable {
            public let opacity: Double
            public let blur: CGFloat
            public let y: CGFloat
        }

        public func shadow(dark: Bool) -> Shadow? {
            switch self {
            case .e0: nil
            case .e1: Shadow(opacity: dark ? 0.40 : 0.06, blur: 3, y: 1)
            case .e2: Shadow(opacity: dark ? 0.50 : 0.10, blur: 12, y: 4)
            case .e3: Shadow(opacity: dark ? 0.60 : 0.16, blur: 32, y: 12)
            }
        }
    }
}

public extension View {
    /// Draws the elevation level around `shape`: the hairline for e0, a shadow for the rest.
    func dsElevation(_ level: DS.Elevation, in shape: some Shape = Rectangle()) -> some View {
        modifier(DSElevationModifier(level: level, shape: AnyShape(shape)))
    }
}

private struct DSElevationModifier: ViewModifier {
    @Environment(\.colorScheme) private var scheme
    let level: DS.Elevation
    let shape: AnyShape

    func body(content: Content) -> some View {
        if let shadow = level.shadow(dark: scheme == .dark) {
            content.shadow(color: .black.opacity(shadow.opacity), radius: shadow.blur, y: shadow.y)
        } else {
            content.overlay { shape.stroke(Color.ds.separator, lineWidth: DS.Metric.hairline) }
        }
    }
}
