import SwiftUI

/// DS-04: label colours that stay readable on a selected row. The fixed `Color.ds.label*` greys sit on the accent
/// fill of a selected, focused list row at about 2:1; Apple's `.secondary` and `.tertiary` follow the row's white
/// text instead. These styles use the design-system grey normally and the system hierarchy when the background is
/// prominent (`backgroundProminence == .increased`, which List sets on selected rows).
public struct DSLabelStyle: ShapeStyle {
    public enum Level: Sendable { case secondary, tertiary, quaternary }
    public let level: Level

    public init(_ level: Level) { self.level = level }

    public func resolve(in environment: EnvironmentValues) -> AnyShapeStyle {
        if environment.backgroundProminence == .increased {
            switch level {
            case .secondary: return AnyShapeStyle(.secondary)
            case .tertiary: return AnyShapeStyle(.tertiary)
            case .quaternary: return AnyShapeStyle(.quaternary)
            }
        }
        switch level {
        case .secondary: return AnyShapeStyle(Color.ds.labelSecondary)
        case .tertiary: return AnyShapeStyle(Color.ds.labelTertiary)
        case .quaternary: return AnyShapeStyle(Color.ds.labelQuaternary)
        }
    }
}

public extension ShapeStyle where Self == DSLabelStyle {
    /// `label.secondary`, or the system secondary on a selected row. Use instead of `Color.ds.labelSecondary` for text.
    static var dsSecondary: DSLabelStyle { DSLabelStyle(.secondary) }
    /// `label.tertiary`, or the system tertiary on a selected row.
    static var dsTertiary: DSLabelStyle { DSLabelStyle(.tertiary) }
    /// `label.quaternary`, or the system quaternary on a selected row.
    static var dsQuaternary: DSLabelStyle { DSLabelStyle(.quaternary) }
}
