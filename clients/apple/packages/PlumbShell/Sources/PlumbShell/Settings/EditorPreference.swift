import AppKit
import Foundation

/// One editor installed on this Mac.
public struct EditorApp: Identifiable, Hashable, Sendable {
    /// The bundle identifier.
    public let id: String
    /// The name the system shows for the app.
    public let name: String
    public let url: URL
}

/// The preferred editor (Settings > General): the app "Open in editor" uses. Automatic leaves it to the system, which
/// opens each file with the app the user has chosen for that kind of file.
public enum EditorPreference {
    public static let defaultsKey = "shell.preferredEditor"
    public static let automatic = "auto"
    /// A stored value that starts with this names an app the user chose with "Choose…" by its path.
    static let pathPrefix = "path:"

    /// The editors Plumb offers by name, when installed (APP_DESIGN 4.5.21): Cursor, VS Code, Zed, Xcode, Sublime Text,
    /// BBEdit.
    static let known: [String] = [
        "com.todesktop.230313mzl4w4u92", "com.microsoft.VSCode", "dev.zed.Zed", "com.apple.dt.Xcode",
        "com.sublimetext.4", "com.barebones.bbedit",
    ]

    /// Finds the app of a bundle identifier; the system's lookup by default, a fake in tests.
    public typealias Resolver = @Sendable (String) -> URL?

    public static let systemResolver: Resolver = { NSWorkspace.shared.urlForApplication(withBundleIdentifier: $0) }

    /// The known editors that are installed, in the order above.
    public static func installed(resolve: Resolver = systemResolver, name: (URL) -> String = displayName) -> [EditorApp] {
        known.compactMap { id in
            resolve(id).map { EditorApp(id: id, name: name($0), url: $0) }
        }
    }

    /// The app to open files with, or nil for the system's choice (Automatic, or an editor that is no longer installed).
    public static func appURL(
        defaults: UserDefaults = .standard, resolve: Resolver = systemResolver,
        exists: (URL) -> Bool = { FileManager.default.fileExists(atPath: $0.path) }
    ) -> URL? {
        guard let stored = defaults.string(forKey: defaultsKey), stored != automatic else { return nil }
        if let url = chosenURL(stored) { return exists(url) ? url : nil }
        guard known.contains(stored) else { return nil }
        return resolve(stored)
    }

    /// The app a "Choose…" value names; nil for Automatic or an editor chosen by bundle identifier.
    public static func chosenURL(_ stored: String) -> URL? {
        stored.hasPrefix(pathPrefix) ? URL(fileURLWithPath: String(stored.dropFirst(pathPrefix.count))) : nil
    }

    /// What to store for an app picked in "Choose…": its bundle identifier when it is one of the named editors (so it
    /// is the same choice as picking it from the list), else its path.
    public static func storedValue(forChosen url: URL, bundleID: String? = nil) -> String {
        let id = bundleID ?? Bundle(url: url)?.bundleIdentifier
        if let id, known.contains(id) { return id }
        return pathPrefix + url.path
    }

    public static func displayName(_ url: URL) -> String {
        FileManager.default.displayName(atPath: url.path).replacingOccurrences(of: ".app", with: "")
    }
}
