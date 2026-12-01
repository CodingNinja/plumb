import Foundation
import PlumbClient

/// Settling several decisions at once, and the keys that settle one (the review's triage).
extension ProposalReviewModel {
    enum BulkAction { case acceptPicks, reject(reason: String), later }

    /// The selected proposal, when it is a decision a person can still accept.
    private var acceptable: Proposal? {
        guard let proposal = selected, proposal.kind != .change, proposal.canAccept, working == nil, !isBulkWorking else { return nil }
        return proposal
    }

    /// Key 1–9: picks that option of the selected decision.
    func pickOption(number: Int) async {
        guard let proposal = acceptable, let options = proposal.options, number >= 1, number <= options.count else { return }
        await accept(optionID: options[number - 1].id, ownWords: nil)
    }

    /// Key A: accepts the agent's pick; a decision with several options and no pick waits for a choice.
    func acceptPick() async {
        guard let proposal = acceptable else { return }
        if let pick = proposal.recommendedOption {
            await accept(optionID: pick.id, ownWords: nil)
        } else if !proposal.hasChoices {
            await accept()
        }
    }

    /// Moves the selection by `step` rows through the waiting list (J and K).
    func moveSelection(by step: Int) {
        let list = waiting
        guard !list.isEmpty else { return }
        let index = selectedID.flatMap { id in list.firstIndex { $0.proposalID == id } } ?? (step > 0 ? -1 : list.count)
        selectedID = list[min(max(index + step, 0), list.count - 1)].proposalID
    }

    /// Whether Accept, Reject or Decide Later would do anything to this selection.
    func canBulk(_ ids: Set<String>) -> Bool { !isBulkWorking && working == nil && !ids.isEmpty }

    /// Settles every selected proposal in turn and says what happened in one sentence. Changes to files and decisions
    /// with a choice but no pick are left for the person. Stops at the first failure and reports it.
    func settle(_ ids: Set<String>, _ action: BulkAction) async {
        guard let backend, canBulk(ids) else { return }
        isBulkWorking = true
        outcome = nil
        defer { isBulkWorking = false }
        let targets = proposals.filter { ids.contains($0.proposalID) }
        var done = 0
        var skipped = 0
        do {
            for proposal in targets {
                let meta = writeMeta.newWrite(repoID: repoID)
                switch action {
                case .acceptPicks:
                    guard proposal.kind != .change, proposal.canAccept else { skipped += 1; continue }
                    let pick = proposal.recommendedOption?.id
                    if pick == nil, proposal.hasChoices { skipped += 1; continue }
                    _ = try await backend.proposalsAccept(
                        ProposalsAcceptParams(repoID: repoID, proposalID: proposal.proposalID, optionID: pick, meta: meta)
                    )
                case let .reject(reason):
                    _ = try await backend.proposalsReject(
                        ProposalsRejectParams(repoID: repoID, proposalID: proposal.proposalID, reason: reason, meta: meta)
                    )
                case .later:
                    guard proposal.status != .deferred else { skipped += 1; continue }
                    _ = try await backend.proposalsDefer(ProposalsDeferParams(repoID: repoID, proposalID: proposal.proposalID, meta: meta))
                }
                done += 1
            }
        } catch is CancellationError {
            return
        } catch {
            let shell = error as? ShellError ?? .connectionLost
            outcome = Outcome(text: String(localized: shell.copy), isFailure: true, canRetry: false)
            await load()
            return
        }
        await load()
        var sentence: String
        switch action {
        case .acceptPicks: sentence = DecisionText.accepted(done)
        case .reject: sentence = DecisionText.rejected(done)
        case .later: sentence = DecisionText.setAside(done)
        }
        if skipped > 0 { sentence += " " + DecisionText.skipped(skipped) }
        outcome = Outcome(text: sentence, isFailure: false, canRetry: false)
        selectedID = waiting.first?.proposalID
    }
}
