import Foundation
import SwiftUI

/// What a destination whose screen a later milestone builds shows: the row's title and symbol, and its real count
/// from `repos.summary` as one typed-plural sentence. Never "coming soon", never sample data. A row without a count
/// (Timeline) shows the title and symbol alone.
public struct ScaffoldDestination: Equatable, Sendable {
    public let destination: SidebarDestination
    public let milestone: ShellMilestone
    public let title: LocalizedStringResource
    public let symbolName: String
    public let countSentence: LocalizedStringResource?

    /// Builds the screen's content from the sidebar's row for `destination`, so the count is the one the sidebar
    /// shows for the same repository and scope.
    public init(row: SidebarRow, register: WordRegister = PageNames.currentRegister) {
        destination = row.destination
        milestone = row.destination.screenMilestone
        title = row.title
        symbolName = row.destination.symbolName
        countSentence = Self.sentence(destination: row.destination, accessory: row.accessory, register: register)
    }

    static func sentence(
        destination: SidebarDestination, accessory: SidebarAccessory, register: WordRegister = PageNames.currentRegister
    ) -> LocalizedStringResource? {
        switch accessory {
        case let .count(n), let .warning(n):
            return register == .plain ? plainCounted(destination, n) ?? counted(destination, n) : counted(destination, n)
        case .live:
            return register == .plain ? ShellText.window("window.count.plain.agents_live") : ShellText.window("window.count.agents_live")
        case .badge, .none:
            return nil
        }
    }

    /// The reader's wording of the counts that carry a developer noun (finding, system, agent file); the rest are plain.
    private static func plainCounted(_ destination: SidebarDestination, _ n: Int) -> LocalizedStringResource? {
        switch destination {
        case .systems: ShellText.window("window.count.plain.systems \(n)")
        case .agentContext, .findings(.agentFiles): ShellText.window("window.count.plain.agent_files \(n)")
        case .findings(nil): ShellText.window("window.count.plain.findings \(n)")
        case .findings(.safeToArchive): ShellText.window("window.count.plain.safe_to_archive \(n)")
        case .findings(.conflicts): ShellText.window("window.count.plain.conflicts \(n)")
        default: nil
        }
    }

    private static func counted(_ destination: SidebarDestination, _ n: Int) -> LocalizedStringResource? {
        switch destination {
        case .systems: ShellText.window("window.count.systems \(n)")
        case .decisions: ShellText.window("window.count.decisions \(n)")
        case .ideas: ShellText.window("window.count.ideas \(n)")
        case .documents: ShellText.window("window.count.documents \(n)")
        case .agentContext, .findings(.agentFiles): ShellText.window("window.count.agent_files \(n)")
        case .findings(nil): ShellText.window("window.count.findings \(n)")
        case .findings(.safeToArchive): ShellText.window("window.count.safe_to_archive \(n)")
        case .findings(.conflicts): ShellText.window("window.count.conflicts \(n)")
        case .today, .timeline, .agents, .findings(.heldByQuietStart), .folder, .file, .repository: nil
        }
    }
}

// SCAFFOLD(M7b): Systems, Decisions, Ideas and Findings screens arrive in M7b (Documents has a thin list screen
// since mp-17, in Library/; M7b replaces it).
// SCAFFOLD(M7c): Agent Context and Agents screens arrive in M7c (Timeline has a thin screen since mp-17).
/// The system empty state for a destination a later milestone builds.
struct ScaffoldDestinationView: View {
    let scaffold: ScaffoldDestination

    var body: some View {
        ContentUnavailableView {
            Label { Text(scaffold.title) } icon: { Image(systemName: scaffold.symbolName) }
        } description: {
            // One calm line says this is planned, so the count sentence never reads like an empty list (AGT-01). The task
            // that builds it is in the tooltip only.
            VStack(spacing: 4) {
                if let sentence = scaffold.countSentence {
                    Text(sentence).monospacedDigit()
                }
                Text(ShellText.library("library.scaffold.later"))
                    .help(Text(verbatim: "Planned for \(scaffold.milestone.rawValue)"))
            }
        }
        .symbolRenderingMode(.hierarchical)
    }
}
