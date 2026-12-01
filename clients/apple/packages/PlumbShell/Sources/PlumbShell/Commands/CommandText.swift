import SwiftUI

/// Titles of the commands, read from `Resources/Commands.xcstrings` by key (the registry is data, so the keys are
/// not literals at the call site; the catalog test checks that every key exists).
public enum CommandText {
    public static let table = "Commands"

    /// The localized text for a catalog key.
    public static func string(_ key: String) -> String {
        Bundle.module.localizedString(forKey: key, value: nil, table: table)
    }

    /// The title of `entry`; `alternate` picks the second title of a toggle ("Hide Sidebar").
    public static func title(_ entry: CommandEntry, alternate: Bool = false) -> String {
        string(alternate && entry.hasAlternateTitle ? entry.alternateTitleKey : entry.titleKey)
    }

    /// The title of `entry` in `register`: a command with a reader wording has a second catalog key `cmd.<id>.plain`.
    public static func title(_ entry: CommandEntry, alternate: Bool = false, register: WordRegister) -> String {
        if register == .plain, !alternate, let plain = optional("\(entry.titleKey).plain") { return plain }
        return title(entry, alternate: alternate)
    }

    /// What a menu item does, or, while it is off, what it copies or acts on and what to open to turn it on. Empty
    /// for an item with no help text of its own (`cmd.<id>.help`, `cmd.<id>.help.disabled`, each with a `.plain` variant).
    public static func help(_ entry: CommandEntry, enabled: Bool, register: WordRegister) -> String {
        let base = enabled ? "\(entry.titleKey).help" : "\(entry.titleKey).help.disabled"
        if register == .plain, let plain = optional("\(base).plain") { return plain }
        return optional(base) ?? ""
    }

    private static func optional(_ key: String) -> String? {
        let missing = "\u{1}missing"
        let value = Bundle.module.localizedString(forKey: key, value: missing, table: table)
        return value == missing ? nil : value
    }

    /// The words of "Copy for an AI Assistant" (reader) or "Copy for an AI Agent" (developer): the one copy command's
    /// name, used by the menu item and by every on-screen copy button, so the words are the same everywhere.
    public static func copyForAI(register: WordRegister) -> String {
        guard let entry = ShellCommandRegistry.entry("edit.copyForAI") else { return "" }
        return title(entry, register: register)
    }

    /// The title of `entry` under `lens`: a ⌘1-⌘9 entry is named for the row that number opens in that lens, in the
    /// profile's wording (`PageNames`, the one place the page names live).
    public static func title(_ entry: CommandEntry, lens: LensDefinition, register: WordRegister = PageNames.currentRegister) -> String {
        if let number = ShellCommandRegistry.goRowNumber(of: entry.id),
           let destination = lens.numberedSidebarRows[safe: number - 1] {
            return PageNames.string(of: destination, register: register, lens: lens)
        }
        return title(entry, register: register)
    }

    public static func text(_ key: String) -> Text {
        Text(LocalizedStringKey(key), tableName: table, bundle: .module)
    }

    public static func menuTitle(_ menu: ShellMenu) -> String { string("menu.\(menu.rawValue)") }

    /// The menu's title in `register`: the Finding menu is "Thing to Check" for someone who does not use developer words
    /// (`menu.<id>.plain`); every other menu has one title.
    public static func menuTitle(_ menu: ShellMenu, register: WordRegister) -> String {
        if register == .plain, let plain = optional("menu.\(menu.rawValue).plain") { return plain }
        return menuTitle(menu)
    }

    /// The title of `entry` inside the Finding menu's "Mark As" submenu, where the verb is already said by the submenu
    /// ("Mark As > Verified"). `cmd.<id>.markAs`; an item with none keeps its own title.
    public static func markAsTitle(_ entry: CommandEntry) -> String {
        optional("\(entry.titleKey).markAs") ?? title(entry)
    }

    /// The screen a command works on, in words ("Documents page"); empty for a command that works everywhere.
    public static func screenTitle(_ screen: CommandScreen) -> String {
        screen == .everywhere ? "" : string("screen.\(screen.rawValue)")
    }

    public static func groupTitle(_ group: ShortcutGroup) -> String { string("group.\(group.rawValue)") }
}
