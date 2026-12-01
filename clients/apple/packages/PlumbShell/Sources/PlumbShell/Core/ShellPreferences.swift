import Foundation

/// Other app-wide preferences the Settings window owns (one key each, read by the scene that uses it). The link
/// preference (`LinkOpenPreference`, key "reader.openLinksIn") lives with the link opener.
public enum ShellPreferences {
    /// Show the menu bar extra (Settings > General > "Show in menu bar"); on unless the user turns it off.
    public static let showInMenuBarKey = "shell.showInMenuBar"
    /// Keep Plumb and its menu bar icon running when the last window closes (Settings > General); on unless turned off.
    public static let keepRunningKey = "shell.keepRunningInMenuBar"

    /// The setting only has meaning while the menu bar icon is shown; without it Plumb behaves like any Mac app with
    /// windows (Mail, Notes): closing the last window leaves it open in the Dock.
    public static func keepRunningApplies(defaults: UserDefaults = .standard) -> Bool {
        bool(showInMenuBarKey, defaults)
    }

    /// What `applicationShouldTerminateAfterLastWindowClosed` answers: quit only when the icon is shown and the user
    /// turned "Keep running" off.
    public static func quitsAfterLastWindowCloses(defaults: UserDefaults = .standard) -> Bool {
        keepRunningApplies(defaults: defaults) && !bool(keepRunningKey, defaults)
    }

    private static func bool(_ key: String, _ defaults: UserDefaults) -> Bool {
        defaults.object(forKey: key) as? Bool ?? true
    }
}
