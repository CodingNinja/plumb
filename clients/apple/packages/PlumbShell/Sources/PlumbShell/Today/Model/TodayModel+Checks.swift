import Foundation
import PlumbClient

/// Checks that did not finish (b2-36): the daemon could not run every check of the snapshot Today reads, so the
/// queue may be missing items. Today says so instead of "Nothing needs you", and Try Again asks for a fresh check.
extension TodayModel {
    /// The repositories whose latest check did not finish, as the daemon reported them.
    public var checksIncomplete: [ChecksIncomplete] { summary?.checksIncomplete ?? [] }

    /// The notices for the screen, one per repository.
    var checksIncompleteData: [ChecksIncompleteData] {
        let several = checksIncomplete.count > 1
        return checksIncomplete.map { entry in
            let place = several ? "\(entry.repoName) · \(entry.snapshot)" : entry.snapshot
            return ChecksIncompleteData(
                id: entry.repoID,
                text: ShellText.today("today.checks.incomplete \(place)"),
                isRetrying: retryingChecks.contains(entry.repoID)
            )
        }
    }

    /// Try Again: asks the daemon to check the repository again (repos.reconcile, one idempotency key per press). The
    /// notice goes away on its own once a check runs everything; a failed request is shown as the screen's notice.
    public func retryChecks(repoID: String) {
        guard !retryingChecks.contains(repoID) else { return }
        retryingChecks.insert(repoID)
        let params = ReposReconcileParams(repoID: repoID, meta: checksWriteMeta.newWrite(repoID: repoID))
        Task { [backend] in
            _ = try? await backend.reposReconcile(params)
            self.retryingChecks.remove(repoID)
        }
    }
}
