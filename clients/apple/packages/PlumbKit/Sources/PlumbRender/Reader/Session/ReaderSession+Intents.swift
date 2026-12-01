import Foundation
import PlumbClient

/// Where an intent stands (verify, record as refuted, a finding action, undo).
public enum ReaderIntentPhase: Equatable, Sendable {
    case idle
    case running
    /// The request failed; the sentence is `error.message`. The same intent can be tried again (it keeps its
    /// idempotency key when the outcome was unknown).
    case failed(ReaderError)
}

/// A judgment this session made and may undo while plumbd's undo window is open.
public struct ReaderJudgment: Equatable, Sendable {
    public enum Kind: Sendable {
        case verification
        case refutation
        case finding

        /// The suffix of the catalog key naming the Edit menu's Undo step ("Undo Verify").
        var catalogName: String {
            switch self {
            case .verification: "verification"
            case .refutation: "refutation"
            case .finding: "finding"
            }
        }
    }

    public var id: String
    public var kind: Kind
    public var undoUntil: Date?
    /// The doc, claim or findings the judgment is about.
    public var targetIDs: [String]
}

/// One idempotency key per intent (AM1 5.4): the same intent tried again after an unknown outcome (a dropped
/// connection, a timeout) sends the same key, so plumbd applies it once. A new intent, or the same one after it
/// succeeded or was refused, gets a new key.
struct IntentKeys {
    private let make: @Sendable () -> String
    private var open: [String: String] = [:]

    init(make: @escaping @Sendable () -> String) {
        self.make = make
    }

    mutating func key(for intent: String) -> String {
        if let existing = open[intent] {
            return existing
        }
        let key = make()
        open[intent] = key
        return key
    }

    /// The intent ended with an answer: forget its key unless the outcome is unknown (then a retry reuses it).
    mutating func finish(_ intent: String, error: ReaderError?) {
        if let error, Self.outcomeUnknown(error) {
            return
        }
        open[intent] = nil
    }

    mutating func removeAll() {
        open = [:]
    }

    private static func outcomeUnknown(_ error: ReaderError) -> Bool {
        error.retryable || [.connectionLost, .deadlineExceeded, .unavailable, .cancelled, .rateLimited].contains(error.kind)
    }
}

/// The Verify sheet's content: what documents.verification proposes and what the user has checked.
public struct VerifyDraft: Equatable, Sendable {
    /// The commit the Verify will be recorded against.
    public var headCommit: String
    public var branch: String?
    public var dependencies: [VerifyDependency]
    public var warnings: [VerifyWarning]
    /// Dependency ids checked (the daemon's default_checked ones to start with).
    public var selected: Set<String>
    public var note = ""

    init(_ proposal: VerifyProposal) {
        headCommit = proposal.headCommit
        branch = proposal.branch
        dependencies = proposal.dependencies
        warnings = proposal.warnings
        selected = Set(proposal.dependencies.filter(\.defaultChecked).map(\.dependencyID))
    }

    public mutating func toggle(_ dependencyID: String) {
        if selected.contains(dependencyID) {
            selected.remove(dependencyID)
        } else if dependencies.contains(where: { $0.dependencyID == dependencyID }) {
            selected.insert(dependencyID)
        }
    }

    /// The checked ids in the order the sheet lists them.
    public var selectedIDs: [String] {
        dependencies.map(\.dependencyID).filter { selected.contains($0) }
    }
}

/// The Record as refuted sheet: subject, predicate and object pre-filled from the claim, a required reason and an
/// optional correct statement (APP_DESIGN 4.5.9, 10.19).
public struct RefuteDraft: Equatable, Sendable {
    public var claimID: String
    public var repoID: String
    public var subject: String
    public var predicate: String
    public var object: String
    public var reason = ""
    public var correctStatement = ""

    /// A reason is required; a blank one cannot be sent.
    public var canRecord: Bool {
        !reason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }
}

/// The three answers a claim or finding popover offers, with the finding states they set (the catalogue's
/// ClaimActionMapping: Still true, It's wrong now, Describes v1).
public enum ReaderFindingAction: String, CaseIterable, Sendable, Hashable {
    case stillTrue = "still_true"
    case wrongNow = "wrong_now"
    case describesPast = "describes_past"

    public var judgment: FindingJudgment {
        switch self {
        case .stillTrue: .verifiedCorrect
        case .wrongNow: .confirmed
        case .describesPast: .historical
        }
    }

    init?(_ action: ClaimAction) {
        self.init(rawValue: action.rawValue)
    }

    public var localizedTitle: String { ReaderCatalog.required("action.\(rawValue)") }
}

/// The seal in the header: "Verified 13 Nov · a83f21d · by you".
public struct ReaderSeal: Equatable, Sendable {
    public var commit: String
    public var date: Date
    public var byYou: Bool
    public var byName: String

    public var shortCommit: String { String(commit.prefix(7)) }

    public var text: String {
        let day = date.formatted(.dateTime.day().month(.abbreviated))
        let by = byYou ? ReaderCatalog.required("seal.byYou") : String(format: ReaderCatalog.required("seal.byName"), byName)
        return String(format: ReaderCatalog.required("seal.format"), day, shortCommit, by)
    }
}

public extension ReaderSession {
    /// The seal now: the verification stamp the daemon last sent, or the one this session just made.
    var seal: ReaderSeal? {
        guard let stamp = detail?.clocks.validity.verified ?? detail?.provenance.verified else { return nil }
        return ReaderSeal(commit: stamp.commit, date: stamp.verifiedAt, byYou: stamp.by.isYou ?? false, byName: stamp.by.name)
    }

    /// An undo is possible: a judgment was made and plumbd's `undo_until` has not passed.
    var canUndoLastJudgment: Bool {
        guard let judgment = lastJudgment else { return false }
        return judgment.undoUntil.map { $0 > clock.now } ?? true
    }

    // MARK: Verify

    /// The Verify sheet's content from documents.verification: the head commit, every dependency (file, symbol or
    /// literal, with tier and hash), the default-checked ones selected, and the warnings. It also fills the Lock tab.
    func verifyDraft() async throws -> VerifyDraft {
        let panels = try openPanels()
        guard let info = await panels.loadVerification(force: true) else {
            throw panels.verificationError ?? ReaderError(kind: .unknown)
        }
        return VerifyDraft(info.proposal)
    }

    /// Verify (human only, documents.verify): locks the chosen dependencies at `commit` (the head the sheet showed),
    /// stamps the seal, resets the pins and moves the freshness baseline to the commit. A retry of the same Verify
    /// after an unknown outcome sends the same idempotency key.
    @discardableResult
    func verify(dependencyIDs: [String], note: String? = nil, against commit: String? = nil) async throws -> VerifyResult {
        let panels = try openPanels()
        let target = try openTarget()
        var head = commit ?? panels.verification?.proposal.headCommit
        if head == nil {
            head = await panels.loadVerification()?.proposal.headCommit
        }
        guard let head else {
            throw panels.verificationError ?? ReaderError(kind: .unknown)
        }
        let trimmed = note?.trimmingCharacters(in: .whitespacesAndNewlines)
        let note = (trimmed?.isEmpty ?? true) ? nil : trimmed
        let intent = ["verify", target.docUID, head, dependencyIDs.sorted().joined(separator: ","), note ?? ""].joined(separator: "|")
        let result: VerifyResult
        do {
            result = try await perform(intent) { key in
                try await backend.documentsVerify(DocumentsVerifyParams(
                    docUID: target.docUID, commit: head, dependencyIds: dependencyIDs, note: note,
                    meta: WriteMeta(repoID: target.scope.repoID, idempotencyKey: key)
                ))
            }
        } catch let error as ReaderError where error.kind == .conflict {
            // The head moved: the cached proposal names an old commit. The next attempt reads the new head.
            panels.verification = nil
            throw error
        }
        adopt(verification: result)
        await refreshOverlaysNow()
        remember(ReaderJudgment(id: result.judgmentID, kind: .verification, undoUntil: result.undoUntil, targetIDs: [target.docUID]))
        return result
    }

    /// The result of a Verify: validity and seal at once, the lockfile for the Lock tab, the baseline moved.
    private func adopt(verification result: VerifyResult) {
        let stamp = result.validity.verified ?? VerificationStamp(
            commit: result.lockfile.commit,
            verifiedAt: result.lockfile.verifiedAt,
            by: result.lockfile.by
        )
        detail?.clocks.validity = result.validity
        detail?.provenance.verified = stamp
        detail?.tabCounts.lock = Int64(result.lockfile.entries.count)
        if var info = panels?.verification {
            info.lockfile = result.lockfile
            info.validity = result.validity
            panels?.verification = info
        }
        panels?.baselineMoved()
    }

    // MARK: Record as refuted

    /// The sheet's pre-filled draft from claims.get: subject, predicate and object of the claim.
    func refuteDraft(claimID: String) async throws -> RefuteDraft {
        let target = try openTarget()
        let claim = try await loadClaim(claimID)
        let prefill = claim.refutationPrefill
        return RefuteDraft(
            claimID: claimID, repoID: target.scope.repoID, subject: prefill.subject, predicate: prefill.predicate, object: prefill.object
        )
    }

    /// Record as refuted (human only, refutations.record): the reason is required. The claim's state becomes
    /// refuted. A retry after an unknown outcome sends the same idempotency key.
    @discardableResult
    func refute(_ draft: RefuteDraft) async throws -> JudgmentResult {
        guard draft.canRecord else {
            let error = ReaderError(kind: .invalidParams, messageKey: "intent.refute.reasonRequired")
            intentPhase = .failed(error)
            throw error
        }
        let reason = draft.reason.trimmingCharacters(in: .whitespacesAndNewlines)
        let correct = draft.correctStatement.trimmingCharacters(in: .whitespacesAndNewlines)
        let intent = ["refute", draft.claimID, draft.subject, draft.predicate, draft.object, reason, correct].joined(separator: "|")
        let result = try await perform(intent) { key in
            try await backend.refutationsRecord(RefutationsRecordParams(
                repoID: draft.repoID, subject: draft.subject, predicate: draft.predicate, object: draft.object, reason: reason,
                correctStatement: correct.isEmpty ? nil : correct, claimID: draft.claimID,
                meta: WriteMeta(repoID: draft.repoID, idempotencyKey: key)
            ))
        }
        if var claim = panels?.claims[draft.claimID] {
            claim.status = .refuted
            claim.refutation = RefutationInfo(
                reason: reason, correctStatement: correct.isEmpty ? nil : correct,
                by: ActorInfo(kind: .human, name: ReaderCatalog.required("seal.you"), isYou: true), at: clock.now
            )
            panels?.claims[draft.claimID] = claim
        }
        await refreshOverlaysNow()
        remember(ReaderJudgment(id: result.judgmentID, kind: .refutation, undoUntil: result.undoUntil, targetIDs: [draft.claimID]))
        return result
    }

    // MARK: Claims and findings

    /// claims.get for the claim popover (cached; a judgment or refutation updates the cached card).
    func loadClaim(_ claimID: String, force: Bool = false) async throws -> ClaimDetail {
        let panels = try openPanels()
        if !force, let cached = panels.claims[claimID] {
            return cached
        }
        do {
            let claim = try await backend.claimsGet(ClaimsGetParams(claimID: claimID))
            panels.claims[claimID] = claim
            return claim
        } catch {
            throw ReaderError(error)
        }
    }

    /// findings.get for the finding card: description, evidence, derivation, peeks, next states, fix prompt.
    func loadFinding(_ findingID: String, force: Bool = false) async throws -> FindingDetail {
        let panels = try openPanels()
        if !force, let cached = panels.findingDetails[findingID] {
            return cached
        }
        do {
            let finding = try await backend.findingsGet(FindingsGetParams(findingID: findingID))
            panels.findingDetails[findingID] = finding
            return finding
        } catch {
            throw ReaderError(error)
        }
    }

    /// The deterministic fix prompt of a finding (from findings.get, never made up here).
    func fixPrompt(findingID: String) async throws -> String {
        try await loadFinding(findingID).fixPrompt
    }

    /// The actions a finding offers: its `next_states` that have a popover answer.
    func availableActions(for finding: FindingDetail) -> [ReaderFindingAction] {
        ReaderFindingAction.allCases.filter { finding.nextStates.contains($0.judgment) }
    }

    /// Still true / It's wrong now / Describes v1 on a finding (findings.setState, human only). The finding's
    /// evidence hash goes along, so a finding that changed since the card was read answers "Finding changed. Review
    /// again." and the cached card is dropped.
    @discardableResult
    func apply(
        _ action: ReaderFindingAction,
        toFinding findingID: String,
        reason: String? = nil,
        extent: JudgmentExtent = .item
    ) async throws -> JudgmentResult {
        let target = try openTarget()
        let panels = try openPanels()
        let hash = try await loadFinding(findingID).evidenceHash
        let trimmed = reason?.trimmingCharacters(in: .whitespacesAndNewlines)
        let reason = (trimmed?.isEmpty ?? true) ? nil : trimmed
        let intent = ["finding", findingID, action.rawValue, extent.rawValue, hash, reason ?? ""].joined(separator: "|")
        let result: JudgmentResult
        do {
            result = try await perform(intent) { key in
                try await backend.findingsSetState(FindingsSetStateParams(
                    findingIds: [findingID], state: action.judgment, reason: reason, extent: extent,
                    expectedEvidenceHash: [findingID: hash], meta: WriteMeta(repoID: target.scope.repoID, idempotencyKey: key)
                ))
            }
        } catch let error as ReaderError where error.kind == .conflict {
            panels.findingDetails[findingID] = nil
            let changed = ReaderError(kind: .conflict, messageKey: "error.finding_changed", details: error.details)
            intentPhase = .failed(changed)
            throw changed
        }
        for applied in result.applied where applied.targetKind == .finding {
            panels.findingDetails[applied.targetID] = nil
            if let state = applied.state {
                panels.findings.update { rows in
                    if let index = rows.firstIndex(where: { $0.findingID == applied.targetID }) {
                        rows[index].state = state
                    }
                }
            }
        }
        // Claim cards that point at a judged finding carry its old state and actions.
        panels.claims = [:]
        await refreshOverlaysNow()
        remember(ReaderJudgment(id: result.judgmentID, kind: .finding, undoUntil: result.undoUntil, targetIDs: [findingID]))
        return result
    }

    /// A claim popover's answer: the claim's own mapping (claims.get `actions`) picks the finding state and the
    /// claim's finding takes it. A claim with no finding has nothing to judge.
    @discardableResult
    func apply(_ action: ReaderFindingAction, toClaim claimID: String, reason: String? = nil, extent: JudgmentExtent = .item) async throws -> JudgmentResult {
        let claim = try await loadClaim(claimID)
        guard let findingID = claim.findingID, claim.actions.contains(where: { ReaderFindingAction($0.action) == action }) else {
            let error = ReaderError(kind: .invalidParams, messageKey: "intent.claim.noFinding")
            intentPhase = .failed(error)
            throw error
        }
        let result = try await apply(action, toFinding: findingID, reason: reason, extent: extent)
        panels?.claims[claimID] = nil
        return result
    }

    // MARK: Undo

    /// Undoes the last judgment (judgments.undo, human only) while `undo_until` holds. Returns false, without a
    /// request, when there is nothing to undo or the window has passed.
    @discardableResult
    func undoLastJudgment() async throws -> Bool {
        guard let judgment = lastJudgment else { return false }
        guard canUndoLastJudgment else {
            lastJudgment = nil
            return false
        }
        let target = try openTarget()
        _ = try await perform("undo|\(judgment.id)") { key in
            try await backend.judgmentsUndo(JudgmentsUndoParams(
                judgmentID: judgment.id, meta: WriteMeta(repoID: target.scope.repoID, idempotencyKey: key)
            ))
        }
        lastJudgment = nil
        undoManager?.removeAllActions(withTarget: self)
        undoExpiry?.cancel()
        if let panels {
            for id in judgment.targetIDs {
                panels.claims[id] = nil
                panels.findingDetails[id] = nil
            }
            if judgment.kind == .verification {
                panels.verification = nil
                panels.baselineMoved()
            }
            if judgment.kind == .finding {
                panels.claims = [:]
                panels.findings.reset()
            }
        }
        await refreshDetailNow()
        await refreshOverlaysNow()
        if judgment.kind == .verification {
            await panels?.loadVerification(force: true)
        }
        return true
    }

    // MARK: Plumbing

    internal func resetIntents() {
        intentPhase = .idle
        lastJudgment = nil
        undoManager?.removeAllActions(withTarget: self)
        undoExpiry?.cancel()
        intentKeys.removeAll()
    }

    private func remember(_ judgment: ReaderJudgment) {
        lastJudgment = judgment
        registerUndo(for: judgment)
    }

    /// One Edit > Undo step for `judgment` on the window's undo manager. It is removed when plumbd's undo window
    /// closes, so the menu never offers an undo that would be refused. There is no Redo: the daemon undoes once.
    private func registerUndo(for judgment: ReaderJudgment) {
        undoExpiry?.cancel()
        undoExpiry = nil
        guard let undoManager else { return }
        undoManager.removeAllActions(withTarget: self)
        undoManager.registerUndo(withTarget: self) { session in
            MainActor.assumeIsolated { session.undoFromMenu() }
        }
        undoManager.setActionName(ReaderCatalog.required("undo.action.\(judgment.kind.catalogName)"))
        if let until = judgment.undoUntil {
            let seconds = until.timeIntervalSince(clock.now)
            undoExpiry = Task { [weak self, weak undoManager] in
                try? await Task.sleep(for: .seconds(max(0, seconds)))
                guard !Task.isCancelled, let self, let undoManager else { return }
                undoManager.removeAllActions(withTarget: self)
            }
        }
    }

    /// The undo manager asked to take the last judgment back. Failure is said under the inspector (`intentPhase`).
    func undoFromMenu() {
        Task { @MainActor in
            do {
                if try await undoLastJudgment() == false {
                    intentPhase = .failed(ReaderError(kind: .conflict, messageKey: "error.undo.expired"))
                }
            } catch {
                // `perform` already put the sentence in `intentPhase`.
            }
        }
    }

    private func openPanels() throws -> ReaderPanels {
        guard let panels else {
            throw ReaderError(kind: .notFound, messageKey: "error.not_found.doc")
        }
        return panels
    }

    private func openTarget() throws -> ReaderTarget {
        guard let target else {
            throw ReaderError(kind: .notFound, messageKey: "error.not_found.doc")
        }
        return target
    }

    /// Runs one write: the phase follows, the key is the intent's own, and a failure keeps the key when the outcome
    /// is unknown.
    private func perform<T>(_ intent: String, _ request: (String) async throws -> T) async throws -> T {
        let key = intentKeys.key(for: intent)
        intentPhase = .running
        do {
            let value = try await request(key)
            intentKeys.finish(intent, error: nil)
            intentPhase = .idle
            return value
        } catch {
            let mapped = ReaderError(error)
            intentKeys.finish(intent, error: mapped)
            intentPhase = .failed(mapped)
            throw mapped
        }
    }
}
