import Foundation
import PlumbClient
import SwiftUI

/// How the Documents screen shows its documents (APP_DESIGN 4.5.8; the PO's 2026-11-27 addition): cards, the table,
/// or the table as a folder outline.
public enum DocumentsViewMode: String, CaseIterable, Sendable, Hashable, Codable {
    case cards
    case list
    case folders
}

/// What documents are grouped under (Mail's Organize by, Finder's Use Groups).
public enum DocumentGrouping: String, CaseIterable, Sendable, Hashable, Codable {
    case none
    case kind
    case folder
    case system
    case trust
    case freshness
    case lastChanged
    case author
}

/// The categories above the list (Mail's Primary, Updates): the intents grouped into at most six lenses. A lens
/// filters; it is not a grouping.
public enum DocumentLens: String, CaseIterable, Sendable, Hashable, Codable {
    case all
    case specs
    case decisions
    case plans
    case agents
    case notes

    /// Whether a document of `intent` belongs to the lens. `all` takes everything; `notes` takes what no other lens
    /// does (investigations, research, session and meeting notes, changelogs, and anything not classified yet).
    public func contains(_ intent: Intent?) -> Bool {
        switch self {
        case .all: true
        case .specs: Self.specIntents.contains(intent ?? .unknown)
        case .decisions: intent == .decision
        case .plans: intent == .plan || intent == .todo
        case .agents: intent == .agentInstructions
        case .notes: !Self.specIntents.contains(intent ?? .unknown) && ![.decision, .plan, .todo, .agentInstructions].contains(intent ?? .unknown)
        }
    }

    static let specIntents: Set<Intent> = [
        .architecture, .specification, .apiReference, .designProposal, .policy, .readme, .guideSetup, .generatedReference, .testDocs,
    ]

    var symbolName: String {
        switch self {
        case .all: "tray.full"
        case .specs: "ruler"
        case .decisions: "signpost.right.and.left"
        case .plans: "checklist"
        case .agents: "cpu"
        case .notes: "note.text"
        }
    }

    var title: LocalizedStringResource {
        switch self {
        case .all: ShellText.library("library.documents.lens.all")
        case .specs: ShellText.library("library.documents.lens.specs")
        case .decisions: ShellText.library("library.documents.lens.decisions")
        case .plans: ShellText.library("library.documents.lens.plans")
        // The same name the Findings page gives this lens (one table: `FindingsFilter.title(register:)`).
        case .agents: FindingsFilter.agentFiles.title(register: PageNames.currentRegister)
        case .notes: ShellText.library("library.documents.lens.notes")
        }
    }
}

/// What documents are sorted by, inside each group.
public enum DocumentSortKey: String, CaseIterable, Sendable, Hashable, Codable {
    case title
    case lastChanged
    case kind
    case trust
    case freshness
    case size
}

/// Everything the View menu and the toolbar change about the Documents screen. Stored per window (scene storage,
/// like Mail), as one string.
public struct DocumentsViewOptions: Hashable, Sendable, RawRepresentable {
    public var mode: DocumentsViewMode = .cards
    public var groupBy: DocumentGrouping = .kind
    public var sortKey: DocumentSortKey = .title
    public var ascending = true
    /// Lines of each document's first paragraph under its title: 0 hides it. Cards and List.
    public var summaryLines = 2
    /// The category on show.
    public var lens: DocumentLens = .all
    /// Only documents that need attention (stale, or with broken or doubtful evidence).
    public var attentionOnly = false

    public init() {}

    private struct Payload: Codable {
        var mode: DocumentsViewMode
        var groupBy: DocumentGrouping
        var sortKey: DocumentSortKey
        var ascending: Bool
        var summaryLines: Int
        // Added later: a string stored before them still reads.
        var lens: DocumentLens?
        var attentionOnly: Bool?
    }

    public init?(rawValue: String) {
        guard let data = rawValue.data(using: .utf8), let payload = try? JSONDecoder().decode(Payload.self, from: data) else { return nil }
        mode = payload.mode
        groupBy = payload.groupBy
        sortKey = payload.sortKey
        ascending = payload.ascending
        summaryLines = min(max(payload.summaryLines, 0), 2)
        lens = payload.lens ?? .all
        attentionOnly = payload.attentionOnly ?? false
    }

    public var rawValue: String {
        let payload = Payload(mode: mode, groupBy: groupBy, sortKey: sortKey, ascending: ascending, summaryLines: summaryLines, lens: lens, attentionOnly: attentionOnly)
        return (try? JSONEncoder().encode(payload)).flatMap { String(data: $0, encoding: .utf8) } ?? ""
    }
}

// MARK: Focused value (the View menu edits the focused window's options)

struct DocumentsOptionsKey: FocusedValueKey {
    typealias Value = Binding<DocumentsViewOptions>
}

public extension FocusedValues {
    /// The options of the focused window's Documents screen; nil when that screen is not showing.
    var documentsOptions: Binding<DocumentsViewOptions>? {
        get { self[DocumentsOptionsKey.self] }
        set { self[DocumentsOptionsKey.self] = newValue }
    }
}

// MARK: Words

extension DocumentsViewMode {
    var title: LocalizedStringResource {
        switch self {
        case .cards: ShellText.library("library.documents.mode.cards")
        case .list: ShellText.library("library.documents.mode.list")
        case .folders: ShellText.library("library.documents.mode.folders")
        }
    }

    var symbolName: String {
        switch self {
        case .cards: "square.grid.2x2"
        case .list: "list.bullet"
        case .folders: "list.bullet.indent"
        }
    }
}

extension DocumentGrouping {
    var title: LocalizedStringResource {
        switch self {
        case .none: ShellText.library("library.documents.group.none")
        case .kind: ShellText.library("library.documents.group.kind")
        case .folder: ShellText.library("library.documents.group.folder")
        case .system: ShellText.library("library.documents.group.system", plain: "library.plain.documents.group.system")
        case .trust: ShellText.library("library.documents.group.trust")
        case .freshness: ShellText.library("library.documents.group.freshness")
        case .lastChanged: ShellText.library("library.documents.group.lastChanged")
        case .author: ShellText.library("library.documents.group.author")
        }
    }
}

extension DocumentSortKey {
    var title: LocalizedStringResource {
        switch self {
        case .title: ShellText.library("library.documents.sort.title")
        case .lastChanged: ShellText.library("library.documents.sort.lastChanged")
        case .kind: ShellText.library("library.documents.sort.kind")
        case .trust: ShellText.library("library.documents.sort.trust")
        case .freshness: ShellText.library("library.documents.sort.freshness")
        case .size: ShellText.library("library.documents.sort.size")
        }
    }
}

// MARK: Menus (shared by the toolbar and the View menu)

/// "Group by" as a checkmarked list, for a menu.
struct DocumentsGroupPicker: View {
    @Binding var options: DocumentsViewOptions

    var body: some View {
        Picker(selection: $options.groupBy) {
            ForEach(DocumentGrouping.allCases, id: \.self) { Text($0.title).tag($0) }
        } label: {
            Text(ShellText.library("library.documents.group.label"))
        }
        .pickerStyle(.inline)
        // Folders is already organised by folder.
        .disabled(options.mode == .folders)
    }
}

/// "Sort by" and Ascending / Descending, for a menu.
struct DocumentsSortPicker: View {
    @Binding var options: DocumentsViewOptions

    var body: some View {
        Picker(selection: $options.sortKey) {
            ForEach(DocumentSortKey.allCases, id: \.self) { Text($0.title).tag($0) }
        } label: {
            Text(ShellText.library("library.documents.sort.label"))
        }
        .pickerStyle(.inline)
        Divider()
        Picker(selection: $options.ascending) {
            Text(ShellText.library("library.documents.sort.ascending")).tag(true)
            Text(ShellText.library("library.documents.sort.descending")).tag(false)
        } label: {
            Text(ShellText.library("library.documents.sort.order"))
        }
        .pickerStyle(.inline)
    }
}

/// "Show summary": None, 1 line, 2 lines.
struct DocumentsSummaryPicker: View {
    @Binding var options: DocumentsViewOptions

    var body: some View {
        Picker(selection: $options.summaryLines) {
            Text(ShellText.library("library.documents.summary.none")).tag(0)
            Text(ShellText.library("library.documents.summary.one")).tag(1)
            Text(ShellText.library("library.documents.summary.two")).tag(2)
        } label: {
            Text(ShellText.library("library.documents.summary.label"))
        }
        .pickerStyle(.inline)
        
    }
}

/// The View menu's Documents items (View as, Needs a look, Group By, Sort By, Show Summary). Present always, disabled while the
/// focused window is not showing Documents.
public struct DocumentsViewMenuItems: View {
    @FocusedBinding(\.documentsOptions) private var options

    public init() {}

    public var body: some View {
        Divider()
        modeItem(.cards, key: "1")
        modeItem(.list, key: "2")
        modeItem(.folders, key: "3")
        // The categories are View > Category (`LensViewMenuItems`, ⌃⌥1 to ⌃⌥6), one menu on every page; Documents joins it
        // through `lensTarget`. The Needs a look filter stays here, beside the other Documents choices.
        Toggle(isOn: Binding(get: { options?.attentionOnly ?? false }, set: { options?.attentionOnly = $0 })) {
            Text(ShellText.library("library.documents.filter.attention"))
        }
        .disabled(options == nil)
        Menu { groupItems } label: { Text(ShellText.library("library.documents.group.label")) }
            .disabled(options == nil)
        Menu { sortItems } label: { Text(ShellText.library("library.documents.sort.label")) }
            .disabled(options == nil)
        Menu { summaryItems } label: { Text(ShellText.library("library.documents.summary.label")) }
            .disabled(options == nil)
        Divider()
    }

    /// ⌥⌘1 to ⌥⌘3: ⌘1 to ⌘9 already open the sidebar rows (decisions/lead-23-shortcuts-follow-sidebar.md).
    private func modeItem(_ mode: DocumentsViewMode, key: KeyEquivalent) -> some View {
        Toggle(isOn: Binding(get: { options?.mode == mode }, set: { _ in options?.mode = mode })) {
            Text(ShellText.library("library.documents.menu.as \(String(localized: mode.title))"))
        }
        .keyboardShortcut(key, modifiers: [.command, .option])
        .disabled(options == nil)
    }

    @ViewBuilder private var groupItems: some View {
        if let binding = Binding($options) { DocumentsGroupPicker(options: binding) }
    }

    @ViewBuilder private var sortItems: some View {
        if let binding = Binding($options) { DocumentsSortPicker(options: binding) }
    }

    @ViewBuilder private var summaryItems: some View {
        if let binding = Binding($options) { DocumentsSummaryPicker(options: binding) }
    }
}
