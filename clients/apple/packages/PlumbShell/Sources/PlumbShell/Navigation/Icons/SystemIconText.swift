import Foundation

/// The words of the system-icon pieces: the catalog `Resources/SystemIcons.xcstrings` (its own table, so it never
/// collides with the drill-in's `Navigation` table). The spoken name of every curated symbol is
/// `icons.name.<symbol>`.
public enum SystemIconText {
    static let table = "SystemIcons"

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: resource(key))
    }

    /// The menu and button title everywhere "Change Icon…" appears (context menus, the Edit menu item nav-04 adds).
    public static var changeIconTitle: LocalizedStringResource { resource("icons.change.title") }

    /// "Use Automatic Icon", the way back to the icon Plumb picks.
    public static var useAutomaticTitle: LocalizedStringResource { resource("icons.automatic.title") }

    /// The plain name of a curated symbol. Falls back to the English name when the catalog is not compiled in (a plain
    /// `swift build` only copies it) so no one ever hears a raw key or an SF Symbol name.
    static func plainName(of symbol: CuratedSymbol) -> String {
        let key = "icons.name.\(symbol.id)"
        let text = String(localized: resource(String.LocalizationValue(stringLiteral: key)))
        return text == key ? symbol.englishName : text
    }
}
