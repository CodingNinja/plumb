import SwiftUI
#if canImport(AppKit)
import AppKit
#endif

/// The one place Plumb decides whether to animate (APP_DESIGN §5.9).
///
/// Every motion in the design system asks this policy instead of reading Reduce Motion itself. Resolution order, first
/// that is set wins: `MotionPolicy.override` (tests), `dsOverrides.reduceMotion` (snapshots, previews), then the system
/// Reduce Motion setting.
public struct MotionPolicy: Sendable, Equatable {
    /// True when motion should be replaced by a plain fade or by the final state.
    public let reduces: Bool

    public init(reduces: Bool) { self.reduces = reduces }

    /// Motion as designed.
    public static let full = MotionPolicy(reduces: false)
    /// Reduce Motion on.
    public static let reduce = MotionPolicy(reduces: true)

    /// Whether to run an animation at all.
    public var animates: Bool { !reduces }

    /// The animation itself, or nil under Reduce Motion (the view jumps to its final state).
    public func animation(_ animation: Animation) -> Animation? {
        reduces ? nil : animation
    }

    /// The animation, or the short crossfade under Reduce Motion (APP_DESIGN §5.9).
    public func crossfaded(_ animation: Animation) -> Animation {
        reduces ? DS.Motion.reduced : animation
    }

    /// The transition, or a plain fade under Reduce Motion.
    public func transition(_ transition: AnyTransition) -> AnyTransition {
        reduces ? .opacity : transition
    }

    /// Combines the settings by the documented order. `override` is nil when no test has set one.
    public static func resolve(system: Bool, dsOverride: Bool?) -> MotionPolicy {
        if let forced = override { return forced }
        return MotionPolicy(reduces: dsOverride ?? system)
    }

    // MARK: Test hook

    /// Forces the policy everywhere, in views and in plain code, until set back to nil. For tests only.
    public static var override: MotionPolicy? {
        get { overrideBox.value }
        set { overrideBox.value = newValue }
    }

    /// The policy for code that has no view environment (AppKit, window code): override first, then the system setting.
    public static var current: MotionPolicy {
        if let forced = override { return forced }
        #if canImport(AppKit)
        return MotionPolicy(reduces: NSWorkspace.shared.accessibilityDisplayShouldReduceMotion)
        #else
        return .full
        #endif
    }

    private static let overrideBox = OverrideBox()

    private final class OverrideBox: @unchecked Sendable {
        private let lock = NSLock()
        private var stored: MotionPolicy?
        var value: MotionPolicy? {
            get { lock.lock(); defer { lock.unlock() }; return stored }
            set { lock.lock(); defer { lock.unlock() }; stored = newValue }
        }
    }
}

public extension EnvironmentValues {
    /// The motion policy for this view: `MotionPolicy.override`, then `dsOverrides`, then the system setting.
    var motionPolicy: MotionPolicy {
        MotionPolicy.resolve(system: accessibilityReduceMotion, dsOverride: dsOverrides.reduceMotion)
    }
}

public extension DS.Motion {
    /// `animation` for code with no view environment, following `MotionPolicy.current`: the crossfade under Reduce Motion.
    static func animation(_ animation: Animation) -> Animation {
        MotionPolicy.current.crossfaded(animation)
    }
}
