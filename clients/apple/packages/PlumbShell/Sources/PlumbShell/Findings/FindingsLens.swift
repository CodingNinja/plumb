import PlumbClient

/// The lenses of the Findings page (Mail's mailboxes, then Photos' filters). They replace the four saved filters
/// the sidebar used to list under Findings: Safe to Archive, Conflicts, Agent Files and Held by Quiet Start.
/// decisions/pp-03-lenses.md has the old-route mapping.
enum FindingsLens: String, CaseIterable, Sendable, Hashable {
    case all, safeToArchive, conflicts, agentFiles, quietStart

    /// The lens an old route or link lands on; nil is the plain Findings page. Held by Quiet Start opens the Quiet
    /// Start lens (the daemon marks each held finding, m89-09).
    init(route filter: FindingsFilter?) {
        switch filter {
        case .safeToArchive?: self = .safeToArchive
        case .conflicts?: self = .conflicts
        case .agentFiles?: self = .agentFiles
        case .heldByQuietStart?: self = .quietStart
        case nil: self = .all
        }
    }

    /// The lens's name in `register`. Conflicts and Agent files are the saved filters of the sidebar's table
    /// (`FindingsFilter.title(register:)`), so the one table names them everywhere; All and Safe to archive are plain.
    func title(register: WordRegister) -> String {
        switch self {
        case .all: FindingsWords.string("findings.lens.all")
        case .safeToArchive: FindingsWords.string("findings.lens.safeToArchive")
        case .conflicts: String(localized: FindingsFilter.conflicts.title(register: register))
        case .agentFiles: String(localized: FindingsFilter.agentFiles.title(register: register))
        case .quietStart: String(localized: ShellText.knowledge("knowledge.findings.lens.quietStart"))
        }
    }

    /// What the lens holds, in a plain line (its tooltip).
    func help(register: WordRegister) -> String {
        let plain = register == .plain
        switch self {
        case .all: return FindingsWords.string(plain ? "findings.plain.lens.all.help" : "findings.lens.all.help")
        case .safeToArchive: return FindingsWords.string("findings.lens.safeToArchive.help")
        case .conflicts: return FindingsWords.string(plain ? "findings.plain.lens.conflicts.help" : "findings.lens.conflicts.help")
        case .agentFiles: return FindingsWords.string(plain ? "findings.plain.lens.agentFiles.help" : "findings.lens.agentFiles.help")
        case .quietStart: return String(localized: ShellText.knowledge("knowledge.findings.lens.quietStart.help"))
        }
    }

    var symbolName: String {
        switch self {
        case .all: "tray.full"
        case .safeToArchive: "archivebox"
        case .conflicts: "exclamationmark.arrow.triangle.2.circlepath"
        case .agentFiles: "text.and.command.macwindow"
        case .quietStart: "moon.zzz"
        }
    }

    /// Whether a finding belongs to the lens. Conflicts are findings where two documents disagree or two sources
    /// claim the same ground; agent files are the findings of instruction and agent files.
    func contains(_ row: FindingRow) -> Bool {
        switch self {
        case .all: true
        case .safeToArchive: ArchiveKind(ruleID: row.ruleID) != nil
        case .conflicts: row.category == .consistency || row.category == .authority || row.ruleID.contains("conflict")
        case .agentFiles: row.category == .instructions || row.category == .agent
        case .quietStart: row.heldByQuietStart == true
        }
    }

    /// The open findings of each lens: the ONE definition behind every findings number (decisions/fp-24c-findings-counts.md).
    /// A finding is open when it is confirmed (needs a look) or suspected (only possible); the count of a lens is its open
    /// findings, so the sidebar, the window's count and the lens chips all say the same number for the same findings.
    struct OpenCounts: Sendable {
        var total: [FindingsLens: Int] = [:]
        var needsALook: [FindingsLens: Int] = [:]
        var possible: [FindingsLens: Int] = [:]
    }

    nonisolated static func openCounts(of rows: [FindingRow]) -> OpenCounts {
        var result = OpenCounts()
        for row in rows where FindingsWords.openStates.contains(row.state) {
            for lens in FindingsLens.allCases where lens.contains(row) {
                result.total[lens, default: 0] += 1
                if row.state == .suspected { result.possible[lens, default: 0] += 1 } else { result.needsALook[lens, default: 0] += 1 }
            }
        }
        return result
    }

    /// How many open findings of `rows` each lens holds (see `openCounts`).
    nonisolated static func counts(of rows: [FindingRow]) -> [FindingsLens: Int] { openCounts(of: rows).total }

    /// How many of each lens's open findings need a look (confirmed) and how many are only possible (suspected). The page
    /// says the two apart, as the Agents page does, so one number never mixes a fact with a guess.
    nonisolated static func splitCounts(of rows: [FindingRow]) -> (needsALook: [FindingsLens: Int], possible: [FindingsLens: Int]) {
        let open = openCounts(of: rows)
        return (open.needsALook, open.possible)
    }

    /// "3 need a look · 2 possible"; just "3 need a look" when none is only possible, nil when nothing is open.
    static func split(needsALook: Int, possible: Int) -> String? {
        guard needsALook + possible > 0 else { return nil }
        let first = String(localized: HealthWords.count(needsALook))
        guard possible > 0 else { return first }
        return String(localized: ShellText.knowledge("knowledge.findings.split \(first) \(String(localized: ShellText.knowledge("knowledge.findings.possible \(possible)")))"))
    }
}
