import SwiftUI

/// The three ways the Systems screen shows its systems (design/ideas.systems-redesign.md): Gallery (cards), Map (how
/// systems connect, not built yet) and List (the table). View › as Gallery, Map and List are ⌥⌘1 to ⌥⌘3, the same
/// keys as Documents' View as. The coverage treemap that used to be a fourth view is retired (decisions/pp-03-lenses.md):
/// how well a system is documented is the "Thinly documented" lens, the "Least documented first" sort and the words on
/// each card.
public enum SystemsViewMode: String, CaseIterable, Sendable, Hashable, Identifiable {
    case gallery, map, list

    public var id: String { rawValue }

    public var title: LocalizedStringResource {
        switch self {
        case .gallery: SystemsGalleryText.resource("systems.view.gallery")
        case .map: SystemsGalleryText.resource("systems.view.map")
        case .list: SystemsGalleryText.resource("systems.view.list")
        }
    }

    public var symbolName: String {
        switch self {
        case .gallery: "square.grid.2x2"
        case .map: "point.3.connected.trianglepath.dotted"
        case .list: "list.bullet"
        }
    }

    /// The key View › as uses with ⌥⌘.
    var shortcut: KeyEquivalent {
        switch self {
        case .gallery: "1"
        case .map: "2"
        case .list: "3"
        }
    }
}

public enum SystemsPage {
    /// The profile setting behind the Systems view control: a developer opens on List, everyone else on Gallery
    /// (design/ideas.systems-redesign.md). Settings › General lists it under "What this changes". It only chooses the
    /// starting view; every view stays available.
    public static let viewSetting = ProfileSetting<SystemsViewMode>(
        id: "systems.view",
        title: SystemsGalleryText.resource("systems.setting.title"),
        // The page is named by PageNames; the reader's name is one function, not a second copy.
        plainTitle: SystemsGalleryText.resource("systems.setting.plain.title \(PageNames.string(of: .systems, register: .plain))"),
        valueTitle: { $0.title },
        defaultFor: { $0 == .developer ? .list : .gallery }
    )

    /// Registers the Systems profile setting; call once at launch (registering again replaces).
    @MainActor public static func registerSettings() {
        ProfileRegistry.shared.register(viewSetting)
    }
}

/// The key window's Systems screen, for View › as: what is showing and how to change it.
struct SystemsViewTarget {
    let shown: SystemsViewMode
    let set: @MainActor (SystemsViewMode) -> Void
}

extension FocusedValues {
    @Entry var systemsViewTarget: SystemsViewTarget?
}

/// View › as Gallery, Map, List (⌥⌘1 to ⌥⌘3) for the Systems screen in the key window; dimmed on every other screen,
/// as Documents' View as is. It also carries View › Category (`LensViewMenuItems`, ⌃⌥1 to ⌃⌥6) for Findings,
/// Decisions, Ideas and Systems, so the View menu needs no other change. Add it beside `DocumentsViewMenuItems`.
public struct SystemsViewMenuItems: View {
    @FocusedValue(\.systemsViewTarget) private var target

    public init() {}

    public var body: some View {
        Divider()
        ForEach(SystemsViewMode.allCases) { mode in
            Toggle(isOn: Binding(get: { target?.shown == mode }, set: { _ in target?.set(mode) })) {
                Text(SystemsGalleryText.resource("systems.menu.as \(String(localized: mode.title))"))
            }
            .keyboardShortcut(mode.shortcut, modifiers: [.command, .option])
            .disabled(target == nil)
        }
        LensViewMenuItems()
    }
}

/// The table of `Resources/SystemsGallery.xcstrings`.
enum SystemsGalleryText {
    static let table = "SystemsGallery"

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: resource(key))
    }
}
