import Foundation
import Observation
import PlumbClient

/// What Settings, Intelligence shows and changes: the AI switch (`ai.enabled`, the whole app), one switch per
/// repository (`ai.repo_enabled`), whether a model is ready on this Mac, and the router's activity list (every call,
/// with the bytes it sent: always 0). All of it is plumbd's; the pane keeps no copy of any rule.
@MainActor
@Observable
final class IntelligenceModel {
    struct RepoChoice: Equatable, Identifiable {
        var id: String
        var name: String
        var enabled: Bool
        var locked: Bool
    }

    enum Phase: Equatable {
        case loading
        case ready
        /// Plumb is connected but its background service is older than the app and has no AI settings.
        case needsRestart
        case failed(ShellError)
    }

    /// The calls the pane makes, so a test can stand in for the daemon.
    struct Calls: Sendable {
        var settingsGet: @Sendable (SettingsGetParams) async throws -> SettingsState
        var settingsUpdate: @Sendable (SettingsUpdateParams) async throws -> SettingsUpdateResult
        var reposList: @Sendable () async throws -> ReposListResult
        var aiActivity: (@Sendable (AiActivityParams) async throws -> AIActivityResult)?

        init(backend: (any ShellBackend)?) {
            let ai = backend?.aiClient
            settingsGet = { p in
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsGet(p)
            }
            settingsUpdate = { p in
                guard let backend else { throw ShellError.stopped }
                return try await backend.settingsUpdate(p)
            }
            reposList = {
                guard let backend else { throw ShellError.stopped }
                return try await backend.reposList(ReposListParams())
            }
            if let ai {
                aiActivity = { @Sendable (p: AiActivityParams) async throws -> AIActivityResult in try await ai.aiActivity(p) }
            } else {
                aiActivity = nil
            }
        }

        init(
            settingsGet: @escaping @Sendable (SettingsGetParams) async throws -> SettingsState,
            settingsUpdate: @escaping @Sendable (SettingsUpdateParams) async throws -> SettingsUpdateResult,
            reposList: @escaping @Sendable () async throws -> ReposListResult,
            aiActivity: (@Sendable (AiActivityParams) async throws -> AIActivityResult)?
        ) {
            self.settingsGet = settingsGet
            self.settingsUpdate = settingsUpdate
            self.reposList = reposList
            self.aiActivity = aiActivity
        }
    }

    static let enabledKey = "ai.enabled"
    static let repoEnabledKey = "ai.repo_enabled"
    static let onDeviceOnlyKey = "ai.on_device_only"
    static let queueKey = "ai.queue_when_unavailable"

    /// One kind of AI work the person can turn off (`ai.task.*`).
    struct TaskChoice: Equatable, Identifiable {
        var id: String { key }
        var key: String
        var enabled: Bool
        var locked: Bool
    }

    /// The kinds of work, in the order the pane lists them.
    static let taskKeys = [
        "ai.task.classify", "ai.task.summaries", "ai.task.change_explanations",
        "ai.task.duplicates", "ai.task.claim_judgement", "ai.task.decision_extraction",
    ]

    private(set) var phase: Phase = .loading
    private(set) var enabled = true
    private(set) var enabledLocked = false
    private(set) var repos: [RepoChoice] = []
    private(set) var tasks: [TaskChoice] = IntelligenceModel.taskKeys.map { TaskChoice(key: $0, enabled: true, locked: false) }
    /// True: a task waits in the queue while the model is not ready. False: it is skipped.
    private(set) var queueWhenUnavailable = true
    private(set) var queueLocked = false
    /// Keep every AI task on this Mac (kept for every repository together).
    private(set) var onDeviceOnly = true
    private(set) var onDeviceOnlyLocked = false
    /// The repository whose activity the list shows.
    var activityRepoID: String? {
        didSet { if oldValue != activityRepoID { loadActivity() } }
    }

    private(set) var activity: AIActivityResult?
    /// The activity list could not be read (older service, or a failure): said in a sentence, not an alert.
    private(set) var activityProblem: ShellError?
    /// What went wrong the last time a switch was used; cleared by the next change that works.
    private(set) var switchProblem: ShellError?

    @ObservationIgnored private let calls: Calls
    @ObservationIgnored private var revision = ""
    @ObservationIgnored private var repoRevisions: [String: String] = [:]
    @ObservationIgnored private var loading: Task<Void, Never>?
    @ObservationIgnored private var activityTask: Task<Void, Never>?

    init(calls: Calls) { self.calls = calls }

    convenience init(backend: (any ShellBackend)?) { self.init(calls: Calls(backend: backend)) }

    /// Reads everything; one read at a time. Also what the Update button does.
    func reload() {
        guard loading == nil else { return }
        if phase != .ready { phase = .loading }
        loading = Task {
            defer { loading = nil }
            await readAll()
        }
    }

    func readAll() async {
        do {
            let state = try await calls.settingsGet(SettingsGetParams(scope: .service))
            revision = state.revision
            guard let value = state.values.first(where: { $0.key == Self.enabledKey }) else {
                phase = .needsRestart
                return
            }
            enabled = value.value.bool ?? true
            enabledLocked = value.locked
            tasks = Self.taskKeys.map { key in
                let v = state.values.first(where: { $0.key == key })
                return TaskChoice(key: key, enabled: v?.value.bool ?? true, locked: v?.locked ?? false)
            }
            if let q = state.values.first(where: { $0.key == Self.queueKey }) {
                queueWhenUnavailable = (q.value.string ?? "queue") != "skip"
                queueLocked = q.locked
            }
            let list = try await calls.reposList()
            var choices: [RepoChoice] = []
            for repo in list.repos {
                var on = true
                var locked = false
                if let s = try? await calls.settingsGet(SettingsGetParams(scope: .repo, repoID: repo.repoID)) {
                    repoRevisions[repo.repoID] = s.revision
                    if let v = s.values.first(where: { $0.key == Self.repoEnabledKey }) {
                        on = v.value.bool ?? true
                        locked = v.locked
                    }
                    if repo.repoID == list.repos.first?.repoID, let d = s.values.first(where: { $0.key == Self.onDeviceOnlyKey }) {
                        onDeviceOnly = d.value.bool ?? true
                        onDeviceOnlyLocked = d.locked
                    }
                }
                choices.append(RepoChoice(id: repo.repoID, name: repo.name, enabled: on, locked: locked))
            }
            repos = choices
            if activityRepoID == nil || !choices.contains(where: { $0.id == activityRepoID }) {
                activityRepoID = choices.first?.id
            }
            phase = .ready
            loadActivity()
        } catch let error as ShellError {
            phase = error.isMethodNotFound ? .needsRestart : .failed(error)
        } catch {
            phase = .failed(.stopped)
        }
    }

    func loadActivity() {
        activityTask?.cancel()
        guard let repo = activityRepoID, let read = calls.aiActivity else {
            activity = nil
            return
        }
        activityTask = Task {
            do {
                let result = try await read(AiActivityParams(repoID: repo, limit: 50))
                if !Task.isCancelled { activity = result; activityProblem = nil }
            } catch is CancellationError {
            } catch {
                if !Task.isCancelled { activityProblem = ShellError(client: error) }
            }
        }
    }

    /// The switch for the whole app.
    func setEnabled(_ on: Bool) {
        let previous = enabled
        enabled = on
        Task {
            do {
                let change = SettingChange(key: Self.enabledKey, value: SettingData(kind: .bool, bool: on))
                let params = SettingsUpdateParams(
                    scope: .service, changes: [change], ifRevision: revision, meta: WriteMeta(idempotencyKey: UUID().uuidString)
                )
                revision = try await calls.settingsUpdate(params).settings.revision
                switchProblem = nil
                loadActivity()
            } catch {
                enabled = previous
                switchProblem = ShellError(client: error)
            }
        }
    }

    /// The switch of one kind of AI work.
    func setTask(_ key: String, enabled on: Bool) {
        guard let index = tasks.firstIndex(where: { $0.key == key }) else { return }
        let previous = tasks[index].enabled
        tasks[index].enabled = on
        Task {
            do {
                try await writeService(key, SettingData(kind: .bool, bool: on))
            } catch {
                if let i = tasks.firstIndex(where: { $0.key == key }) { tasks[i].enabled = previous }
                switchProblem = ShellError(client: error)
            }
        }
    }

    /// What to do with a task while the model is not ready: wait (true) or skip it (false).
    func setQueue(_ queue: Bool) {
        let previous = queueWhenUnavailable
        queueWhenUnavailable = queue
        Task {
            do {
                try await writeService(Self.queueKey, SettingData(kind: .enum, string: queue ? "queue" : "skip"))
            } catch {
                queueWhenUnavailable = previous
                switchProblem = ShellError(client: error)
            }
        }
    }

    /// Keep every AI task on this Mac: written for every repository.
    func setOnDeviceOnly(_ on: Bool) {
        let previous = onDeviceOnly
        onDeviceOnly = on
        let ids = repos.map(\.id)
        Task {
            do {
                for id in ids {
                    let change = SettingChange(key: Self.onDeviceOnlyKey, value: SettingData(kind: .bool, bool: on))
                    let params = SettingsUpdateParams(
                        scope: .repo, repoID: id, changes: [change], ifRevision: repoRevisions[id],
                        meta: WriteMeta(idempotencyKey: UUID().uuidString)
                    )
                    repoRevisions[id] = try await calls.settingsUpdate(params).settings.revision
                }
                switchProblem = nil
            } catch {
                onDeviceOnly = previous
                switchProblem = ShellError(client: error)
            }
        }
    }

    private func writeService(_ key: String, _ data: SettingData) async throws {
        let params = SettingsUpdateParams(
            scope: .service, changes: [SettingChange(key: key, value: data)], ifRevision: revision,
            meta: WriteMeta(idempotencyKey: UUID().uuidString)
        )
        revision = try await calls.settingsUpdate(params).settings.revision
        switchProblem = nil
    }

    /// The switch of one repository.
    func setRepo(_ id: String, enabled on: Bool) {
        guard let index = repos.firstIndex(where: { $0.id == id }) else { return }
        let previous = repos[index].enabled
        repos[index].enabled = on
        Task {
            do {
                let change = SettingChange(key: Self.repoEnabledKey, value: SettingData(kind: .bool, bool: on))
                let params = SettingsUpdateParams(
                    scope: .repo, repoID: id, changes: [change], ifRevision: repoRevisions[id],
                    meta: WriteMeta(idempotencyKey: UUID().uuidString)
                )
                repoRevisions[id] = try await calls.settingsUpdate(params).settings.revision
                switchProblem = nil
                loadActivity()
            } catch {
                if let i = repos.firstIndex(where: { $0.id == id }) { repos[i].enabled = previous }
                switchProblem = ShellError(client: error)
            }
        }
    }

    /// Where the app's own on-device report comes from; a test replaces it.
    @ObservationIgnored var deviceReport: () -> (any OnDeviceModelReporting)? = { OnDeviceModelReport.current }

    /// Whether a model is ready on this Mac, in one plain sentence. One state decides it, so the pane never says
    /// "no model" above "ready".
    var availability: String {
        IntelligenceWords.availability(
            enabled: enabled, activityRead: activity != nil, workers: activity?.workers ?? [], device: deviceReport()
        )
    }
}
