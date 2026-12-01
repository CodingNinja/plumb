import Foundation
import PlumbClient

/// Strings of the proposal review (APP_DESIGN 4.5.20), table `ProposalReview`. The English sits beside each key as
/// its default value, so the screen reads right before the table's catalog exists (decisions/m89-06-proposals.md).
enum ProposalText {
    static let table = "ProposalReview"

    // MARK: Today row

    static func waitingRow(_ count: Int) -> String {
        String(localized: "proposals.row", defaultValue: "\(count) proposals from agents are waiting for your review", table: table, bundle: .module)
    }

    static var waitingRowOne: String {
        String(localized: "proposals.row.one", defaultValue: "1 proposal from an agent is waiting for your review", table: table, bundle: .module)
    }

    static var waitingRowHelp: String {
        String(
            localized: "proposals.row.help",
            defaultValue: "Coding agents can suggest changes to your documents and decisions, but they never change anything themselves. Open to apply, accept, reject or set each one aside.",
            table: table, bundle: .module
        )
    }

    static var waitingRowHint: String {
        String(localized: "proposals.row.hint", defaultValue: "Opens the proposals for review.", table: table, bundle: .module)
    }

    // MARK: Pane

    static var paneTitle: String {
        String(localized: "proposals.title", defaultValue: "Proposals from Agents", table: table, bundle: .module)
    }

    static var paneSubtitle: String {
        String(
            localized: "proposals.subtitle",
            defaultValue: "Nothing an agent proposes is written until you choose to. Agents only see what you decide.",
            table: table, bundle: .module
        )
    }

    static var done: String { String(localized: "proposals.done", defaultValue: "Done", table: table, bundle: .module) }
    static var tryAgain: String { String(localized: "proposals.try_again", defaultValue: "Try Again", table: table, bundle: .module) }
    static var sectionWaiting: String { String(localized: "proposals.section.waiting", defaultValue: "Waiting for you", table: table, bundle: .module) }
    static var sectionSetAside: String { String(localized: "proposals.section.set_aside", defaultValue: "Set aside", table: table, bundle: .module) }
    static var loading: String { String(localized: "proposals.loading", defaultValue: "Loading proposals…", table: table, bundle: .module) }
    static var loadingOne: String { String(localized: "proposals.loading.one", defaultValue: "Loading the proposal…", table: table, bundle: .module) }
    static var emptyTitle: String { String(localized: "proposals.empty.title", defaultValue: "Nothing to Review", table: table, bundle: .module) }

    static var emptyBody: String {
        String(
            localized: "proposals.empty.body",
            defaultValue: "No agent has proposed anything that's waiting for you. When one suggests a change or a decision, it appears here.",
            table: table, bundle: .module
        )
    }

    static var unavailableTitle: String {
        String(localized: "proposals.unavailable.title", defaultValue: "Proposals Aren't Available", table: table, bundle: .module)
    }

    static var unavailableBody: String {
        String(
            localized: "proposals.unavailable.body",
            defaultValue: "The Plumb service this window is connected to can't show proposals from agents. Quit and reopen Plumb to update it.",
            table: table, bundle: .module
        )
    }

    static var failedTitle: String {
        String(localized: "proposals.failed.title", defaultValue: "Couldn't Load Proposals", table: table, bundle: .module)
    }

    static var selectOne: String {
        String(localized: "proposals.select", defaultValue: "Select a proposal to review it.", table: table, bundle: .module)
    }

    // MARK: Kinds

    static func kind(_ kind: ProposalKind) -> String {
        switch kind {
        case .change: String(localized: "proposals.kind.change", defaultValue: "Proposed change", table: table, bundle: .module)
        case .decision: String(localized: "proposals.kind.decision", defaultValue: "Proposed decision", table: table, bundle: .module)
        case .idea: String(localized: "proposals.kind.idea", defaultValue: "Proposed idea", table: table, bundle: .module)
        case .supersede: String(localized: "proposals.kind.supersede", defaultValue: "Proposed replacement", table: table, bundle: .module)
        case .verification: String(localized: "proposals.kind.verification", defaultValue: "Says a document is checked", table: table, bundle: .module)
        case .sessionReport: String(localized: "proposals.kind.session", defaultValue: "Report of an agent's work", table: table, bundle: .module)
        default: String(localized: "proposals.kind.other", defaultValue: "Proposal", table: table, bundle: .module)
        }
    }

    static func from(_ agent: String?) -> String {
        if let agent, !agent.isEmpty {
            return String(localized: "proposals.from", defaultValue: "from \(agent)", table: table, bundle: .module)
        }
        return String(localized: "proposals.from.unknown", defaultValue: "from an agent", table: table, bundle: .module)
    }

    static func session(_ id: String) -> String {
        String(localized: "proposals.session", defaultValue: "session \(String(id.prefix(8)))", table: table, bundle: .module)
    }

    static var sessionHelp: String {
        String(
            localized: "proposals.session.help",
            defaultValue: "The agent's working session that sent this, so you can match it with what the agent told you.",
            table: table, bundle: .module
        )
    }

    // MARK: Fit

    static var fits: String { String(localized: "proposals.fit.ok", defaultValue: "Fits the file as it is now", table: table, bundle: .module) }

    static var fitsHelp: String {
        String(
            localized: "proposals.fit.ok.help",
            defaultValue: "The file hasn't changed in a way that clashes with this change, so Plumb can apply it exactly as the agent wrote it.",
            table: table, bundle: .module
        )
    }

    static var outOfDate: String { String(localized: "proposals.fit.outdated", defaultValue: "Out of date", table: table, bundle: .module) }

    static var outOfDateHelp: String {
        String(
            localized: "proposals.fit.outdated.help",
            defaultValue: "The file changed after the agent wrote this, in a place the change touches, so Plumb could not merge the two. You can copy it, reject it or set it aside; ask the agent to send it again.",
            table: table, bundle: .module
        )
    }

    /// The next step under an out-of-date proposal.
    static var outOfDateNext: String {
        String(
            localized: "proposals.fit.outdated.next",
            defaultValue: "Next: ask the agent to send it again, or copy the patch and apply it yourself.",
            table: table, bundle: .module
        )
    }

    static var alreadyThere: String {
        String(localized: "proposals.fit.observed", defaultValue: "Already in the file", table: table, bundle: .module)
    }

    static var expired: String { String(localized: "proposals.fit.expired", defaultValue: "Expired", table: table, bundle: .module) }

    static func setAside(_ date: String) -> String {
        String(localized: "proposals.status.deferred", defaultValue: "Set aside \(date)", table: table, bundle: .module)
    }

    // MARK: Sections of the card

    static var whatChanges: String { String(localized: "proposals.card.diff", defaultValue: "What would change", table: table, bundle: .module) }
    static var whatIsProposed: String { String(localized: "proposals.card.body", defaultValue: "What the agent proposes", table: table, bundle: .module) }
    static var otherFiles: String { String(localized: "proposals.card.related", defaultValue: "Other files it mentions", table: table, bundle: .module) }
    static var warningsHeading: String { String(localized: "proposals.card.warnings", defaultValue: "Worth knowing", table: table, bundle: .module) }
    static var priorHeading: String { String(localized: "proposals.card.prior", defaultValue: "Decided before", table: table, bundle: .module) }

    static var priorHelp: String {
        String(
            localized: "proposals.card.prior.help",
            defaultValue: "Earlier decisions with similar wording that were turned down, put off or replaced. Plumb compares the words only; it doesn't judge whether they're the same idea.",
            table: table, bundle: .module
        )
    }

    static func similarity(_ value: Double) -> String {
        let percent = Int((value * 100).rounded())
        return String(localized: "proposals.card.similarity", defaultValue: "\(percent)% similar wording", table: table, bundle: .module)
    }

    /// The status of an earlier decision in plain words.
    static func priorStatus(_ raw: String) -> String {
        switch raw {
        case "rejected": String(localized: "proposals.prior.rejected", defaultValue: "turned down", table: table, bundle: .module)
        case "deferred": String(localized: "proposals.prior.deferred", defaultValue: "put off", table: table, bundle: .module)
        case "superseded": String(localized: "proposals.prior.superseded", defaultValue: "replaced", table: table, bundle: .module)
        case "reverted": String(localized: "proposals.prior.reverted", defaultValue: "undone", table: table, bundle: .module)
        case "abandoned": String(localized: "proposals.prior.abandoned", defaultValue: "dropped", table: table, bundle: .module)
        default: raw.replacingOccurrences(of: "_", with: " ")
        }
    }

    static func priorLine(title: String, status: String) -> String {
        String(localized: "proposals.card.prior.line", defaultValue: "\(title) (\(status))", table: table, bundle: .module)
    }

    static var refutedHeading: String {
        String(localized: "proposals.card.refuted", defaultValue: "Someone said this isn't true", table: table, bundle: .module)
    }

    static var refutedHelp: String {
        String(
            localized: "proposals.card.refuted.help",
            defaultValue: "A person on this repository marked a statement like this as wrong. Check the agent has new evidence before you accept it.",
            table: table, bundle: .module
        )
    }

    static func refutedReason(_ reason: String) -> String {
        String(localized: "proposals.card.refuted.reason", defaultValue: "Why: \(reason)", table: table, bundle: .module)
    }

    static func diffTruncated(_ shown: Int) -> String {
        String(
            localized: "proposals.card.diff.truncated",
            defaultValue: "Showing the first \(shown) lines. Copy Patch copies all of it.",
            table: table, bundle: .module
        )
    }

    static func diffAdded(_ line: String) -> String {
        String(localized: "proposals.diff.added", defaultValue: "Added: \(line)", table: table, bundle: .module)
    }

    static func diffRemoved(_ line: String) -> String {
        String(localized: "proposals.diff.removed", defaultValue: "Removed: \(line)", table: table, bundle: .module)
    }

    static func diffUnchanged(_ line: String) -> String {
        String(localized: "proposals.diff.unchanged", defaultValue: "Unchanged: \(line)", table: table, bundle: .module)
    }

    static var diffBlank: String { String(localized: "proposals.diff.blank", defaultValue: "blank line", table: table, bundle: .module) }

    static var diffNone: String {
        String(localized: "proposals.diff.none", defaultValue: "The agent sent no change for this file.", table: table, bundle: .module)
    }

    static var detailFailed: String {
        String(localized: "proposals.detail.failed", defaultValue: "Plumb couldn't load this proposal.", table: table, bundle: .module)
    }

    // MARK: Actions

    static var apply: String { String(localized: "proposals.action.apply", defaultValue: "Apply Change", table: table, bundle: .module) }

    static func applyHelp(_ path: String) -> String {
        String(
            localized: "proposals.action.apply.help",
            defaultValue: "Writes this change into \(path) in the copy you're working in (⌘↩). Plumb doesn't stage or commit it, so you can review it in your editor first.",
            table: table, bundle: .module
        )
    }

    static var applyUnavailableHelp: String {
        String(
            localized: "proposals.action.apply.unavailable",
            defaultValue: "This change no longer fits the file, so Plumb won't write it. Copy the patch, or ask the agent to send it again.",
            table: table, bundle: .module
        )
    }

    static var copyPatch: String { String(localized: "proposals.action.copy", defaultValue: "Copy Patch", table: table, bundle: .module) }

    static var copyPatchHelp: String {
        String(
            localized: "proposals.action.copy.help",
            defaultValue: "Copies the change as a patch (⇧⌘C) to paste into your editor or apply with Git. Nothing is written.",
            table: table, bundle: .module
        )
    }

    static var accept: String { String(localized: "proposals.action.accept", defaultValue: "Accept", table: table, bundle: .module) }

    static func acceptHelp(_ kind: ProposalKind) -> String {
        switch kind {
        case .supersede:
            String(
                localized: "proposals.action.accept.supersede.help",
                defaultValue: "Records your judgment that the newer document replaces the older one (⌘↩). No file is changed.",
                table: table, bundle: .module
            )
        case .sessionReport:
            String(
                localized: "proposals.action.accept.session.help",
                defaultValue: "Marks the agent's report as read and fine (⌘↩). No file is changed.",
                table: table, bundle: .module
            )
        default:
            String(
                localized: "proposals.action.accept.help",
                defaultValue: "Records this as accepted, by you (⌘↩). No file is changed; write it into a document when you're ready.",
                table: table, bundle: .module
            )
        }
    }

    static var reject: String { String(localized: "proposals.action.reject", defaultValue: "Reject…", table: table, bundle: .module) }

    static var rejectHelp: String {
        String(
            localized: "proposals.action.reject.help",
            defaultValue: "Turns this down with a short reason (⌘⌫). Nothing is written to your files.",
            table: table, bundle: .module
        )
    }

    static var later: String { String(localized: "proposals.action.defer", defaultValue: "Decide Later", table: table, bundle: .module) }

    static var laterHelp: String {
        String(
            localized: "proposals.action.defer.help",
            defaultValue: "Sets this aside without deciding (⇧⌘L). It stays under Set Aside until you come back to it.",
            table: table, bundle: .module
        )
    }

    static var working: String { String(localized: "proposals.working", defaultValue: "Working…", table: table, bundle: .module) }

    // MARK: Reject sheet

    static var rejectTitle: String {
        String(localized: "proposals.reject.title", defaultValue: "Reject This Proposal?", table: table, bundle: .module)
    }

    static var rejectPrompt: String {
        String(localized: "proposals.reject.prompt", defaultValue: "Why? One line is enough.", table: table, bundle: .module)
    }

    static var rejectFootnote: String {
        String(
            localized: "proposals.reject.footnote",
            defaultValue: "Agents will see this the next time they propose something similar. Nothing is written to your files.",
            table: table, bundle: .module
        )
    }

    static var rejectConfirm: String { String(localized: "proposals.reject.confirm", defaultValue: "Reject", table: table, bundle: .module) }
    static var cancel: String { String(localized: "proposals.cancel", defaultValue: "Cancel", table: table, bundle: .module) }

    // MARK: Outcomes

    static func applied(_ path: String) -> String {
        String(
            localized: "proposals.outcome.applied",
            defaultValue: "Applied to \(path). Nothing was staged or committed.",
            table: table, bundle: .module
        )
    }

    /// Apply on a file that had moved on: Plumb merged the change with the newer file.
    static var merged: String {
        String(
            localized: "proposals.outcome.merged",
            defaultValue: "The file changed since. Plumb merged your proposal with those changes. Undo puts it back.",
            table: table, bundle: .module
        )
    }

    /// Apply on a file that had moved on in the same place: nothing was written.
    static var notMerged: String {
        String(
            localized: "proposals.outcome.notmerged",
            defaultValue: "The file changed in the same place, so Plumb didn't write anything. Ask the agent to send it again, or copy the patch.",
            table: table, bundle: .module
        )
    }

    static var accepted: String { String(localized: "proposals.outcome.accepted", defaultValue: "Accepted.", table: table, bundle: .module) }
    static var rejected: String { String(localized: "proposals.outcome.rejected", defaultValue: "Rejected. Agents will see your reason the next time they propose something similar.", table: table, bundle: .module) }
    static var deferred: String { String(localized: "proposals.outcome.deferred", defaultValue: "Set aside for later.", table: table, bundle: .module) }
    static var copied: String { String(localized: "proposals.outcome.copied", defaultValue: "Patch copied.", table: table, bundle: .module) }

    static var undo: String { String(localized: "proposals.undo", defaultValue: "Undo", table: table, bundle: .module) }
    static var undoHelp: String {
        String(
            localized: "proposals.undo.help",
            defaultValue: "Put the file back as it was before this change. Nothing else is touched.",
            table: table, bundle: .module
        )
    }
    static var undoMenu: String { String(localized: "proposals.undo.menu", defaultValue: "Undo Apply Change", table: table, bundle: .module) }
    static var undone: String {
        String(localized: "proposals.outcome.undone", defaultValue: "Undone. The file is back as it was.", table: table, bundle: .module)
    }
    static var undoConflict: String {
        String(
            localized: "proposals.outcome.undoConflict",
            defaultValue: "The file has changed since this was applied, so it was left as it is. Nothing was lost.",
            table: table, bundle: .module
        )
    }

    static var changedMeanwhile: String {
        String(
            localized: "proposals.outcome.changed",
            defaultValue: "Nothing was written: this proposal changed since you opened it.",
            table: table, bundle: .module
        )
    }
}

extension ProposalText {
    /// The menu that holds the review actions (Mail keeps its message actions in one menu the same way).
    static var menuTitle: String {
        String(localized: "proposals.menu.title", defaultValue: "Proposal", table: table, bundle: .module)
    }

    static var menuHelpUnavailable: String {
        String(
            localized: "proposals.menu.unavailable",
            defaultValue: "Open a proposal from Today to use this. Agents suggest changes; nothing is written until you choose.",
            table: table, bundle: .module
        )
    }
}
