import Foundation
import Observation
import PlumbClient

/// How the review list is laid out and which rows are selected (one or many). The model keeps the single selected
/// proposal; this holds the rest of the triage state, so the list can group related decisions and settle many at once.
@MainActor
@Observable
final class DecisionTriage {
    enum Grouping: String, CaseIterable, Identifiable {
        case none, session, question
        var id: String { rawValue }
        var title: String {
            switch self {
            case .none: DecisionText.groupNone
            case .session: DecisionText.groupSession
            case .question: DecisionText.groupQuestion
            }
        }
    }

    struct Group: Identifiable {
        var id: String
        var title: String?
        var proposals: [Proposal]
    }

    var grouping: Grouping = .none
    var selection: Set<String> = []
    var rejectManyDraft: String?

    /// Groups in the order the first member appears (newest first). Without a title, a group is just the list.
    func groups(of proposals: [Proposal]) -> [Group] {
        switch grouping {
        case .none:
            return [Group(id: "all", title: nil, proposals: proposals)]
        case .session:
            return bucket(proposals) { $0.sessionID.flatMap { $0.isEmpty ? nil : $0 } ?? "" }
                .map { key, members in
                    Group(id: "s:" + key, title: key.isEmpty ? DecisionText.noSession : ProposalText.session(key), proposals: members)
                }
        case .question:
            let all = bucket(proposals) { $0.title.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
            var result: [Group] = []
            var singles: [Proposal] = []
            for (key, members) in all {
                if members.count > 1 {
                    result.append(Group(id: "q:" + key, title: members[0].title, proposals: members))
                } else {
                    singles += members
                }
            }
            if !singles.isEmpty { result.append(Group(id: "q:other", title: DecisionText.ungrouped, proposals: singles)) }
            return result
        }
    }

    private func bucket(_ proposals: [Proposal], by key: (Proposal) -> String) -> [(String, [Proposal])] {
        var order: [String] = []
        var members: [String: [Proposal]] = [:]
        for proposal in proposals {
            let k = key(proposal)
            if members[k] == nil { order.append(k) }
            members[k, default: []].append(proposal)
        }
        return order.map { ($0, members[$0] ?? []) }
    }
}

extension Proposal {
    /// The option an agent marked as its pick, if any.
    var recommendedOption: ProposalOption? { options?.first { $0.recommended } }
    var hasChoices: Bool { (options?.count ?? 0) > 1 }
}
