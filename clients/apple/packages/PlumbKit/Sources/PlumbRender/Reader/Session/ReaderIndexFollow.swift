import Foundation
import PlumbClient

/// Follows one repository's index.progress while the reader shows "Still indexing" (b2-16): each count goes to
/// `progress`, so the bar moves, and `moved` runs when the run reaches a new phase or ends, the moments the daemon
/// publishes what it indexed, so the view asks again on its own and needs no "Try again". Returns when the task is
/// cancelled (the indexing state went away) or the stream ends.
@MainActor
enum ReaderIndexFollow {
    static func follow(
        _ backend: any ReaderBackend,
        from start: IndexProgress,
        progress: (IndexProgress) -> Void,
        moved: () async -> Void
    ) async {
        let repoID = start.repoID
        var phase = start.phase
        let stream = await backend.subscribeIndexProgress(IndexProgressTopicParams(repoID: repoID.isEmpty ? nil : repoID))
        do {
            for try await update in stream {
                guard let step = step(update, repoID: repoID) else { continue }
                switch step {
                case let .running(now):
                    progress(now)
                    if now.phase != phase {
                        phase = now.phase
                        await moved()
                    }
                case .finished:
                    await moved()
                }
            }
        } catch {}
    }

    enum Step: Equatable {
        case running(IndexProgress)
        case finished
    }

    /// What one update says about repoID: its run's progress, that its run ended (an idle event, or a snapshot
    /// that does not list it: it finished before the subscription), or nothing.
    static func step(_ update: PlumbSubscriptionUpdate, repoID: String) -> Step? {
        switch update {
        case let .snapshot(result):
            guard case let .indexProgress(snapshot) = result.snapshot else { return nil }
            if let run = snapshot.running.first(where: { repoID.isEmpty || $0.repoID == repoID }) {
                return .running(run)
            }
            return .finished
        case let .event(event):
            switch event.data {
            case let .indexProgressV1(run) where repoID.isEmpty || run.repoID == repoID:
                return .running(run)
            case let .indexIdleV1(idle) where repoID.isEmpty || idle.repoID == repoID:
                return .finished
            default:
                return nil
            }
        case .reset:
            return nil
        }
    }
}
