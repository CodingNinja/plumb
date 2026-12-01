import Foundation

/// Strings of the fast decision review (triage keys, choices, grouping, many at once), table `ProposalReview`.
enum DecisionText {
    private static func s(_ key: StaticString, _ value: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: value, table: "ProposalReview", bundle: .module)
    }

    static var choicesHeading: String { s("decision.choices", "Choose one") }
    static var choicesHelp: String {
        s("decision.choices.help", "The agent weighed these ways to go. Press the number or click Choose and your pick is recorded as the decision; the others are kept as looked at, not chosen.")
    }
    static var recommended: String { s("decision.recommended", "Agent's pick") }
    static var recommendedHelp: String { s("decision.recommended.help", "The agent suggests this one. It's only a suggestion; the choice is yours.") }
    static var choose: String { s("decision.choose", "Choose") }
    static func chooseHelp(_ key: Int) -> String {
        s("decision.choose.help", "Records this as the decision (key \(key)). No file is changed.")
    }
    static var ownWordsHeading: String { s("decision.own.heading", "Something else") }
    static var ownWordsPrompt: String { s("decision.own.prompt", "Say what should be decided, in your own words") }
    static var ownWordsButton: String { s("decision.own.button", "Use My Words") }
    static var ownWordsHelp: String {
        s("decision.own.help", "Records what you wrote as the decision. The agent's options are kept as looked at, not chosen.")
    }
    static var chosen: String { s("decision.outcome.chosen", "Chosen") }
    static var considered: String { s("decision.outcome.considered", "Looked at, not chosen") }

    // Grouping
    static var groupBy: String { s("decision.group", "Group by") }
    static var groupNone: String { s("decision.group.none", "Newest first") }
    static var groupSession: String { s("decision.group.session", "Who sent it") }
    static var groupQuestion: String { s("decision.group.question", "Same question") }
    static var groupHelp: String {
        s("decision.group.help", "Puts decisions that belong together side by side, so you can settle them in one go.")
    }
    static var ungrouped: String { s("decision.group.other", "Other decisions") }
    static var noSession: String { s("decision.group.nosession", "Not from a session") }
    static func groupHeader(_ title: String, _ count: Int) -> String { "\(title) · \(count)" }

    // Keys
    static var keysHint: String {
        s("decision.keys", "Keys: 1–9 choose, A accept, R reject, L decide later, J and K move. ⌘-click or ⇧-click selects several.")
    }

    // Many at once
    static func selected(_ count: Int) -> String { s("decision.bulk.title", "\(count) decisions selected") }
    static var bulkBody: String {
        s("decision.bulk.body", "Settle them together. Accept takes the agent's pick for each (or just accepts when there is no choice to make). Changes to files are never applied in bulk; open them one at a time.")
    }
    static var bulkAccept: String { s("decision.bulk.accept", "Accept Agent's Picks") }
    static var bulkAcceptHelp: String {
        s("decision.bulk.accept.help", "Records the agent's pick for each selected decision. Decisions with several options and no pick, and changes to files, are left for you.")
    }
    static var bulkReject: String { s("decision.bulk.reject", "Reject All…") }
    static var bulkRejectHelp: String { s("decision.bulk.reject.help", "Rejects every selected one with the same reason, which you write next.") }
    static var bulkLater: String { s("decision.bulk.later", "Decide Later") }
    static var bulkLaterHelp: String { s("decision.bulk.later.help", "Sets all of them aside. They stay under Set Aside until you decide.") }
    static var bulkRejectTitle: String { s("decision.bulk.reject.title", "Reject these decisions") }
    static var bulkRejectPrompt: String { s("decision.bulk.reject.prompt", "Why? One line; the agents see it.") }
    static var bulkRejectConfirm: String { s("decision.bulk.reject.confirm", "Reject") }
    static var cancel: String { s("decision.cancel", "Cancel") }
    static func accepted(_ n: Int) -> String { s("decision.bulk.accepted", "Accepted \(n).") }
    static func rejected(_ n: Int) -> String { s("decision.bulk.rejected", "Rejected \(n).") }
    static func setAside(_ n: Int) -> String { s("decision.bulk.later.done", "Set \(n) aside.") }
    static func skipped(_ n: Int) -> String { s("decision.bulk.skipped", "\(n) left for you to look at one at a time.") }
}
