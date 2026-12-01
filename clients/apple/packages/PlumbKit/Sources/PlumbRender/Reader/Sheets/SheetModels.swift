import Foundation
import Observation
import PlumbClient

/// How a sheet ended. The presentation (m6b-27) closes the sheet on either and plays the light haptic on `.confirmed`.
public enum ReaderSheetOutcome: Equatable, Sendable {
    case confirmed
    case cancelled
}

/// Where a sheet's content stands before the user can act.
public enum ReaderSheetPhase: Equatable, Sendable {
    case loading
    case ready
    /// The draft could not be read; the sentence is `error.message`.
    case failed(ReaderError)
}

/// The Verify sheet's state: the proposal from documents.verification, what is checked, the note, and the outcome of
/// the confirm (APP_DESIGN 4.5.9). Nothing here writes outside the session's plumbd intents.
@MainActor
@Observable
public final class VerifySheetModel {
    public private(set) var phase: ReaderSheetPhase
    public var draft: VerifyDraft?
    public private(set) var isConfirming = false
    /// The last confirm failed; shown inline, and the same confirm can be tried again.
    public private(set) var error: ReaderError?

    @ObservationIgnored private let session: ReaderSession

    /// `draft` is given by callers that already hold the proposal (previews, tests); otherwise `load()` reads it.
    public init(session: ReaderSession, draft: VerifyDraft? = nil) {
        self.session = session
        self.draft = draft
        phase = draft == nil ? .loading : .ready
    }

    /// The document the sheet is about: its title, else its path.
    public var documentTitle: String {
        let title = session.detail?.header.title ?? ""
        return title.isEmpty ? (session.detail?.path ?? "") : title
    }

    public var headCommit: String { draft?.headCommit ?? "" }
    public var shortCommit: String { String(headCommit.prefix(7)) }

    /// Confirm needs a loaded proposal, and not a Verify already on its way.
    public var canConfirm: Bool {
        draft != nil && phase == .ready && !isConfirming
    }

    public func load() async {
        phase = .loading
        error = nil
        do {
            draft = try await session.verifyDraft()
            phase = .ready
        } catch {
            phase = .failed(ReaderError(error))
        }
    }

    public func toggle(_ dependencyID: String) {
        draft?.toggle(dependencyID)
    }

    /// Verifies against the commit the sheet showed. True when the document is verified (the sheet then closes and the
    /// header seal swaps); false when it failed, with `error` set.
    @discardableResult
    public func confirm() async -> Bool {
        guard canConfirm, let draft else {
            return false
        }
        isConfirming = true
        error = nil
        defer { isConfirming = false }
        do {
            try await session.verify(dependencyIDs: draft.selectedIDs, note: draft.note, against: draft.headCommit)
            return true
        } catch {
            let mapped = ReaderError(error)
            self.error = mapped
            // The head moved: the old proposal names a commit that is no longer the head. Read the new one.
            if mapped.kind == .conflict {
                let previous = draft
                self.draft = nil
                phase = .loading
                await reloadKeepingError(mapped, carrying: previous)
            }
            return false
        }
    }

    /// Reads the new proposal and carries the person's work over: the checked dependencies that still exist and the note.
    private func reloadKeepingError(_ kept: ReaderError, carrying previous: VerifyDraft?) async {
        do {
            var fresh = try await session.verifyDraft()
            if let previous {
                let ids = Set(fresh.dependencies.map(\.dependencyID))
                fresh.selected = previous.selected.intersection(ids)
                fresh.note = previous.note
            }
            draft = fresh
            phase = .ready
        } catch {
            phase = .failed(ReaderError(error))
        }
        self.error = kept
    }
}

/// The Record as refuted sheet's state: the claim's subject, predicate and object, the required reason and the optional
/// correct statement (APP_DESIGN 4.5.9, 10.19).
@MainActor
@Observable
public final class RefuteSheetModel {
    public private(set) var phase: ReaderSheetPhase
    public var draft: RefuteDraft?
    public private(set) var isRecording = false
    public private(set) var error: ReaderError?

    @ObservationIgnored private let session: ReaderSession
    @ObservationIgnored public let claimID: String

    public init(session: ReaderSession, claimID: String, draft: RefuteDraft? = nil) {
        self.session = session
        self.claimID = claimID
        self.draft = draft
        phase = draft == nil ? .loading : .ready
    }

    /// Confirm stays disabled until a reason is typed.
    public var canConfirm: Bool {
        guard let draft else {
            return false
        }
        return phase == .ready && draft.canRecord && !isRecording
    }

    public func load() async {
        phase = .loading
        error = nil
        do {
            draft = try await session.refuteDraft(claimID: claimID)
            phase = .ready
        } catch {
            phase = .failed(ReaderError(error))
        }
    }

    /// True when the refutation is recorded (the sheet then closes); false with `error` set otherwise.
    @discardableResult
    public func confirm() async -> Bool {
        guard canConfirm, let draft else {
            return false
        }
        isRecording = true
        error = nil
        defer { isRecording = false }
        do {
            try await session.refute(draft)
            return true
        } catch {
            self.error = ReaderError(error)
            return false
        }
    }
}
