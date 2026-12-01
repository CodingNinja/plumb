import Foundation

/// Catalog access for PlumbShell. One String Catalog per area so parallel work never shares a file
/// (decisions/m7a-01-catalog-per-area.md): `Resources/<Area>.xcstrings`, read through `resource(_:table:)` with
/// the area's table name. Every user-facing string is a key with typed arguments; never concatenate UI text
/// (APP_DESIGN §8.10).
public enum ShellText {
    /// The bundle that holds PlumbShell's catalogs.
    public static var bundle: LocalizedStringResource.BundleDescription {
        .atURL(Bundle.module.bundleURL)
    }

    /// A key from the catalog `table` (the file name of `Resources/<table>.xcstrings`).
    public static func resource(_ key: String.LocalizationValue, table: String) -> LocalizedStringResource {
        LocalizedStringResource(key, table: table, bundle: bundle)
    }

    /// True when `table` was compiled into the bundle (`en.lproj/<table>.strings`). Xcode always compiles catalogs;
    /// plain `swift build` only copies them, so lookups return keys unless `make test-shell` compiled them.
    static func isCompiled(table: String) -> Bool {
        Bundle.module.url(forResource: table, withExtension: "strings", subdirectory: nil, localization: "en") != nil
    }

    /// A key from `Resources/ShellCore.xcstrings` (the Core contracts' own copy).
    static func core(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: "ShellCore")
    }
}
