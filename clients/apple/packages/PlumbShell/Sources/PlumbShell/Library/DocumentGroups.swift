import Foundation
import PlumbClient
import PlumbDesign

/// One section of the Cards and List views: the documents under one heading, already in the chosen order.
public struct DocumentGroup: Identifiable, Hashable, Sendable {
    /// Stable within one grouping ("architecture", "today", a folder path); the collapsed state is stored by it.
    public let id: String
    public let title: String
    /// One plain-words line under the title saying what belongs here and why it matters; empty when a grouping has none.
    public let subtitle: String
    public let rows: [WireDocumentRow]

    public var count: Int { rows.count }

    public init(id: String, title: String, subtitle: String = "", rows: [WireDocumentRow]) {
        self.id = id
        self.title = title
        self.subtitle = subtitle
        self.rows = rows
    }
}

/// One row of the table: a document, or (in Folders) a folder with its documents and subfolders as `children`.
/// Folder rows exist only here; nothing outside the Folders view sees them.
public struct DocumentNode: Identifiable, Sendable {
    public let id: String
    public let row: WireDocumentRow?
    let folderName: String
    /// Documents under a folder, at any depth.
    public let count: Int
    public var children: [DocumentNode]?

    init(row: WireDocumentRow) {
        id = row.docUID
        self.row = row
        folderName = ""
        count = 0
        children = nil
    }

    init(folderPath: String, name: String, count: Int, children: [DocumentNode]) {
        id = "folder:" + folderPath
        row = nil
        folderName = name
        self.count = count
        self.children = children
    }

    public var isFolder: Bool { row == nil }
    var title: String { row?.title ?? folderName }
    var path: String { row?.path ?? "" }
    var changedSortKey: Date { row?.changedSortKey ?? .distantPast }
    var intentRank: Int { row?.intentRank ?? -1 }
    var trustRank: Int { row?.trustRank ?? -1 }
    var freshnessRank: Int { row?.freshnessRank ?? -1 }
    var sizeBytes: Int64 { row?.sizeBytes ?? 0 }
    /// The table's text for the engine columns; empty until an engine has filled them.
    var kindText: String { row.map { $0.intentTitle } ?? "" }
    var trustText: String {
        guard let row, row.trustRank < WireDocumentRow.trustOrder.count else { return "" }
        return String(localized: DocumentsLayoutBuilder.trustTitle(WireDocumentRow.trustOrder[row.trustRank]))
    }
    var authorText: String { row?.authorText ?? "" }
    var wordsSortKey: Int64 { row?.wordsSortKey ?? -1 }
}

/// What the screen knows about intents: the order of the sections, the family each belongs to (the card's top rule
/// and glyph tile colour) and the words.
public enum DocumentIntents {
    static let unclassifiedKey = "unclassified"

    /// The section order: reference material first, then guides, decisions, explorations, plans, records, agent files.
    public static let order: [Intent] = [
        .architecture, .specification, .apiReference, .readme, .policy, .generatedReference, .testDocs,
        .guideSetup, .decision, .designProposal, .investigation, .research, .plan, .todo,
        .sessionNotes, .changelog, .meetingNotes, .agentInstructions, .lfsPointer, .other,
    ]

    /// The position of an intent in `order`; not classified yet is last.
    static func rank(_ intent: Intent?) -> Int {
        guard let intent, intent != .unknown else { return order.count + 1 }
        return order.firstIndex(of: intent) ?? order.count
    }

    /// The grouping key of a row's intent: absent, `unknown` and not computed are all "unclassified".
    static func key(_ intent: Intent?) -> String {
        guard let intent, intent != .unknown else { return unclassifiedKey }
        return intent.rawValue
    }

    /// The family of an intent, as the daemon groups them (service/scores intentFamily). One mapping here because
    /// `documents.list` rows carry the intent, not its family.
    public static func family(_ intent: Intent?) -> DSIntentFamily {
        switch intent {
        case .readme, .architecture, .specification, .apiReference, .generatedReference, .testDocs, .policy: .reference
        case .guideSetup: .guide
        case .decision: .decision
        case .designProposal, .investigation, .research: .exploration
        case .plan, .todo: .plan
        case .sessionNotes, .changelog, .meetingNotes: .record
        case .agentInstructions: .agent
        default: .other
        }
    }

    public static func symbol(_ intent: Intent?) -> DS.Symbol.Intent {
        intent.map(DS.Symbol.Intent.init) ?? .other
    }

    /// "Architecture"; a section name for an intent this build does not know shows the daemon's word, humanised.
    public static func title(_ intent: Intent?) -> String {
        guard let intent, intent != .unknown else {
            return String(localized: ShellText.library("library.documents.intent.unclassified"))
        }
        let resource: LocalizedStringResource? = switch intent {
        case .readme: ShellText.library("library.documents.intent.readme", plain: "library.plain.documents.intent.readme")
        case .architecture: ShellText.library("library.documents.intent.architecture")
        case .designProposal: ShellText.library("library.documents.intent.design_proposal")
        case .decision: ShellText.library("library.documents.intent.decision")
        case .specification: ShellText.library("library.documents.intent.specification")
        case .apiReference: ShellText.library("library.documents.intent.api_reference", plain: "library.plain.documents.intent.api_reference")
        case .guideSetup: ShellText.library("library.documents.intent.guide_setup")
        case .plan: ShellText.library("library.documents.intent.plan")
        case .todo: ShellText.library("library.documents.intent.todo")
        case .investigation: ShellText.library("library.documents.intent.investigation")
        case .sessionNotes: ShellText.library("library.documents.intent.session_notes")
        case .agentInstructions: ShellText.library("library.documents.intent.agent_instructions", plain: "library.plain.documents.intent.agent_instructions")
        case .changelog: ShellText.library("library.documents.intent.changelog", plain: "library.plain.documents.intent.changelog")
        case .meetingNotes: ShellText.library("library.documents.intent.meeting_notes")
        case .testDocs: ShellText.library("library.documents.intent.test_docs")
        case .research: ShellText.library("library.documents.intent.research")
        case .policy: ShellText.library("library.documents.intent.policy")
        case .generatedReference: ShellText.library("library.documents.intent.generated_reference", plain: "library.plain.documents.intent.generated_reference")
        case .lfsPointer: ShellText.library("library.documents.intent.lfs_pointer", plain: "library.plain.documents.intent.lfs_pointer")
        case .other: ShellText.library("library.documents.intent.other")
        default: nil
        }
        if let resource { return String(localized: resource) }
        let words = intent.rawValue.replacingOccurrences(of: "_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }

    /// The line under a section's title: what belongs in the group and why it matters, in plain words ("Write-ups of
    /// something someone looked into..."). Empty for an intent this build does not know, rather than a guess.
    public static func about(_ intent: Intent?) -> String {
        guard let intent, intent != .unknown else {
            return String(localized: ShellText.library("library.documents.intent.unclassified.about"))
        }
        let resource: LocalizedStringResource? = switch intent {
        case .readme: ShellText.library("library.documents.intent.readme.about")
        case .architecture: ShellText.library("library.documents.intent.architecture.about")
        case .designProposal: ShellText.library("library.documents.intent.design_proposal.about")
        case .decision: ShellText.library("library.documents.intent.decision.about")
        case .specification: ShellText.library("library.documents.intent.specification.about")
        case .apiReference: ShellText.library("library.documents.intent.api_reference.about")
        case .guideSetup: ShellText.library("library.documents.intent.guide_setup.about")
        case .plan: ShellText.library("library.documents.intent.plan.about")
        case .todo: ShellText.library("library.documents.intent.todo.about")
        case .investigation: ShellText.library("library.documents.intent.investigation.about")
        case .sessionNotes: ShellText.library("library.documents.intent.session_notes.about")
        case .agentInstructions: ShellText.library("library.documents.intent.agent_instructions.about", plain: "library.plain.documents.intent.agent_instructions.about")
        case .changelog: ShellText.library("library.documents.intent.changelog.about")
        case .meetingNotes: ShellText.library("library.documents.intent.meeting_notes.about")
        case .testDocs: ShellText.library("library.documents.intent.test_docs.about")
        case .research: ShellText.library("library.documents.intent.research.about")
        case .policy: ShellText.library("library.documents.intent.policy.about")
        case .generatedReference: ShellText.library("library.documents.intent.generated_reference.about")
        case .lfsPointer: ShellText.library("library.documents.intent.lfs_pointer.about")
        case .other: ShellText.library("library.documents.intent.other.about")
        default: nil
        }
        return resource.map { String(localized: $0) } ?? ""
    }
}

/// Arrow-key movement across the cards of the grouped grid. Pure, so it is tested without a view.
public enum DocumentCardNavigation {
    public enum Direction: Sendable { case left, right, up, down }

    /// The card the arrow lands on, or nil at an edge. Left and right walk the whole list across section breaks; up
    /// and down keep the column inside a section and cross a break into the nearest card of the next section.
    public static func move(from id: String?, _ direction: Direction, in groups: [DocumentGroup], columns: Int) -> String? {
        let columns = max(1, columns)
        guard let id else { return groups.first?.rows.first?.docUID }
        for (g, group) in groups.enumerated() {
            guard let i = group.rows.firstIndex(where: { $0.docUID == id }) else { continue }
            switch direction {
            case .left:
                if i > 0 { return group.rows[i - 1].docUID }
                return g > 0 ? groups[g - 1].rows.last?.docUID : nil
            case .right:
                if i + 1 < group.rows.count { return group.rows[i + 1].docUID }
                return g + 1 < groups.count ? groups[g + 1].rows.first?.docUID : nil
            case .up:
                if i >= columns { return group.rows[i - columns].docUID }
                guard g > 0 else { return nil }
                let previous = groups[g - 1].rows
                let column = i % columns
                // The same column of the previous section's last row, or its last card when that row is shorter.
                let lastRowStart = (previous.count - 1) / columns * columns
                return previous[min(lastRowStart + column, previous.count - 1)].docUID
            case .down:
                if i + columns < group.rows.count { return group.rows[i + columns].docUID }
                let lastRowStart = (group.rows.count - 1) / columns * columns
                if i < lastRowStart {
                    // A short last row: the last card, which sits below this column's gap.
                    return group.rows.last?.docUID
                }
                guard g + 1 < groups.count else { return nil }
                let next = groups[g + 1].rows
                return next[min(i % columns, next.count - 1)].docUID
            }
        }
        return groups.first?.rows.first?.docUID
    }

    /// How many columns the adaptive grid lays out in `width` points, for cards of `minimum` width and `spacing`.
    public static func columns(width: CGFloat, minimum: CGFloat, spacing: CGFloat) -> Int {
        guard width > 0 else { return 1 }
        return max(1, Int((width + spacing) / (minimum + spacing)))
    }
}
