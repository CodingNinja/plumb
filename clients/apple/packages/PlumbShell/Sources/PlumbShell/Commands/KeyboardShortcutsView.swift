import SwiftUI

/// What the Keyboard Shortcuts window lists: the registry's shortcuts that exist in this build, grouped as §4.7.
public struct ShortcutSection: Identifiable, Hashable, Sendable {
    public let group: ShortcutGroup
    public let rows: [CommandEntry]
    public var id: ShortcutGroup { group }

    /// Every non-empty §4.7 group of the entries with a key equivalent that `owners` ships (the system's always).
    /// The ⌘1-⌘9 rows beyond what `lens` shows are left out, so the list never offers a number that does nothing.
    public static func sections(shipping owners: Set<CommandOwner> = [.m7a, .system], lens: LensDefinition = LensCatalog.build) -> [ShortcutSection] {
        let shown = lens.numberedSidebarRows.count
        let present = ShellCommandRegistry.present(shipping: owners).filter {
            guard $0.group != nil, !$0.chords.isEmpty else { return false }
            return ShellCommandRegistry.goRowNumber(of: $0.id).map { $0 <= shown } ?? true
        }
        return ShortcutGroup.allCases.compactMap { group in
            let rows = present.filter { $0.group == group }
            return rows.isEmpty ? nil : ShortcutSection(group: group, rows: rows)
        }
    }
}

/// Help > Keyboard Shortcuts.
public struct KeyboardShortcutsView: View {
    private let sections: [ShortcutSection]
    private let lens: LensDefinition

    /// `shipping` names the owners whose commands exist in the host (the Mac app adds `.m6b` with the Reader). `lens`
    /// is the lens the ⌘1-⌘9 rows are named for: the device's current lens (the one new windows open with).
    public init(shipping owners: Set<CommandOwner> = [.m7a, .system], lens: LensDefinition = KeyboardShortcutsView.currentLens()) {
        sections = ShortcutSection.sections(shipping: owners, lens: lens)
        self.lens = lens
    }

    /// The device's current lens: the choice the last lens switch stored as the default for new windows.
    public static func currentLens(defaults: UserDefaults = .standard) -> LensDefinition {
        LensCatalog.lens(id: defaults.string(forKey: WindowModel.lensDefaultsKey) ?? WindowModel.defaultLens)
    }

    public var body: some View {
        List {
            ForEach(sections) { section in
                Section(CommandText.groupTitle(section.group)) {
                    ForEach(section.rows) { entry in
                        HStack {
                            Text(CommandText.title(entry, lens: lens))
                            // The same key means different things on different pages (⌥⌘1): say which page this row is for.
                            if entry.effectiveScreen != .everywhere, entry.screen != .reader {
                                Text(CommandText.screenTitle(entry.effectiveScreen)).font(.caption).foregroundStyle(.secondary)
                            }
                            Spacer()
                            Text(entry.chords.map(\.display).joined(separator: "  "))
                                .monospaced()
                                .foregroundStyle(.secondary)
                        }
                        .accessibilityElement(children: .combine)
                    }
                }
            }
        }
        .frame(minWidth: 420, minHeight: 360)
    }
}

/// The window scene the host adds next to its main window group; Help > Keyboard Shortcuts opens it.
public struct KeyboardShortcutsScene: Scene {
    public static let windowID = "plumb.keyboard-shortcuts"

    private let owners: Set<CommandOwner>

    public init(shipping owners: Set<CommandOwner> = [.m7a, .system]) {
        self.owners = owners
    }

    public var body: some Scene {
        Window(CommandText.string("cmd.help.keyboardShortcuts"), id: Self.windowID) {
            KeyboardShortcutsView(shipping: owners, lens: KeyboardShortcutsView.currentLens())
        }
        .defaultSize(width: 480, height: 600)
    }
}
