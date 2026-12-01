import Foundation
import PlumbClient

/// The review queue ops of plumb.v1 (APP_DESIGN 12.6, 4.5.20): what agents proposed, read and decided by a person.
///
/// A protocol of its own rather than more `ShellBackend` requirements, so the many test doubles of `ShellBackend`
/// keep compiling; the window's real backend conforms below, and Today asks `backend as? ProposalReviewBackend`
/// (a backend without it shows "Proposals from agents aren't available here", never a broken button).
/// The same contract as `ShellBackend`: reads add a trace id, writes keep the caller's idempotency key, every
/// failure is a `ShellError`.
public protocol ProposalReviewBackend: Sendable {
    func proposalsList(_ params: ProposalsListParams) async throws -> ProposalsListResult
    func proposalsGet(_ params: ProposalsGetParams) async throws -> ProposalResult
    func proposalsAccept(_ params: ProposalsAcceptParams) async throws -> ProposalReviewResult
    func proposalsReject(_ params: ProposalsRejectParams) async throws -> ProposalReviewResult
    func proposalsDefer(_ params: ProposalsDeferParams) async throws -> ProposalReviewResult
    func proposalsApply(_ params: ProposalsApplyParams) async throws -> ProposalReviewResult
    /// Puts a file back as it was before Apply (implemented in `ShellBackend+ProposalUndo.swift`).
    func proposalsUndo(_ params: ProposalsUndoParams) async throws -> ProposalReviewResult
    /// One value each time the queue of a repository changes by itself (the `proposals` topic).
    func proposalQueueChanges(repoID: String) -> AsyncThrowingStream<Void, any Error>
}

/// Defaults so a backend without Undo or live updates still compiles; the queue then only reloads when opened.
public extension ProposalReviewBackend {
    func proposalsUndo(_ params: ProposalsUndoParams) async throws -> ProposalReviewResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
    }

    func proposalQueueChanges(repoID: String) -> AsyncThrowingStream<Void, any Error> {
        AsyncThrowingStream { $0.finish() }
    }
}

extension PlumbClientShellBackend: ProposalReviewBackend {
    private static let metaFactory = WriteMetaFactory()

    public func proposalsList(_ params: ProposalsListParams) async throws -> ProposalsListResult {
        var params = params
        params.meta = Self.metaFactory.read(params.meta, repoID: params.repoID)
        let sent = params
        return try await proposalCall { try await client.api.proposalsList(sent) }
    }

    public func proposalsGet(_ params: ProposalsGetParams) async throws -> ProposalResult {
        var params = params
        params.meta = Self.metaFactory.read(params.meta, repoID: params.repoID)
        let sent = params
        return try await proposalCall { try await client.api.proposalsGet(sent) }
    }

    public func proposalsAccept(_ params: ProposalsAcceptParams) async throws -> ProposalReviewResult {
        var params = params
        params.meta = Self.metaFactory.stamped(params.meta)
        let sent = params
        return try await proposalCall { try await client.api.proposalsAccept(sent) }
    }

    public func proposalsReject(_ params: ProposalsRejectParams) async throws -> ProposalReviewResult {
        var params = params
        params.meta = Self.metaFactory.stamped(params.meta)
        let sent = params
        return try await proposalCall { try await client.api.proposalsReject(sent) }
    }

    public func proposalsDefer(_ params: ProposalsDeferParams) async throws -> ProposalReviewResult {
        var params = params
        params.meta = Self.metaFactory.stamped(params.meta)
        let sent = params
        return try await proposalCall { try await client.api.proposalsDefer(sent) }
    }

    public func proposalsApply(_ params: ProposalsApplyParams) async throws -> ProposalReviewResult {
        var params = params
        params.meta = Self.metaFactory.stamped(params.meta)
        let sent = params
        return try await proposalCall { try await client.api.proposalsApply(sent) }
    }

    private func proposalCall<Result: Sendable>(_ call: () async throws -> Result) async throws -> Result {
        do {
            return try await call()
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as ShellError {
            throw error
        } catch {
            throw ShellError(client: error)
        }
    }
}
