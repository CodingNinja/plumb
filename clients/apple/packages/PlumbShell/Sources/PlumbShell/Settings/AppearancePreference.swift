import AppKit
import Foundation

/// Light, dark, or the Mac's own setting (Settings > General > Appearance). It is the application's appearance, so it
/// reaches every window, the menu bar panel and the Settings window itself.
public enum AppearancePreference: String, CaseIterable, Identifiable, Sendable {
    case system
    case light
    case dark

    public static let key = "app.appearance"

    public var id: String { rawValue }

    /// nil follows the system.
    public var nsAppearance: NSAppearance? {
        switch self {
        case .system: nil
        case .light: NSAppearance(named: .aqua)
        case .dark: NSAppearance(named: .darkAqua)
        }
    }

    public static func stored(in defaults: UserDefaults = .standard) -> AppearancePreference {
        defaults.string(forKey: key).flatMap(AppearancePreference.init(rawValue:)) ?? .system
    }

    /// Applies the choice to the whole app now.
    @MainActor
    public func apply(to app: NSApplication = .shared) {
        app.appearance = nsAppearance
    }

    /// At launch, before the first window.
    @MainActor
    public static func applyStored(defaults: UserDefaults = .standard) {
        stored(in: defaults).apply()
    }
}
