import SwiftUI

/// What the Proposal menu can do to the proposal under review (APP_DESIGN 4.5.20). The review sheet publishes it as a
/// focused value while it is open; with no sheet open the items are dimmed, as Mail dims Message items with no message.
@MainActor
public protocol ProposalCommandTarget {
    var canApplyProposal: Bool { get }
    var canAcceptProposal: Bool { get }
    var canRejectProposal: Bool { get }
    var canDecideProposalLater: Bool { get }
    var canUndoProposalApply: Bool { get }
    func applyProposal()
    func acceptProposal()
    func beginRejectProposal()
    func decideProposalLater()
    func undoProposalApply()
}

public struct ProposalCommandTargetKey: FocusedValueKey {
    public typealias Value = any ProposalCommandTarget
}

public extension FocusedValues {
    /// The proposal under review (published by the review sheet).
    var proposalCommandTarget: (any ProposalCommandTarget)? {
        get { self[ProposalCommandTargetKey.self] }
        set { self[ProposalCommandTargetKey.self] = newValue }
    }
}

extension ProposalReviewModel: ProposalCommandTarget {
    private var isOpenForReview: Bool {
        guard rejectDraft == nil, working == nil, let selected else { return false }
        return [.pending, .outdated, .deferred].contains(selected.status)
    }

    public var canApplyProposal: Bool { isOpenForReview && selected?.kind == .change && selected?.canApply == true }
    public var canAcceptProposal: Bool { isOpenForReview && selected?.kind != .change && selected?.canAccept == true }
    public var canRejectProposal: Bool { isOpenForReview }
    public var canDecideProposalLater: Bool { isOpenForReview && selected?.status != .deferred }
    public func applyProposal() { Task { await apply() } }
    public func acceptProposal() { Task { await accept() } }
    public func beginRejectProposal() { beginReject() }
    public func decideProposalLater() { Task { await decideLater() } }
    public var canUndoProposalApply: Bool { canUndoLast && rejectDraft == nil }
    public func undoProposalApply() { Task { await undoLast() } }
}

/// The Proposal menu: Apply Change, Accept, Reject…, Decide Later, with the keys the sheet's own buttons use (⌘↩,
/// ⌘↩, ⌘⌫, ⇧⌘L; Apply and Accept never show together, so they share a key). Copy Patch keeps only its button: its
/// ⇧⌘C is Edit > Copy for an AI Assistant on the menu bar.
public struct ProposalMenuItems: Commands {
    @FocusedValue(\.proposalCommandTarget) private var target

    public init() {}

    public var body: some Commands {
        // Edit > Undo Apply Change, below the system Undo and Redo (text fields keep their own ⌘Z).
        CommandGroup(after: .undoRedo) {
            Button(ProposalText.undoMenu) { target?.undoProposalApply() }
                .disabled(!(target?.canUndoProposalApply ?? false))
                .help(target == nil ? ProposalText.menuHelpUnavailable : ProposalText.undoHelp)
        }
        CommandMenu(CommandText.menuTitle(.proposal)) {
            let target = target
            let hint = target == nil ? ProposalText.menuHelpUnavailable : ""
            if let apply = ShellCommandRegistry.entry("proposal.apply") {
                button(apply, hint) { target?.applyProposal() }
                    .disabled(!(target?.canApplyProposal ?? false))
                button(apply, hint, alternate: true) { target?.acceptProposal() }
                    .disabled(!(target?.canAcceptProposal ?? false))
            }
            Divider()
            if let reject = ShellCommandRegistry.entry("proposal.reject") {
                button(reject, hint) { target?.beginRejectProposal() }
                    .disabled(!(target?.canRejectProposal ?? false))
            }
            if let later = ShellCommandRegistry.entry("proposal.later") {
                button(later, hint) { target?.decideProposalLater() }
                    .disabled(!(target?.canDecideProposalLater ?? false))
            }
            Divider()
            Button(ProposalText.undoMenu) { target?.undoProposalApply() }
                .disabled(!(target?.canUndoProposalApply ?? false))
                .help(target == nil ? ProposalText.menuHelpUnavailable : ProposalText.undoHelp)
        }
    }

    /// One item of the menu, titled and keyed from its registry entry.
    @ViewBuilder
    private func button(_ entry: CommandEntry, _ hint: String, alternate: Bool = false, action: @escaping () -> Void) -> some View {
        let item = Button(CommandText.title(entry, alternate: alternate), action: action).help(hint)
        if let chord = entry.chord {
            item.keyboardShortcut(chord.keyboardShortcut)
        } else {
            item
        }
    }
}
