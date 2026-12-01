import SwiftUI

/// The four accessibility switches that change how the design system draws (BUILD_PROMPT §7).
/// They default to the system settings and can be overridden for snapshots and previews.
public struct DSAppearance: Sendable, Equatable {
    public var reduceMotion: Bool
    public var reduceTransparency: Bool
    public var increaseContrast: Bool
    public var differentiateWithoutColor: Bool

    public init(reduceMotion: Bool = false, reduceTransparency: Bool = false, increaseContrast: Bool = false, differentiateWithoutColor: Bool = false) {
        self.reduceMotion = reduceMotion
        self.reduceTransparency = reduceTransparency
        self.increaseContrast = increaseContrast
        self.differentiateWithoutColor = differentiateWithoutColor
    }
}

/// Overrides replace the system value only when set.
public struct DSAppearanceOverrides: Sendable, Equatable {
    public var reduceMotion: Bool?
    public var reduceTransparency: Bool?
    public var increaseContrast: Bool?
    public var differentiateWithoutColor: Bool?
    public init(reduceMotion: Bool? = nil, reduceTransparency: Bool? = nil, increaseContrast: Bool? = nil, differentiateWithoutColor: Bool? = nil) {
        self.reduceMotion = reduceMotion
        self.reduceTransparency = reduceTransparency
        self.increaseContrast = increaseContrast
        self.differentiateWithoutColor = differentiateWithoutColor
    }
}

public extension EnvironmentValues {
    @Entry var dsOverrides = DSAppearanceOverrides()

    /// The resolved appearance: system settings with `dsOverrides` applied.
    var dsAppearance: DSAppearance {
        DSAppearance(
            reduceMotion: motionPolicy.reduces,
            reduceTransparency: dsOverrides.reduceTransparency ?? accessibilityReduceTransparency,
            increaseContrast: dsOverrides.increaseContrast ?? (colorSchemeContrast == .increased),
            differentiateWithoutColor: dsOverrides.differentiateWithoutColor ?? accessibilityDifferentiateWithoutColor
        )
    }
}
