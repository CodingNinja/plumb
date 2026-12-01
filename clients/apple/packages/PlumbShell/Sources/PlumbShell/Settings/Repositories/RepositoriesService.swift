import Foundation
import PlumbClient

/// What Settings › Repositories asks of Plumb's service (b2-31b). The daemon owns every value: the pane reads and
/// writes them only through these ops, never through UserDefaults or the service's files
/// (design/plans/daemon-settings.md). Tests give the model a fake; the app gives it `ShellRepositoriesService`.
protocol RepositoriesService: Sendable {
    func repositories() async throws -> [RepoRow]
    func schema() async throws -> [SettingKey]
    func settings(repoID: String) async throws -> SettingsState
    func update(repoID: String, change: SettingChange, ifRevision: String) async throws -> SettingsUpdateResult
    func rename(repoID: String, to name: String) async throws -> RepoRow
    func remove(repoID: String) async throws
    /// Marks the repository confidential (or not): nothing about it goes to an outside service.
    func setConfidential(repoID: String, _ on: Bool) async throws -> RepoRow
    func setWatching(repoID: String, paused: Bool) async throws
    func reconcile(repoID: String, kind: ReconcileKind) async throws
    /// Repository rows and settings as the service changes them (from any window, the menu bar or the command line).
    func changes() -> AsyncThrowingStream<RepositoriesChange, any Error>
    /// False when the service can't rename or remove repositories (the fixture backend, a service older than the app).
    var canManage: Bool { get }
}

extension RepositoriesService {
    func setConfidential(repoID: String, _ on: Bool) async throws -> RepoRow {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
    }
}

/// One change the pane follows.
enum RepositoriesChange: Sendable {
    /// The whole list again (first, and after a gap).
    case list([RepoRow])
    case upserted(RepoRow)
    case removed(String)
    case settings(SettingsState)
}

/// The service over the app's `ShellBackend`; renaming and removing need it to adopt `RepositoryManaging`.
struct ShellRepositoriesService: RepositoriesService {
    let backend: any ShellBackend
    private var manager: (any RepositoryManaging)? { backend as? any RepositoryManaging }

    var canManage: Bool { manager != nil }

    func repositories() async throws -> [RepoRow] {
        try await backend.reposList(ReposListParams()).repos
    }

    func schema() async throws -> [SettingKey] {
        guard let manager else { return [] }
        return try await manager.settingsSchema(SettingsSchemaParams()).keys
    }

    func settings(repoID: String) async throws -> SettingsState {
        try await backend.settingsGet(SettingsGetParams(scope: .repo, repoID: repoID))
    }

    func update(repoID: String, change: SettingChange, ifRevision: String) async throws -> SettingsUpdateResult {
        try await backend.settingsUpdate(SettingsUpdateParams(
            scope: .repo, repoID: repoID, changes: [change], ifRevision: ifRevision, meta: WriteMetaFactory().newWrite(repoID: repoID)
        ))
    }

    func rename(repoID: String, to name: String) async throws -> RepoRow {
        guard let manager else { throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false) }
        return try await manager.reposUpdate(ReposUpdateParams(repoID: repoID, name: name, meta: WriteMetaFactory().newWrite(repoID: repoID)))
    }

    func setConfidential(repoID: String, _ on: Bool) async throws -> RepoRow {
        guard let manager else { throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false) }
        return try await manager.reposUpdate(ReposUpdateParams(repoID: repoID, confidential: on, meta: WriteMetaFactory().newWrite(repoID: repoID)))
    }

    func remove(repoID: String) async throws {
        guard let manager else { throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false) }
        _ = try await manager.reposRemove(ReposRemoveParams(repoID: repoID, meta: WriteMetaFactory().newWrite(repoID: repoID)))
    }

    func setWatching(repoID: String, paused: Bool) async throws {
        _ = try await backend.reposSetWatching(ReposSetWatchingParams(repoID: repoID, paused: paused, meta: WriteMetaFactory().newWrite(repoID: repoID)))
    }

    func reconcile(repoID: String, kind: ReconcileKind) async throws {
        _ = try await backend.reposReconcile(ReposReconcileParams(repoID: repoID, kind: kind, meta: WriteMetaFactory().newWrite(repoID: repoID)))
    }

    func changes() -> AsyncThrowingStream<RepositoriesChange, any Error> {
        let backend = backend
        return AsyncThrowingStream { continuation in
            let repos = Task {
                do {
                    for try await update in backend.subscribe(.repos) {
                        switch update {
                        case let .snapshot(.repos(list)): continuation.yield(.list(list.repos))
                        case let .event(.repoAddedV1(row)), let .event(.repoUpdatedV1(row)): continuation.yield(.upserted(row))
                        case let .event(.repoRemovedV1(gone)): continuation.yield(.removed(gone.repoID))
                        default: break
                        }
                    }
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: error)
                }
            }
            let settings = Task {
                // An older service has no settings topic: the pane still works, it just doesn't follow other windows.
                for try await update in backend.subscribe(.settingsChanged) {
                    if case let .event(.settingsUpdatedV1(state)) = update, state.scope == .repo { continuation.yield(.settings(state)) }
                }
            }
            continuation.onTermination = { _ in
                repos.cancel()
                settings.cancel()
            }
        }
    }
}
