import PlumbClient
import PlumbDesign
import SwiftUI

/// Which marks each page uses (ui-02), most important first. The key shows only these, so it stays short; a page
/// with no marks of its own (a file page) shows no key. When a page starts drawing a new mark, list it here.
public enum MarkKeyPage {
    public static func marks(for destination: SidebarDestination) -> [PlumbMark] {
        switch destination {
        case .today:
            health + severities + [.basis(.observed), .basis(.inferred), .basis(.hypothesis)] + [.authority(.sourceOfTruth), .authority(.superseded)]
        case .systems:
            [.freshness(.fresh), .freshness(.drifting), .freshness(.stale), .freshness(.unknown), .basis(.observed), .basis(.inferred)]
        case .decisions:
            health + [.health(.keptAsRecord), .basis(.observed), .basis(.judged), .basis(.hypothesis)]
        case .ideas:
            [.basis(.observed), .basis(.inferred), .basis(.hypothesis), .basis(.judged)]
        case .documents:
            health + [.health(.keptAsRecord), .seal(.evidenceBroken), .seal(.drifted)] + authorities
        case .findings:
            severities + health + [.basis(.observed), .basis(.inferred), .basis(.hypothesis)]
        case .agentContext, .agents:
            [.problemsCount, .importMissing, .fixedPath]
        case .timeline:
            [.timelineCommit, .timelineNoticed, .change(.added), .change(.modified), .change(.renamed), .change(.deleted)]
        case .folder:
            [.fileKind("knowledge"), .fileKind("source"), .fileKind("config"), .fileKind("asset")]
        case .file, .repository:
            []
        }
    }

    private static let health: [PlumbMark] = [.health(.needsALook), .health(.mayBeOutOfDate), .health(.upToDate), .health(.notCheckedYet)]
    private static let severities: [PlumbMark] = DSSeverity.allCases.map { PlumbMark.severity($0) }
    private static let authorities: [PlumbMark] = [DSAuthority.workingNotes, .superseded, .historical, .proposal, .sourceOfTruth, .contested].map { PlumbMark.authority($0) }
}

extension EnvironmentValues {
    /// The marks of the page on screen; set once by the window, read by `MarkKeyBar` wherever a page mounts it.
    @Entry var markKeyMarks: [PlumbMark] = []
}

extension View {
    /// Tells the key which page this is, and keeps the "first hours" clock running while the window is in use. Also
    /// marks each page open for a performance trace (`ShellSignposts`).
    public func markKey(for destination: SidebarDestination) -> some View {
        environment(\.markKeyMarks, MarkKeyPage.marks(for: destination))
            .task { MarkKeyUsage.shared.start() }
            .onChange(of: destination, initial: true) { ShellSignposts.pageOpened(destination) }
    }
}
