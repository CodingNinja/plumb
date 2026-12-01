import os
#if canImport(AppKit)
import AppKit
#elseif canImport(UIKit)
import UIKit
#endif

/// DS-08: a design-system colour that can't be loaded from the asset catalog falls back to the §5.4 hex table for the
/// current appearance (light, dark and both Increase Contrast sets) and is logged, instead of crashing the app.
public extension DSColorTable {
    private static let log = Logger(subsystem: "app.plumb.design", category: "colour")

    /// A dynamic colour built from the table row of `name` ("DS/<token>" or "<token>"). An unknown token is magenta
    /// (impossible to miss on a render, harmless to a user) and logged.
    static func fallbackColor(_ name: String) -> DSPlatformColor {
        let token = name.hasPrefix("DS/") ? String(name.dropFirst(3)) : name
        log.error("design-system colour \(token, privacy: .public) is missing from the asset catalog; using the table value")
        guard let row = rows.first(where: { $0.token == token }) else {
            return DSPlatformColor(red: 1, green: 0, blue: 1, alpha: 1)
        }
        #if canImport(AppKit)
        return NSColor(name: NSColor.Name(token)) { appearance in
            let dark = appearance.bestMatch(from: [.aqua, .darkAqua, .accessibilityHighContrastAqua, .accessibilityHighContrastDarkAqua])
            switch dark {
            case .darkAqua?: return platform(row.dark)
            case .accessibilityHighContrastAqua?: return platform(row.highContrastLight)
            case .accessibilityHighContrastDarkAqua?: return platform(row.highContrastDark)
            default: return platform(row.light)
            }
        }
        #else
        return UIColor { traits in
            let high = traits.accessibilityContrast == .high
            if traits.userInterfaceStyle == .dark { return platform(high ? row.highContrastDark : row.dark) }
            return platform(high ? row.highContrastLight : row.light)
        }
        #endif
    }

    private static func platform(_ value: String) -> DSPlatformColor {
        guard let c = parse(value) else { return DSPlatformColor(red: 1, green: 0, blue: 1, alpha: 1) }
        return DSPlatformColor(red: CGFloat(c.red) / 255, green: CGFloat(c.green) / 255, blue: CGFloat(c.blue) / 255, alpha: CGFloat(c.alpha))
    }
}
