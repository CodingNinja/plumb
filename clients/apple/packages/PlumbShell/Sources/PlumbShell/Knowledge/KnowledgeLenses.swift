import PlumbClient
import SwiftUI

/// The lenses of the Decisions, Ideas and Systems pages: the capsules under the page title (Mail's mailboxes). Each
/// narrows the page to one group of statuses, so a reader can ask "what did we agree?" or "what is still open?"
/// without a menu. decisions/pp-03-lenses.md records which statuses each lens holds.
protocol KnowledgeLens: CaseIterable, Hashable, Sendable, RawRepresentable where RawValue == String {
    associatedtype Row
    var title: String { get }
    var help: String { get }
    var symbolName: String { get }
    func contains(_ row: Row) -> Bool
}

extension KnowledgeLens where Self: CaseIterable {
    /// How many of `rows` each lens holds.
    static func counts(of rows: [Row]) -> [Self: Int] {
        var counts: [Self: Int] = [:]
        for lens in allCases { counts[lens] = rows.reduce(0) { $0 + (lens.contains($1) ? 1 : 0) } }
        return counts
    }

    /// The capsules, with the counts VoiceOver reads.
    static func items(counts: [Self: Int]) -> [CategoryItem] {
        allCases.map { CategoryItem(id: $0.rawValue, title: $0.title, symbol: $0.symbolName, count: counts[$0], help: $0.help) }
    }
}

enum DecisionLens: String, KnowledgeLens {
    case all, accepted, underDiscussion, possible, replaced

    var title: String {
        switch self {
        case .all: KnowledgeText.w("lens.decisions.all", "All")
        case .accepted: KnowledgeText.w("lens.decisions.accepted", "Accepted")
        case .underDiscussion: KnowledgeText.w("lens.decisions.underDiscussion", "Under discussion")
        case .possible: KnowledgeText.w("lens.decisions.possible", "Possible")
        case .replaced: KnowledgeText.w("lens.decisions.replaced", "Replaced")
        }
    }

    var help: String {
        switch self {
        case .all: KnowledgeText.w("lens.decisions.all.help", "Every decision Plumb found.")
        case .accepted: KnowledgeText.w("lens.decisions.accepted.help", "Agreed. This is what the project does.")
        case .underDiscussion: KnowledgeText.w("lens.decisions.underDiscussion.help", "Suggested, but not agreed yet.")
        case .possible: KnowledgeText.w("lens.decisions.possible.help", "Plumb thinks the text of a document is a decision, but nobody has written it down as one.")
        case .replaced: KnowledgeText.w("lens.decisions.replaced.help", "A later decision took their place.")
        }
    }

    var symbolName: String {
        switch self {
        case .all: "signpost.right.and.left"
        case .accepted: "checkmark.circle"
        case .underDiscussion: "bubble.left.and.bubble.right"
        case .possible: "questionmark.circle"
        case .replaced: "arrow.triangle.swap"
        }
    }

    /// What an AI only guessed (a hypothesis) is Possible and nothing else, as the page never mixes it in with records.
    func contains(_ row: DecisionRow) -> Bool {
        let guessed = row.basis == .hypothesis
        switch self {
        case .all: return true
        case .possible: return guessed
        case .accepted: return !guessed && row.status == "accepted"
        case .underDiscussion: return !guessed && row.status == "proposed"
        case .replaced: return !guessed && row.status == "superseded"
        }
    }
}

enum IdeaLens: String, KnowledgeLens {
    case all, openQuestions, deferred, rejected, done

    var title: String {
        switch self {
        case .all: KnowledgeText.w("lens.ideas.all", "All")
        case .openQuestions: KnowledgeText.w("lens.ideas.openQuestions", "Open questions")
        case .deferred: KnowledgeText.w("lens.ideas.deferred", "Deferred")
        case .rejected: KnowledgeText.w("lens.ideas.rejected", "Rejected")
        case .done: KnowledgeText.w("lens.ideas.done", "Done")
        }
    }

    var help: String {
        switch self {
        case .all: KnowledgeText.w("lens.ideas.all.help", "Every idea Plumb found.")
        case .openQuestions: KnowledgeText.w("lens.ideas.openQuestions.help", "Ideas and questions nobody has settled: suggested, being explored, or still open.")
        case .deferred: KnowledgeText.w("lens.ideas.deferred.help", "Set aside for now. Each says when to look again.")
        case .rejected: KnowledgeText.w("lens.ideas.rejected.help", "Considered and turned down, or left alone for so long that nobody is pursuing them.")
        case .done: KnowledgeText.w("lens.ideas.done.help", "Ideas that were built.")
        }
    }

    var symbolName: String {
        switch self {
        case .all: "lightbulb"
        case .openQuestions: "questionmark.bubble"
        case .deferred: "clock.arrow.circlepath"
        case .rejected: "xmark.circle"
        case .done: "checkmark.circle"
        }
    }

    func contains(_ row: IdeaRow) -> Bool {
        switch self {
        case .all: true
        case .openQuestions: ["open_question", "proposed", "exploring"].contains(row.status)
        case .deferred: row.status == "deferred"
        case .rejected: row.status == "rejected" || row.status == "abandoned"
        case .done: row.status == "implemented"
        }
    }
}

/// The lenses of the Systems page. Coverage (how well a system is documented) is the "Thinly documented" lens, the
/// "Least documented first" sort and the words on each card; it is not a view of its own any more.
enum SystemLens: String, KnowledgeLens {
    case all, needsALook, thinlyDocumented, changedThisWeek

    var title: String {
        switch self {
        case .all: KnowledgeText.w("lens.systems.all", "All")
        case .needsALook: KnowledgeText.w("lens.systems.needsALook", "Needs a look")
        case .thinlyDocumented: KnowledgeText.w("lens.systems.thinlyDocumented", "Thinly documented")
        case .changedThisWeek: KnowledgeText.w("lens.systems.changedThisWeek", "Changed this week")
        }
    }

    var help: String {
        switch self {
        case .all: KnowledgeText.wp("lens.systems.all.help", "Every system Plumb found.", plain: "lens.plain.systems.all.help", "Every project area Plumb found.")
        case .needsALook: KnowledgeText.wp("lens.systems.needsALook.help", "Systems with open findings, documents that disagree about which is the source of truth, or documents that may be out of date.", plain: "lens.plain.systems.needsALook.help", "Project areas with open things to check, documents that disagree about which is the source of truth, or documents that may be out of date.")
        case .thinlyDocumented: KnowledgeText.wp("lens.systems.thinlyDocumented.help", "Systems with few documents, or none, describing them.", plain: "lens.plain.systems.thinlyDocumented.help", "Project areas with few documents, or none, describing them.")
        case .changedThisWeek: KnowledgeText.wp("lens.systems.changedThisWeek.help", "Systems with a document that changed in the last 7 days.", plain: "lens.plain.systems.changedThisWeek.help", "Project areas with a document that changed in the last 7 days.")
        }
    }

    var symbolName: String {
        switch self {
        case .all: "cube"
        case .needsALook: "exclamationmark.circle"
        case .thinlyDocumented: "doc.badge.ellipsis"
        case .changedThisWeek: "clock"
        }
    }

    func contains(_ row: SystemRow) -> Bool {
        switch self {
        case .all: true
        case .needsALook: row.openCount > 0 || row.competingCount > 0 || row.freshnessRank >= 3
        case .thinlyDocumented: row.coverage == "thin" || row.coverage == "missing"
        case .changedThisWeek: row.changedRecently > 0
        }
    }
}

/// A lens with nothing in it: says so, and what the lens is for, with a way back to everything.
struct KnowledgeLensEmpty: View {
    let symbolName: String
    let lens: String
    let help: String
    let showAll: () -> Void

    var body: some View {
        StateView.empty(
            symbol: symbolName,
            title: ShellText.knowledge("knowledge.lens.empty.title \(lens)"),
            message: ShellText.knowledge("knowledge.lens.empty.message \(help)"),
            action: StateAction(
                title: ShellText.knowledge("knowledge.lens.showAll"), help: ShellText.knowledge("knowledge.lens.showAll.help"), perform: showAll
            )
        )
    }
}
