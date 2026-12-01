import Foundation
import PlumbClient
@testable import PlumbShell

/// A service for Settings › Repositories tests and renders: rows and settings in memory, failures on request.
final class FakeRepositoriesService: RepositoriesService, @unchecked Sendable {
    private let lock = NSLock()
    private var rows: [RepoRow]
    private var stored: [String: SettingsState]
    private var revision = 1
    private var failing: Set<String> = []
    private var listFailure: ShellError?
    private(set) var calls: [String] = []
    let canManage: Bool
    /// Keeps the settings read pending forever (renders of the loading line).
    var holdSettings = false

    init(rows: [RepoRow] = RepositoriesFixtures.rows, canManage: Bool = true, listFailure: ShellError? = nil) {
        self.rows = rows
        self.canManage = canManage
        self.listFailure = listFailure
        stored = Dictionary(uniqueKeysWithValues: rows.map { ($0.repoID, RepositoriesFixtures.settings(repoID: $0.repoID)) })
    }

    /// The next calls of `op` ("rename", "remove", "update", "watching", "reconcile", "settings") fail until `succeed`.
    func fail(_ op: String) { lock.withLock { _ = failing.insert(op) } }
    func succeed(_ op: String) { lock.withLock { _ = failing.remove(op) } }
    func failList(_ error: ShellError?) { lock.withLock { listFailure = error } }

    func lock(_ key: String, source: SettingSource, repoID: String) {
        lock.withLock {
            guard var state = stored[repoID], let i = state.values.firstIndex(where: { $0.key == key }) else { return }
            state.values[i].locked = true
            state.values[i].source = source
            stored[repoID] = state
        }
    }

    private func record(_ op: String) throws {
        try lock.withLock {
            calls.append(op)
            if failing.contains(op) { throw ShellError.connectionLost }
        }
    }

    func repositories() async throws -> [RepoRow] {
        try lock.withLock {
            calls.append("list")
            if let listFailure { throw listFailure }
            return rows
        }
    }

    func schema() async throws -> [SettingKey] { RepositoriesFixtures.schema }

    func settings(repoID: String) async throws -> SettingsState {
        if holdSettings { try await Task.sleep(for: .seconds(3600)) }
        try record("settings")
        return try lock.withLock {
            guard let state = stored[repoID] else { throw ShellError(plumbCode: .notFound, messageKey: "x", retryable: false) }
            return state
        }
    }

    func update(repoID: String, change: SettingChange, ifRevision: String) async throws -> SettingsUpdateResult {
        try record("update")
        return try lock.withLock {
            guard var state = stored[repoID] else { throw ShellError(plumbCode: .notFound, messageKey: "x", retryable: false) }
            guard state.revision == ifRevision else { throw ShellError(plumbCode: .conflict, messageKey: "x", retryable: false) }
            if let i = state.values.firstIndex(where: { $0.key == change.key }), let value = change.value {
                state.values[i].value = value
                state.values[i].source = .user
            }
            revision += 1
            state.revision = "r\(revision)"
            stored[repoID] = state
            let reindex = change.key.hasPrefix("index.") || change.key.hasPrefix("files.") ? [change.key] : []
            return SettingsUpdateResult(settings: state, reindex: reindex)
        }
    }

    func rename(repoID: String, to name: String) async throws -> RepoRow {
        try record("rename")
        return try lock.withLock {
            guard let i = rows.firstIndex(where: { $0.repoID == repoID }) else { throw ShellError(plumbCode: .notFound, messageKey: "x", retryable: false) }
            rows[i].name = name
            return rows[i]
        }
    }

    func remove(repoID: String) async throws {
        try record("remove")
        lock.withLock { rows.removeAll { $0.repoID == repoID } }
    }

    func setWatching(repoID: String, paused: Bool) async throws {
        try record("watching")
        lock.withLock {
            if let i = rows.firstIndex(where: { $0.repoID == repoID }) { rows[i].state = paused ? .paused : .ready }
        }
    }

    func reconcile(repoID _: String, kind: ReconcileKind) async throws {
        try record("reconcile")
    }

    func changes() -> AsyncThrowingStream<RepositoriesChange, any Error> {
        AsyncThrowingStream { _ in }
    }

    func add(_ row: RepoRow) {
        lock.withLock {
            rows.append(row)
            stored[row.repoID] = RepositoriesFixtures.settings(repoID: row.repoID)
        }
    }
}

enum RepositoriesFixtures {
    static let meta = ResultMeta(snapshotID: "settings@1", generation: 0, indexedAt: Date(timeIntervalSince1970: 0), stale: false)

    static func row(_ id: String, _ name: String, state: RepoState = .ready) -> RepoRow {
        RepoRow(
            repoID: id, name: name, health: .calm, state: state, needsYouCount: 0, defaultBranch: "main",
            localRoot: "~/code/\(name.lowercased().replacingOccurrences(of: " ", with: "-"))",
            lastIndexedAt: Date(timeIntervalSinceNow: -300)
        )
    }

    static let rows: [RepoRow] = [
        row("r1", "Plumb"),
        row("r2", "Handbook"),
        row("r3", "Website", state: .paused),
    ]

    static func settings(repoID: String) -> SettingsState {
        func value(_ key: String, _ data: SettingData) -> SettingValue { SettingValue(key: key, value: data, source: .default, locked: false) }
        return SettingsState(scope: .repo, repoID: repoID, revision: "r1", values: [
            value("index.worktrees", SettingData(kind: .enum, string: "recent")),
            value("index.branches", SettingData(kind: .enum, string: "recent")),
            value("index.recent_days", SettingData(kind: .int, int: 14)),
            value("index.recent_max", SettingData(kind: .int, int: 8)),
            value("index.pinned", SettingData(kind: .stringList, strings: ["release"])),
            value("index.others", SettingData(kind: .enum, string: "on_demand")),
            value("files.skip_folders", SettingData(kind: .stringList, strings: ["node_modules", ".build", "DerivedData", "dist"])),
            value("files.max_knowledge_mb", SettingData(kind: .int, int: 5)),
            SettingValue(key: "files.max_source_mb", value: SettingData(kind: .int, int: 2), source: .policy, locked: true),
        ], meta: meta)
    }

    static let schema: [SettingKey] = [
        SettingKey(key: "index.recent_days", scope: .repo, kind: .int, min: 1, max: 365, default: SettingData(kind: .int, int: 14), reindex: true),
        SettingKey(key: "index.recent_max", scope: .repo, kind: .int, min: 1, max: 100, default: SettingData(kind: .int, int: 8), reindex: true),
        SettingKey(key: "files.max_knowledge_mb", scope: .repo, kind: .int, min: 1, max: 100, default: SettingData(kind: .int, int: 5), reindex: true),
        SettingKey(key: "files.max_source_mb", scope: .repo, kind: .int, min: 1, max: 100, default: SettingData(kind: .int, int: 2), reindex: true),
    ]
}
