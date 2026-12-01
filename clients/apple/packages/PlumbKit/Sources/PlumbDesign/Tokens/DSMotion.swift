import SwiftUI

public extension DS.Motion {
    /// Glass merges and splits use the system's own animation (APP_DESIGN §5.9).
    static let glassMorph: Animation = .default

    /// Reduce Motion turns every motion into the 0.15 s opacity crossfade (§5.9).
    static func resolved(_ animation: Animation, reduceMotion: Bool) -> Animation {
        reduceMotion ? reduced : animation
    }
}

public extension View {
    /// `animation(_:value:)` that honours Reduce Motion (system setting or `dsOverrides`).
    func dsAnimation(_ animation: Animation, value: some Equatable) -> some View {
        modifier(DSAnimationModifier(animation: animation, value: value))
    }
}

private struct DSAnimationModifier<Value: Equatable>: ViewModifier {
    @Environment(\.motionPolicy) private var motion
    let animation: Animation
    let value: Value

    func body(content: Content) -> some View {
        content.animation(motion.crossfaded(animation), value: value)
    }
}
