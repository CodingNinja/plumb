import Foundation
import PlumbClient

/// Undo of Apply and the live queue (fp-43d): `proposals.undo` and the `proposals` topic for the review queue.
extension PlumbClientShellBackend {
    private static let undoMetaFactory = WriteMetaFactory()

    public func proposalsUndo(_ params: ProposalsUndoParams) async throws -> ProposalReviewResult {
        var params = params
        params.meta = Self.undoMetaFactory.stamped(params.meta)
        let sent = params
        do {
            return try await client.api.proposalsUndo(sent)
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as ShellError {
            throw error
        } catch {
            throw ShellError(client: error)
        }
    }

    /// Fires on the snapshot and on every change of a proposal in this repository.
    public func proposalQueueChanges(repoID: String) -> AsyncThrowingStream<Void, any Error> {
        let client = client
        let params = TopicParams.proposals(ProposalsTopicParams(repoID: repoID))
        return AsyncThrowingStream { continuation in
            let task = Task {
                do {
                    for try await update in await client.subscribe(params) {
                        switch update {
                        case .snapshot, .reset: continuation.yield(())
                        case let .event(event):
                            if case .proposalsChangedV1 = event.data { continuation.yield(()) }
                        }
                    }
                    continuation.finish()
                } catch is CancellationError {
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }
}
