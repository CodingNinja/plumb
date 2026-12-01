import Foundation

/// The nine sidebar rows (APP_DESIGN §4.4, revision 2) plus Findings' saved filters. The order and labels a lens
/// shows come from the lens (m7a-05), and so do the ⌘1-⌘9 numbers; the identity, symbol and section are fixed here.
public enum SidebarDestination: Codable, Hashable, Sendable {
    case today
    case systems
    case decisions
    case ideas
    case documents
    case agentContext
    case timeline
    case agents
    /// Findings, optionally narrowed by a saved filter (a child row of Findings).
    case findings(FindingsFilter?)
    /// A folder page (b2-40, design/ideas.directory-links.md): the repository-relative path, "" for the repository's
    /// root folder (its home page). Not a sidebar row; reached by the breadcrumb, ⌘↑ and folder links.
    case folder(path: String)
    /// A file page (b2-43, design/ideas.file-page.md): what Plumb's knowledge says about one code file. Not a sidebar
    /// row; reached by a link to a file, the breadcrumb and the folder page's file rows.
    case file(path: String)
    /// The Repository page (M-3, APP_DESIGN 4.5.23): one page with three tabs (Briefing, Quality, Integrations). Not a
    /// sidebar row; reached by the sidebar header, Go > Repository (⇧⌘U) and the menu.
    case repository

    /// The nine rows, in no particular order. ⌘1-⌘9 do not follow this list: they open the Nth row the window's
    /// lens shows (`LensDefinition.numberedSidebarRows`, decisions/lead-23-shortcuts-follow-sidebar.md).
    public static let rows: [SidebarDestination] = [.today, .systems, .decisions, .ideas, .documents, .agentContext, .timeline, .agents, .findings(nil)]

    /// The SF Symbol of the row (APP_DESIGN §5.6, Sidebar). A saved filter has its own (see `FindingsFilter`).
    public var symbolName: String {
        switch self {
        case .today: "sun.max"
        case .systems: "cube"
        case .decisions: "signpost.right.and.left"
        case .ideas: "lightbulb"
        case .documents: "books.vertical"
        case .agentContext: "text.and.command.macwindow"
        case .timeline: "clock.arrow.circlepath"
        case .agents: "terminal"
        case .findings(nil): "stethoscope"
        case let .findings(filter?): filter.symbolName
        case .folder: "folder"
        case .file: "doc.text"
        case .repository: "building.columns"
        }
    }

    /// The sidebar section the row sits in; Today sits above the sections.
    public var section: SidebarSection? {
        switch self {
        case .today: nil
        case .systems, .decisions, .ideas: .knowledge
        case .documents, .agentContext, .agents: .sources
        case .timeline, .findings: .activity
        case .folder, .file, .repository: nil
        }
    }

    /// The milestone that builds this destination's screen. Until then the row exists with its real count and its
    /// screen is a scaffold destination marked with that milestone (design/plans/M7a-plan.md, m7a-13).
    public var screenMilestone: ShellMilestone {
        switch self {
        case .today: .m7a
        case .systems, .decisions, .ideas, .documents, .findings, .folder, .file: .m7b
        case .agentContext, .timeline, .agents, .repository: .m7c
        }
    }

    /// The saved filter's parent row (Up, ⌘↑); a folder's enclosing folder (the root folder has none); nil for the
    /// nine rows themselves.
    public var parent: SidebarDestination? {
        if case .findings(.some) = self {
            return .findings(nil)
        }
        if case let .folder(path) = self, !path.isEmpty {
            return .folder(path: FolderPath.parent(of: path))
        }
        if case let .file(path) = self {
            return .folder(path: FolderPath.parent(of: path))
        }
        return nil
    }

    /// The row's default title in the developer register (a lens may rename it with its terminology).
    public var title: LocalizedStringResource { title(register: .technical) }

    /// The row's title in `register` (pp-07, decisions/pp-07-plain-names.md): the plain register says what a person who
    /// is not technical would call the page ("Things to check" for Findings); the technical register is today's name.
    /// Folder and file pages are named for the folder or file in both.
    public func title(register: WordRegister) -> LocalizedStringResource {
        guard register == .plain else { return technicalTitle }
        switch self {
        case .today: return ShellText.core("sidebar.today")
        case .systems: return ShellText.core("sidebar.plain.systems")
        case .decisions: return ShellText.core("sidebar.decisions")
        case .ideas: return ShellText.core("sidebar.ideas")
        case .documents: return ShellText.core("sidebar.documents")
        case .agentContext: return ShellText.core("sidebar.plain.agent_context")
        case .timeline: return ShellText.core("sidebar.plain.timeline")
        case .agents: return ShellText.core("sidebar.plain.agents")
        case .findings(nil): return ShellText.core("sidebar.plain.findings")
        case let .findings(filter?): return filter.title(register: .plain)
        case .folder, .file, .repository: return technicalTitle
        }
    }

    private var technicalTitle: LocalizedStringResource {
        switch self {
        case .today: ShellText.core("sidebar.today")
        case .systems: ShellText.core("sidebar.systems")
        case .decisions: ShellText.core("sidebar.decisions")
        case .ideas: ShellText.core("sidebar.ideas")
        case .documents: ShellText.core("sidebar.documents")
        case .agentContext: ShellText.core("sidebar.agent_context")
        case .timeline: ShellText.core("sidebar.timeline")
        case .agents: ShellText.core("sidebar.agents")
        case .findings(nil): ShellText.core("sidebar.findings")
        case let .findings(filter?): filter.title
        // The root folder is named for its repository where the repository is known (SidebarModel); this is the
        // fallback.
        case .repository: ShellText.resource("repository.page.title", table: "RepositoryPage")
        case let .file(path): FileText.string("file.title \(FolderPath.name(of: path))")
        case let .folder(path): path.isEmpty ? ShellText.core("sidebar.folder.root") : ShellText.core("sidebar.folder \(FolderPath.name(of: path))")
        }
    }
}

/// Findings' saved filters (APP_DESIGN §4.4): child rows of Findings.
public enum FindingsFilter: Codable, Hashable, Sendable {
    case safeToArchive
    case conflicts
    case agentFiles
    /// Findings a repository's quiet start is holding back (the quiet-start banner's link).
    case heldByQuietStart(repoID: String)

    /// The filters shown under Findings for every repository; `heldByQuietStart` appears only through its banner.
    public static let saved: [FindingsFilter] = [.safeToArchive, .conflicts, .agentFiles]

    /// APP_DESIGN §5.6: Safe to archive `archivebox`; Conflicts the contradiction glyph; Agent files the Agent
    /// Context glyph; held findings the Findings glyph (decisions/m7a-01-sidebar-destinations.md).
    public var symbolName: String {
        switch self {
        case .safeToArchive: "archivebox"
        case .conflicts: "exclamationmark.arrow.triangle.2.circlepath"
        case .agentFiles: "text.and.command.macwindow"
        case .heldByQuietStart: "stethoscope"
        }
    }

    public var title: LocalizedStringResource { title(register: .technical) }

    /// The filter's name in `register`: the plain register avoids "conflicts", "agent files" and "quiet start".
    public func title(register: WordRegister) -> LocalizedStringResource {
        switch (self, register) {
        case (.safeToArchive, _): ShellText.core("findings.filter.safe_to_archive")
        case (.conflicts, .technical): ShellText.core("findings.filter.conflicts")
        case (.conflicts, .plain): ShellText.core("findings.plain.filter.conflicts")
        case (.agentFiles, .technical): ShellText.core("findings.filter.agent_files")
        case (.agentFiles, .plain): ShellText.core("findings.plain.filter.agent_files")
        case (.heldByQuietStart, .technical): ShellText.core("findings.filter.held_by_quiet_start")
        case (.heldByQuietStart, .plain): ShellText.core("findings.plain.filter.held_by_quiet_start")
        }
    }
}

/// The three labelled sidebar sections, in order (sentence case: Font.ds.sectionLabel, never ALL CAPS).
public enum SidebarSection: String, Codable, CaseIterable, Hashable, Sendable {
    case knowledge
    case sources
    case activity

    public var title: LocalizedStringResource {
        switch self {
        case .knowledge: ShellText.core("sidebar.section.knowledge")
        case .sources: ShellText.core("sidebar.section.sources")
        case .activity: ShellText.core("sidebar.section.activity")
        }
    }
}

/// Milestones that own shell screens (matches the names in clients/apple/Config/CurrentMilestone).
public enum ShellMilestone: String, Codable, Hashable, Sendable {
    case m7a = "M7a"
    case m7b = "M7b"
    case m7c = "M7c"
}
