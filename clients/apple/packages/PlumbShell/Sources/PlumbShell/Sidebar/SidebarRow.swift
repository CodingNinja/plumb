import Foundation
import PlumbClient

/// What a sidebar row shows at its trailing edge (APP_DESIGN 4.4). Only `.badge` is attention styling; the model
/// gives it to Today and to nothing else.
public enum SidebarAccessory: Hashable, Sendable {
    case none
    /// Today's items needing judgment: the only `.badge()`.
    case badge(Int)
    /// Inventory count in neutral secondary text.
    case count(Int)
    /// Agent Context: warning glyph and the agent-file findings count (neutral text).
    case warning(Int)
    /// Agents: static "live" marker while a session is in progress.
    case live
}

/// One row of the sidebar as the view draws it: identity, the lens's title, the trailing accessory and the spoken
/// label (name and count, so VoiceOver never depends on the glyph or the colour).
public struct SidebarRow: Identifiable, Sendable {
    public let destination: SidebarDestination
    public let title: LocalizedStringResource
    public let accessory: SidebarAccessory
    public let accessibilityLabel: LocalizedStringResource
    /// False for rows the window cannot show (everything but Today in "All repositories").
    public let isAvailable: Bool
    /// The ⌘ number that opens this row under the lens (1-9); nil for a saved filter or a row below the ninth.
    public let shortcutNumber: Int?
    /// What the count beside the title counts, in a sentence ("152 documents Plumb is keeping track of"), for the row's
    /// tooltip and VoiceOver hint; nil for a row with no count to explain.
    public var explanation: LocalizedStringResource?

    public var id: SidebarDestination { destination }
}

/// What a sidebar row selects: a page of the window, or (in "All repositories") a repository to open. One tagged type
/// so every row, repository rows included, is a real list row the arrow keys land on (SB-03).
enum SidebarSelection: Hashable {
    case page(SidebarDestination)
    case repo(String)
}

/// A labelled section (Knowledge, Sources, Activity) with its rows in the lens's order.
public struct SidebarGroup: Identifiable, Sendable {
    public let section: SidebarSection
    public let rows: [SidebarRow]

    public var id: SidebarSection { section }
}

/// One repository in the switcher and in the "All repositories" list.
public struct SidebarRepo: Identifiable, Sendable {
    public let id: String
    public let name: String
    public let health: RepoHealth
    /// The shared health phrase behind the state word; nil for paused, lost access, missing and empty.
    public let phrase: HealthPhrase?
    /// The state word shown next to the name, so state never depends on the dot's colour (APP_DESIGN 5.11).
    public let stateWord: LocalizedStringResource
    public let needsYouCount: Int
    public let accessibilityLabel: LocalizedStringResource
    /// Set when the repository's saved results need rebuilding or were made by a newer Plumb (ix-01).
    public var versionIssue: RepoVersionIssue?
}

/// The sidebar footer: index progress only while indexing, then the paused note, then the connection's one line.
public enum SidebarFooter: Equatable, Sendable {
    case none
    /// "Indexing 412 of 2,300 files" with a determinate bar; the total is known (more than 0).
    case indexing(done: Int, total: Int)
    /// "Checking your documents" with a determinate bar: the checking phase, which counts parts of the check, not files.
    /// The numbers only place the bar; they are never shown, because they are not files.
    case checking(done: Int, total: Int)
    /// "Indexing…" with an indeterminate bar: indexing, and the pipeline has no total for this phase yet.
    case indexingUnknown
    case watchingPaused
    /// The shell is not connected: the view shows `ConnectionFooterContent`.
    case offline
}

extension SidebarFooter {
    /// The footer for a running count. A total of 0 means "not known" (a phase with no count, or a client that
    /// connected before the first report), never "nothing to do": it reads "Indexing…", not 0 of 0.
    static func forCount(done: Int64, total: Int64) -> SidebarFooter {
        guard total > 0 else { return .indexingUnknown }
        return .indexing(done: Int(clamping: min(max(done, 0), total)), total: Int(clamping: total))
    }

    /// The footer for the index runs the window speaks for; nil when none is running. Several runs add up, unless one
    /// of them has no total yet: then the sum would mislead, and the footer says "Indexing…".
    static func forRuns(_ runs: [IndexProgress]) -> SidebarFooter? {
        guard !runs.isEmpty else { return nil }
        // Checking counts the parts of the check (see pipeline.PhaseDerive), not files: "0 of 2 files" for minutes while
        // the first copy's checks ran was wrong twice (the unit, and a bar that did not move).
        if runs.allSatisfy({ $0.phase == .derive && $0.total > 0 }) {
            let total = runs.reduce(0) { $0 + $1.total }
            let done = min(max(runs.reduce(0) { $0 + $1.done }, 0), total)
            return .checking(done: Int(clamping: done), total: Int(clamping: total))
        }
        let total = runs.contains { $0.total <= 0 } ? 0 : runs.reduce(0) { $0 + $1.total }
        return forCount(done: runs.reduce(0) { $0 + $1.done }, total: total)
    }

    /// The phase of the runs in plain words, when they all share one.
    static func phaseWord(runs: [IndexProgress]) -> LocalizedStringResource? {
        let phases = Set(runs.map(\.phase))
        guard phases.count == 1, let phase = phases.first else { return nil }
        switch phase {
        case .identify: return ShellText.sidebar("sidebar.footer.phase.identify")
        case .load, .parse, .persist: return ShellText.sidebar("sidebar.footer.phase.parse")
        case .derive: return ShellText.sidebar("sidebar.footer.phase.derive")
        case .publish, .enrich: return ShellText.sidebar("sidebar.footer.phase.finish")
        default: return nil
        }
    }
}

extension ShellText {
    /// The table of `Resources/Sidebar.xcstrings`.
    static let sidebarTable = "Sidebar"

    static func sidebar(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: sidebarTable)
    }
}
