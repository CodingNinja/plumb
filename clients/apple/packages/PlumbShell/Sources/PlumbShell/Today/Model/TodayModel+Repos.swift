import Foundation
import PlumbClient

extension TodayModel {
    /// Follows the `repos` topic for rows of repositories that moved or lost access.
    func runRepos() async {
        do {
            for try await update in backend.subscribe(.repos) {
                applyRepos(update)
            }
        } catch {
            // The rows are an extra: a failed topic leaves Today itself untouched.
            return
        }
    }

    func applyRepos(_ update: ShellTopicUpdate) {
        switch update {
        case let .snapshot(snapshot):
            guard case let .repos(list) = snapshot else { return }
            reposMeta = list.meta
            repoRows = Dictionary(list.repos.map { ($0.repoID, $0) }, uniquingKeysWith: { _, last in last })
        case let .event(data):
            switch data {
            case let .repoAddedV1(row), let .repoUpdatedV1(row): repoRows[row.repoID] = row
            case let .repoRemovedV1(removed): repoRows.removeValue(forKey: removed.repoID)
            default: return
            }
        case .reset:
            return
        }
        missingRepos = repoRows.values
            .filter { ($0.state == .missing || $0.health == .lostAccess) && (repoID == nil || $0.repoID == repoID) }
            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
            .map { MissingRepoRow(repoID: $0.repoID, name: $0.name, snapshotDate: $0.lastIndexedAt ?? reposMeta?.indexedAt) }
    }
}
