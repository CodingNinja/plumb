import Foundation
import PlumbShell

/// `-PlumbDumpCommands <path>` (UI tests): writes `ShellCommandRegistry.all` as JSON, with the menu title, item title
/// and chord of every entry in the app's own language, so a UI test (a separate bundle that does not link PlumbShell)
/// can compare the menu bar with the registry instead of keeping a second list.
enum ShellCommandDump {
    static let argument = "-PlumbDumpCommands"

    /// The path after `-PlumbDumpCommands`, if given.
    static func path(in arguments: [String]) -> String? {
        guard let index = arguments.firstIndex(of: argument), arguments.indices.contains(index + 1) else { return nil }
        return arguments[index + 1]
    }

    /// One JSON-ready dictionary per registry entry.
    static func entries() -> [[String: Any]] {
        ShellCommandRegistry.all.map { entry in
            var item: [String: Any] = [
                "id": entry.id,
                "owner": entry.owner.rawValue,
                "title": CommandText.title(entry),
                "needs": entry.needs.rawValue,
                "screen": entry.screen.rawValue,
                // Both registers' full titles (the developer wording above, the plain wording here), so a test sees every one.
                "plainTitle": CommandText.title(entry, register: .plain),
                "markAsTitle": CommandText.markAsTitle(entry)
            ]
            if let menu = entry.menu {
                item["menu"] = CommandText.menuTitle(menu)
            }
            if entry.hasAlternateTitle {
                item["alternateTitle"] = CommandText.title(entry, alternate: true)
            }
            // Every other chord the entry answers to (J for the down arrow), as the Keyboard Shortcuts window lists them.
            item["chords"] = entry.chords.map(describe)
            if let chord = entry.chord {
                item["chord"] = describe(chord)
            }
            return item
        }
    }

    private static func describe(_ chord: KeyChord) -> [String: Any] {
        let key: String = switch chord.key {
        case let .character(character): String(character)
        case .upArrow: "upArrow"
        case .downArrow: "downArrow"
        case .delete: "delete"
        case .returnKey: "return"
        case .space: "space"
        case .tab: "tab"
        }
        var modifiers: [String] = []
        if chord.modifiers.contains(.command) {
            modifiers.append("command")
        }
        if chord.modifiers.contains(.shift) {
            modifiers.append("shift")
        }
        if chord.modifiers.contains(.option) {
            modifiers.append("option")
        }
        if chord.modifiers.contains(.control) {
            modifiers.append("control")
        }
        return ["key": key, "modifiers": modifiers, "display": chord.display]
    }

    /// Writes the dump when the argument is present. Returns whether it wrote a file.
    @discardableResult
    static func writeIfRequested(arguments: [String]) -> Bool {
        guard let path = path(in: arguments),
              let data = try? JSONSerialization.data(withJSONObject: entries(), options: [.sortedKeys, .prettyPrinted])
        else { return false }
        return FileManager.default.createFile(atPath: path, contents: data)
    }
}
