import AppKit
import Foundation
import Observation
import PlumbClient

/// The review queue of one repository (APP_DESIGN 4.5.20, 12.6): what agents proposed and a person has not decided,
/// with Apply Change, Copy Patch, Accept, Reject (reason required) and Decide Later.
///
/// Agents only ever queue; every write here is a person's. The list holds proposals waiting for a decision (pending
/// and out of date, which the daemon works out when it reads) and those set aside. A decided proposal leaves the list
/// and the selection moves to the next one, as Mail does after a message is filed. Each write makes its idempotency
/// key once per intent and reuses it only for Try Again of that same intent (AM1 5.4).
@MainActor
@Observable
public final class ProposalReviewModel {
    public enum Phase: Equatable, Sendable {
        case idle
        case loading
        case ready
        /// The connected service has no review ops (an older plumbd, or a backend without them).
        case unavailable
        case failed(ShellError)
    }

    public enum Action: String, Equatable, Sendable {
        case apply, accept, reject, deferral
    }

    /// The sentence after an action, with Try Again when the same request may still succeed.
    public struct Outcome: Equatable, Sendable {
        public var text: String
        public var isFailure: Bool
        public var canRetry: Bool
        /// Apply just wrote a file and Undo can put it back (the row shows "Undo").
        public var canUndo = false
    }

    /// The Reject sheet's draft.
    public struct RejectDraft: Equatable, Sendable, Identifiable {
        public var proposalID: String
        public var title: String
        public var reason = ""
        public var id: String { proposalID }
        public var trimmedReason: String { reason.trimmingCharacters(in: .whitespacesAndNewlines) }
    }

    /// The statuses the queue shows.
    static let shownStatuses: [ProposalStatus] = [.pending, .outdated, .deferred]
    /// Statuses that still wait for a person (they count in Today's row).
    static let waitingStatuses: Set<ProposalStatus> = [.pending, .outdated]
    /// Most proposals the queue holds (agents may send at most 200 a day per repository).
    static let maxShown = 500
    static let pageLimit: Int64 = 100

    public let repoID: String
    @ObservationIgnored let backend: (any ProposalReviewBackend)?
    @ObservationIgnored let writeMeta: WriteMetaFactory
    @ObservationIgnored private let copy: @MainActor (String) -> Void

    public private(set) var phase: Phase = .idle
    /// Newest first, as the daemon sends them.
    public internal(set) var proposals: [Proposal] = []
    /// `proposals.get` answers (with the patch), per proposal.
    public private(set) var details: [String: Proposal] = [:]
    public private(set) var detailErrors: [String: ShellError] = [:]
    /// The view loads the selected proposal's detail with `loadDetail` (`.task(id:)`).
    public var selectedID: String?
    public private(set) var working: (id: String, action: Action)?
    public internal(set) var outcome: Outcome?
    /// Several decisions are being settled at once (Decide Later, Accept or Reject on a selection).
    public internal(set) var isBulkWorking = false
    public var rejectDraft: RejectDraft?
    /// The last change Apply wrote, while Undo can still put the file back.
    public private(set) var lastApplied: (id: String, path: String)?
    /// The review sheet over Today is open.
    public var isReviewOpen = false
    @ObservationIgnored private var failedWrite: (action: Action, id: String, meta: WriteMeta, reason: String?, optionID: String?)?

    /// `backend` is the window's backend; one without the review ops shows the unavailable state.
    public init(
        repoID: String,
        backend: any ShellBackend,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        copy: @escaping @MainActor (String) -> Void = ProposalReviewModel.copyToPasteboard
    ) {
        self.repoID = repoID
        self.backend = backend as? any ProposalReviewBackend
        self.writeMeta = writeMeta
        self.copy = copy
    }

    /// For tests and previews: a review backend directly.
    public init(
        repoID: String,
        reviewBackend: (any ProposalReviewBackend)?,
        writeMeta: WriteMetaFactory = WriteMetaFactory(),
        copy: @escaping @MainActor (String) -> Void = { _ in }
    ) {
        self.repoID = repoID
        backend = reviewBackend
        self.writeMeta = writeMeta
        self.copy = copy
    }

    public static func copyToPasteboard(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }

    // MARK: Derived

    /// Waiting for a decision (pending or out of date), newest first.
    public var waiting: [Proposal] { proposals.filter { Self.waitingStatuses.contains($0.status) } }
    public var setAside: [Proposal] { proposals.filter { $0.status == .deferred } }
    /// The count Today's row shows; 0 hides the row.
    public var waitingCount: Int { phase == .ready ? waiting.count : 0 }

    /// The selected proposal, with its patch once `proposals.get` answered.
    public var selected: Proposal? {
        guard let selectedID else { return nil }
        return details[selectedID] ?? proposals.first { $0.proposalID == selectedID }
    }

    public func isWorking(_ id: String) -> Bool { working?.id == id }

    // MARK: Loading

    /// Reads the queue (every page up to `maxShown`). Keeps what is shown while it reloads.
    public func load() async {
        guard let backend else {
            phase = .unavailable
            return
        }
        if proposals.isEmpty { phase = .loading }
        do {
            var all: [Proposal] = []
            var cursor: String?
            repeat {
                let page = try await backend.proposalsList(
                    ProposalsListParams(repoID: repoID, statuses: Self.shownStatuses, cursor: cursor, limit: Self.pageLimit)
                )
                all += page.proposals
                cursor = page.nextCursor
            } while cursor != nil && all.count < Self.maxShown
            proposals = all
            let ids = Set(all.map(\.proposalID))
            details = details.filter { ids.contains($0.key) }
            phase = .ready
            if let selectedID, !ids.contains(selectedID) { self.selectedID = waiting.first?.proposalID }
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            phase = error.isMethodNotFound ? .unavailable : .failed(error)
        } catch {
            phase = .failed(ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false))
        }
    }

    /// Opens the review: reloads and selects the newest waiting proposal when nothing is selected.
    public func open() async {
        outcome = nil
        await load()
        if selectedID == nil { selectedID = waiting.first?.proposalID ?? setAside.first?.proposalID }
    }

    /// Reads one proposal with its patch; `force` reads it again when it is already loaded.
    public func loadDetail(_ id: String, force: Bool = false) async {
        guard let backend, force || details[id] == nil else { return }
        do {
            let answer = try await backend.proposalsGet(ProposalsGetParams(repoID: repoID, proposalID: id))
            details[id] = answer.proposal
            detailErrors[id] = nil
            replace(answer.proposal)
        } catch is CancellationError {
            return
        } catch {
            detailErrors[id] = error as? ShellError ?? .connectionLost
        }
    }

    // MARK: Actions

    public func copyPatch() {
        guard let proposal = selected, let patch = details[proposal.proposalID]?.patch, !patch.isEmpty else { return }
        copy(patch)
        outcome = Outcome(text: ProposalText.copied, isFailure: false, canRetry: false)
    }

    public func apply() async {
        guard let proposal = selected, proposal.canApply else { return }
        await write(.apply, id: proposal.proposalID, meta: writeMeta.newWrite(repoID: repoID), reason: nil)
    }

    public func accept() async {
        guard let proposal = selected, proposal.canAccept else { return }
        await write(.accept, id: proposal.proposalID, meta: writeMeta.newWrite(repoID: repoID), reason: nil)
    }

    /// Accepts the selected decision with the option the person picked, or in their own words (one of the two).
    func accept(optionID: String?, ownWords: String?) async {
        guard let proposal = selected, proposal.canAccept else { return }
        await write(.accept, id: proposal.proposalID, meta: writeMeta.newWrite(repoID: repoID), reason: ownWords, optionID: optionID)
    }

    public func decideLater() async {
        guard let proposal = selected, proposal.status != .deferred else { return }
        await write(.deferral, id: proposal.proposalID, meta: writeMeta.newWrite(repoID: repoID), reason: nil)
    }

    /// Opens the Reject sheet for the selected proposal.
    public func beginReject() {
        guard let proposal = selected else { return }
        rejectDraft = RejectDraft(proposalID: proposal.proposalID, title: proposal.title)
    }

    /// Sends the reject with the draft's reason; an empty reason sends nothing (the sheet's button is disabled).
    public func confirmReject() async {
        guard let draft = rejectDraft, !draft.trimmedReason.isEmpty else { return }
        rejectDraft = nil
        await write(.reject, id: draft.proposalID, meta: writeMeta.newWrite(repoID: repoID), reason: draft.trimmedReason)
    }

    /// Sends the last failed write again with the same idempotency key.
    public func retry() async {
        guard let failed = failedWrite else { return }
        await write(failed.action, id: failed.id, meta: failed.meta, reason: failed.reason, optionID: failed.optionID)
    }

    public func dismissOutcome() { outcome = nil }

    // MARK: Undo and live updates

    /// Undo is offered after Apply wrote a file, until the file changes or another change is applied.
    public var canUndoLast: Bool { lastApplied != nil && working == nil && backend != nil }

    /// Puts the file back as it was before the last Apply; the proposal returns to the waiting list.
    public func undoLast() async {
        guard let backend, let applied = lastApplied, working == nil else { return }
        let meta = writeMeta.newWrite(repoID: repoID)
        working = (applied.id, .apply)
        outcome = nil
        defer { working = nil }
        do {
            _ = try await backend.proposalsUndo(ProposalsUndoParams(repoID: repoID, proposalID: applied.id, meta: meta))
            lastApplied = nil
            await load()
            selectedID = applied.id
            await loadDetail(applied.id, force: true)
            outcome = Outcome(text: ProposalText.undone, isFailure: false, canRetry: false)
        } catch is CancellationError {
            return
        } catch {
            let shell = error as? ShellError ?? .connectionLost
            if shell.plumbCode == .conflict {
                // The file changed since Apply: Undo would lose that work, so it is no longer offered.
                lastApplied = nil
                let note = shell.details["note"] ?? shell.details["message"] ?? ""
                outcome = Outcome(text: note.isEmpty ? ProposalText.undoConflict : note, isFailure: true, canRetry: false)
            } else {
                outcome = Outcome(text: String(localized: shell.copy), isFailure: true, canRetry: false, canUndo: true)
            }
        }
    }

    /// Follows the `proposals` topic: the queue reloads by itself while the person looks at it.
    public func watch() async {
        guard let backend else { return }
        do {
            for try await _ in backend.proposalQueueChanges(repoID: repoID) {
                guard working == nil, rejectDraft == nil else { continue }
                await load()
                if let selectedID, proposals.contains(where: { $0.proposalID == selectedID }) {
                    await loadDetail(selectedID, force: true)
                }
            }
        } catch {
            // Without the topic the queue still reloads when it is opened.
        }
    }

    private func write(_ action: Action, id: String, meta: WriteMeta, reason: String?, optionID: String? = nil) async {
        guard let backend, working == nil else { return }
        working = (id, action)
        outcome = nil
        defer { working = nil }
        do {
            let result: ProposalReviewResult
            switch action {
            case .apply:
                result = try await backend.proposalsApply(ProposalsApplyParams(repoID: repoID, proposalID: id, meta: meta))
            case .accept:
                result = try await backend.proposalsAccept(ProposalsAcceptParams(repoID: repoID, proposalID: id, optionID: optionID, ownWords: reason, meta: meta))
            case .reject:
                result = try await backend.proposalsReject(ProposalsRejectParams(repoID: repoID, proposalID: id, reason: reason ?? "", meta: meta))
            case .deferral:
                result = try await backend.proposalsDefer(ProposalsDeferParams(repoID: repoID, proposalID: id, meta: meta))
            }
            failedWrite = nil
            finished(action, result)
        } catch is CancellationError {
            return
        } catch {
            let shell = error as? ShellError ?? .connectionLost
            if shell.plumbCode == .conflict {
                // Someone else decided, the file moved on, or it expired: show the proposal as it is now.
                failedWrite = nil
                let note = shell.details["note"] ?? shell.details["message"] ?? ""
                let base = note.isEmpty ? ProposalText.changedMeanwhile : note
                let text = note.hasPrefix("Outdated") ? "\(base) \(ProposalText.outOfDateNext)" : base
                outcome = Outcome(text: text, isFailure: true, canRetry: false)
                await load()
                if proposals.contains(where: { $0.proposalID == id }) { await loadDetail(id, force: true) }
            } else {
                failedWrite = shell.retryable ? (action, id, meta, reason, optionID) : nil
                outcome = Outcome(text: String(localized: shell.copy), isFailure: true, canRetry: shell.retryable)
            }
        }
    }

    private func finished(_ action: Action, _ result: ProposalReviewResult) {
        let id = result.proposal.proposalID
        switch action {
        case .apply:
            let path = result.proposal.path ?? ""
            // The service says how the change met a file that had moved on; say it plainly, in place.
            let wrote = result.merge?.outcome != .outdated
            let text: String
            switch result.merge?.outcome {
            case .merged?: text = ProposalText.merged
            case .outdated?: text = ProposalText.notMerged
            default: text = ProposalText.applied(path)
            }
            outcome = Outcome(text: text, isFailure: !wrote, canRetry: false, canUndo: wrote)
            lastApplied = wrote ? (id, result.appliedPath ?? path) : nil
        case .accept: outcome = Outcome(text: ProposalText.accepted, isFailure: false, canRetry: false)
        case .reject: outcome = Outcome(text: ProposalText.rejected, isFailure: false, canRetry: false)
        case .deferral: outcome = Outcome(text: ProposalText.deferred, isFailure: false, canRetry: false)
        }
        if Self.shownStatuses.contains(result.proposal.status) {
            // Set aside: it stays, under Set Aside; the selection moves on to the next waiting one.
            replace(result.proposal)
            details[id] = details[id].map { merged($0, result.proposal) } ?? result.proposal
            selectedID = nextSelection(after: id)
            return
        }
        let next = nextSelection(after: id)
        proposals.removeAll { $0.proposalID == id }
        details[id] = nil
        selectedID = next
    }

    /// The waiting proposal below `id`, else the one above, else nil (Mail's order after filing a message).
    private func nextSelection(after id: String) -> String? {
        let list = waiting
        guard let index = list.firstIndex(where: { $0.proposalID == id }) else { return list.first?.proposalID }
        if index + 1 < list.count { return list[index + 1].proposalID }
        return index > 0 ? list[index - 1].proposalID : nil
    }

    private func replace(_ proposal: Proposal) {
        guard let index = proposals.firstIndex(where: { $0.proposalID == proposal.proposalID }) else { return }
        var updated = proposal
        updated.patch = nil
        proposals[index] = updated
    }

    /// A review result carries no patch: keep the one `proposals.get` sent.
    private func merged(_ old: Proposal, _ new: Proposal) -> Proposal {
        var merged = new
        if merged.patch == nil { merged.patch = old.patch }
        return merged
    }
}
