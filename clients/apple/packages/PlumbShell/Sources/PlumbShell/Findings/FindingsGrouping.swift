import Foundation
import PlumbClient

/// One heading of the findings list and the rows under it.
struct FindingSection: Identifiable, Hashable, Sendable {
    let id: String
    let title: String
    /// One line that says what the group is (Safe to archive groups carry the rule in plain words).
    var note: String?
    var rows: [FindingRow]
}

/// The kinds of Safe to archive (APP_DESIGN 4.5.16), each the rendering of one family of finding rules.
enum ArchiveKind: String, CaseIterable, Identifiable, Hashable, Sendable {
    case sessionArtifacts, completedPlans, superseded, exactDuplicates, islands

    var id: String { rawValue }

    /// The kind a finding belongs to, by its rule (`lifecycle.temporary_never_finalised@1` and so on); nil when the
    /// rule is not one that makes a document safe to archive.
    init?(ruleID: String) {
        let name = ruleID.split(separator: "@").first.map(String.init) ?? ruleID
        switch name {
        case "lifecycle.temporary_never_finalised": self = .sessionArtifacts
        case "lifecycle.plan_probably_completed": self = .completedPlans
        case "duplication.exact": self = .exactDuplicates
        case "orphan.island": self = .islands
        default:
            guard name.hasPrefix("lifecycle.superseded") else { return nil }
            self = .superseded
        }
    }

    var title: String {
        switch self {
        case .sessionArtifacts: FindingsWords.string("findings.archive.kind.session", plain: "findings.plain.archive.kind.session")
        case .completedPlans: FindingsWords.string("findings.archive.kind.plans")
        case .superseded: FindingsWords.string("findings.archive.kind.superseded")
        case .exactDuplicates: FindingsWords.string("findings.archive.kind.duplicates")
        case .islands: FindingsWords.string("findings.archive.kind.islands")
        }
    }

    /// Why a document is in this group, in one plain line.
    var note: String {
        switch self {
        case .sessionArtifacts: FindingsWords.string("findings.archive.note.session", plain: "findings.plain.archive.note.session")
        case .completedPlans: FindingsWords.string("findings.archive.note.plans")
        case .superseded: FindingsWords.string("findings.archive.note.superseded")
        case .exactDuplicates: FindingsWords.string("findings.archive.note.duplicates")
        case .islands: FindingsWords.string("findings.archive.note.islands", plain: "findings.plain.archive.note.islands")
        }
    }
}

/// Filtering and grouping of the loaded findings. Pure; the model runs it when rows or filters change, never a view body.
enum FindingsGrouping {
    /// Rows that pass the client-side filters: type, how it is known and the search text.
    static func filter(_ rows: [FindingRow], category: FindingCategory?, basis: Basis?, text: String) -> [FindingRow] {
        let query = SearchQuery(text)
        guard category != nil || basis != nil || !query.isEmpty else { return rows }
        return rows.filter { row in
            (category == nil || row.category == category) && (basis == nil || row.basis == basis)
                && (query.isEmpty || query.matches(row.title, row.subject?.path, row.subject?.title))
        }
    }

    /// Groups by category. Groups with the most urgent finding come first, then by category order; rows keep the
    /// daemon's order (most severe first).
    static func byCategory(_ rows: [FindingRow]) -> [FindingSection] {
        var order: [String] = []
        var groups: [String: [FindingRow]] = [:]
        for row in rows {
            if groups[row.category.rawValue] == nil { order.append(row.category.rawValue) }
            groups[row.category.rawValue, default: []].append(row)
        }
        let ranked = order.sorted { a, b in
            let (ra, rb) = (urgency(groups[a] ?? []), urgency(groups[b] ?? []))
            if ra != rb { return ra < rb }
            return position(a) < position(b)
        }
        return ranked.map { raw in
            FindingSection(id: raw, title: FindingsWords.category(FindingCategory(rawValue: raw)), note: nil, rows: groups[raw] ?? [])
        }
    }

    /// Safe to archive: the rows that qualify, in the five groups of the design; empty groups are left out.
    static func archive(_ rows: [FindingRow]) -> [FindingSection] {
        var groups: [ArchiveKind: [FindingRow]] = [:]
        for row in rows where FindingsWords.openStates.contains(row.state) {
            if let kind = ArchiveKind(ruleID: row.ruleID) { groups[kind, default: []].append(row) }
        }
        return ArchiveKind.allCases.compactMap { kind in
            groups[kind].map { FindingSection(id: kind.rawValue, title: kind.title, note: kind.note, rows: $0) }
        }
    }

    private static let severityRank: [String: Int] = ["critical": 0, "high": 1, "medium": 2, "low": 3, "info": 4]

    private static func urgency(_ rows: [FindingRow]) -> Int {
        rows.map { severityRank[$0.severity.rawValue] ?? 5 }.min() ?? 5
    }

    private static func position(_ raw: String) -> Int {
        FindingsWords.categoryOrder.firstIndex(of: raw) ?? FindingsWords.categoryOrder.count
    }
}

/// How crowded the repository root is: Markdown files at the top level and how many are agent session artifacts.
struct RootClutter: Equatable, Sendable {
    /// The header shows from this many root Markdown files (APP_DESIGN 4.5.16).
    static let threshold = 8

    var markdownFiles: Int
    var sessionArtifacts: Int

    var isShown: Bool { markdownFiles >= Self.threshold }

    /// Counted from `documents.list`: root-level `.md` files, and of those the ones a session left behind.
    init(documents: [DocumentRow], artifactPaths: Set<String>) {
        let root = documents.filter { !$0.path.contains("/") && $0.path.lowercased().hasSuffix(".md") }
        markdownFiles = root.count
        sessionArtifacts = root.filter { $0.intent == .sessionNotes || artifactPaths.contains($0.path) }.count
    }
}

/// What "Copy archive commands" and "Copy fix for an AI agent" put on the pasteboard for Safe to archive.
enum ArchiveText {
    static let folder = "docs/_archive"

    /// `mkdir` and `git mv` lines for every path, then a commit message. Paths already in the archive are skipped.
    static func commands(paths: [String]) -> String {
        let moving = Array(NSOrderedSet(array: paths).array.compactMap { $0 as? String }).filter { !$0.hasPrefix(folder + "/") }
        guard !moving.isEmpty else { return "" }
        var lines: [String] = []
        let dirs = NSOrderedSet(array: moving.compactMap { path -> String? in
            let dir = (path as NSString).deletingLastPathComponent
            return dir.isEmpty ? nil : "\(folder)/\(dir)"
        }).array.compactMap { $0 as? String }
        lines.append("mkdir -p \(quote(folder))" + dirs.map { " " + quote($0) }.joined())
        for path in moving { lines.append("git mv \(quote(path)) \(quote(folder + "/" + path))") }
        let subject = String(localized: ShellText.findings("findings.archive.commit.subject \(moving.count)"))
        lines.append("git commit -m \(quote(subject))")
        return lines.joined(separator: "\n") + "\n"
    }

    /// Single-quoted for a shell, with any quote inside it closed and reopened.
    static func quote(_ text: String) -> String {
        if text.allSatisfy({ $0.isLetter || $0.isNumber || "/._-".contains($0) }) { return text }
        return "'" + text.replacingOccurrences(of: "'", with: "'\\''") + "'"
    }

    /// Instructions an AI agent can follow: move these files, then fix what linked to them.
    static func fixPrompt(rows: [FindingRow]) -> String {
        var lines = [String(localized: ShellText.findings("findings.archive.prompt.intro \(rows.count) \(folder)"))]
        for row in rows {
            guard let path = row.subject?.path else { continue }
            let kind = ArchiveKind(ruleID: row.ruleID)?.title ?? ""
            lines.append("- \(path)" + (kind.isEmpty ? "" : " (\(kind))"))
        }
        lines.append("")
        lines.append(String(localized: ShellText.findings("findings.archive.prompt.outro")))
        return lines.joined(separator: "\n")
    }
}
