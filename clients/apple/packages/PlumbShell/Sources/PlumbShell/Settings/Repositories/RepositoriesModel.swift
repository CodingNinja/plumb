import Foundation
import Observation
import PlumbClient

/// Settings › Repositories (b2-31b): the repositories Plumb watches, and for the selected one its name, its folder,
/// whether Plumb is watching it, what Plumb indexes in it, and Check for Changes, Rebuild and Remove. The daemon owns
/// every value; the model shows a change at once (optimistic), replaces it with the daemon's answer, puts it back and
/// says why in one line when it fails, and follows the service so other windows and the menu bar stay in step.
@MainActor
@Observable
final class RepositoriesModel {
    enum Phase: Equatable {
        case loading
        case ready
        case failed(ShellError)
    }

    /// What the selected repository's footer line says after the last action.
    enum Note: Equatable {
        /// A setting changed that needs the index updated.
        case reindexing
        case checking
        case rebuilding
        /// The last change or action failed; Try Again repeats it.
        case failed(ShellError, Retry)
    }

    enum Retry: Equatable {
        case setting(SettingChange)
        case watching(paused: Bool)
        case reconcile(ReconcileKind)
        case confidential(Bool)
    }

    /// Why the last rename did not happen. The field shows the old name again.
    struct RenameProblem: Equatable {
        enum Kind: Equatable {
            case empty
            case tooLong
            case failed(ShellError)
        }

        let repoID: String
        /// What the person typed, so Try Again sends it again.
        let attempted: String
        let kind: Kind

        var canTryAgain: Bool {
            if case .failed = kind { true } else { false }
        }
    }

    /// Remove…: confirm first, then remove; a failure keeps the question open with Try Again.
    enum Removal: Equatable {
        case confirming(RepoRow)
        case removing(RepoRow)
        case failed(RepoRow, ShellError)

        var row: RepoRow {
            switch self {
            case let .confirming(row), let .removing(row), let .failed(row, _): row
            }
        }
    }

    /// The most characters a name may have (the daemon's repo.MaxDisplayNameLength).
    nonisolated static let maxNameLength = 100

    private(set) var phase: Phase = .loading
    private(set) var repositories: [RepoRow] = []
    private(set) var selection: String?
    private(set) var settings: [String: SettingsState] = [:]
    /// The selected repository's settings could not be read.
    private(set) var settingsProblem: [String: ShellError] = [:]
    private(set) var schema: [String: SettingKey] = [:]
    private(set) var notes: [String: Note] = [:]
    private(set) var renameProblem: RenameProblem?
    var removal: Removal?

    @ObservationIgnored private let service: (any RepositoriesService)?
    @ObservationIgnored private let addRepository: (@MainActor (@escaping @MainActor (String) -> Void) -> Void)?
    @ObservationIgnored private let addIsAvailable: @MainActor () -> Bool
    @ObservationIgnored private var writing: Task<Void, Never>?
    /// The backend the History row reads and asks through; nil in a preview.
    @ObservationIgnored private var historyBackend: (any ShellBackend)?
    @ObservationIgnored private var historyModels: [String: HistoryEdgeModel] = [:]
    /// The repository the File menu (or the last visit) asked to show; used once the list is loaded.
    @ObservationIgnored private var preferred: String?

    /// - Parameters:
    ///   - service: nil when Plumb's service can't be reached at all (a preview, or no backend).
    ///   - addRepository: runs the Add Repository flow and calls back with the new repository's id.
    init(
        service: (any RepositoriesService)?,
        addRepository: (@MainActor (@escaping @MainActor (String) -> Void) -> Void)? = nil,
        addIsAvailable: @escaping @MainActor () -> Bool = { true }
    ) {
        self.service = service
        self.addRepository = addRepository
        self.addIsAvailable = addIsAvailable
    }

    /// The app's model: the shared Add Repository flow (File > Add Repository…), here selecting the new repository in
    /// this list and opening no window.
    convenience init(backend: (any ShellBackend)?) {
        self.init(
            service: backend.map { ShellRepositoriesService(backend: $0) },
            addRepository: { opened in AddRepositoryCoordinator.shared.begin(from: .settings, opening: opened) },
            addIsAvailable: { AddRepositoryCoordinator.shared.isAvailable }
        )
        historyBackend = backend
    }

    /// How far back this repository's history is read, and the button that reads further; nil without a backend.
    func history(_ repoID: String) -> HistoryEdgeModel? {
        guard let historyBackend else { return nil }
        if let existing = historyModels[repoID] { return existing }
        let made = HistoryEdgeModel(repoID: repoID, backend: historyBackend)
        historyModels[repoID] = made
        return made
    }

    // MARK: What the pane shows

    var selected: RepoRow? { repositories.first { $0.repoID == selection } }
    var canAdd: Bool { addRepository != nil && addIsAvailable() }
    var canManage: Bool { service?.canManage ?? false }

    func row(_ id: String) -> RepoRow? { repositories.first { $0.repoID == id } }

    func value(_ key: String, repoID: String) -> SettingValue? {
        settings[repoID]?.values.first { $0.key == key }
    }

    func string(_ key: String, repoID: String) -> String { value(key, repoID: repoID)?.value.string ?? "" }
    func int(_ key: String, repoID: String) -> Int64 { value(key, repoID: repoID)?.value.int ?? 0 }
    func strings(_ key: String, repoID: String) -> [String] { value(key, repoID: repoID)?.value.strings ?? [] }
    func isLocked(_ key: String, repoID: String) -> Bool { value(key, repoID: repoID)?.locked ?? false }

    /// Why a value can't be changed here, in the words the row shows beside its lock; nil when it can.
    func lockReason(_ key: String, repoID: String) -> LockReason? {
        guard let value = value(key, repoID: repoID), value.locked else { return nil }
        return value.source == .policy ? .organisation : .launch
    }

    enum LockReason: Equatable {
        /// An organisation policy sets it.
        case organisation
        /// A launch option or environment variable of the service sets it.
        case launch
    }

    /// The allowed range of a number setting, from the schema.
    func range(_ key: String) -> ClosedRange<Int64> {
        let lower = schema[key]?.min ?? 1
        return lower ... max(schema[key]?.max ?? 1000, lower)
    }

    static func isPaused(_ row: RepoRow) -> Bool { row.state == .paused }

    // MARK: Loading and following

    /// Loads the list, then follows the service until the pane goes away.
    func run() async {
        await load()
        await follow()
    }

    /// Try Again and Reconnect Now: says "Loading" again, then loads.
    func reload() async {
        if phase != .ready { phase = .loading }
        await load()
    }

    /// Loads the repositories, the schema and the selected repository's settings. A failure shown before stays on
    /// screen until this succeeds (reopening Settings refreshes quietly); `reload` says "Loading" first.
    func load() async {
        guard let service else {
            phase = .failed(.stopped)
            return
        }
        do {
            let rows = try await service.repositories()
            if schema.isEmpty, let keys = try? await service.schema() {
                schema = Dictionary(keys.map { ($0.key, $0) }, uniquingKeysWith: { first, _ in first })
            }
            replace(rows)
            phase = .ready
            if let preferred, row(preferred) != nil {
                selection = preferred
            } else if selection == nil || row(selection ?? "") == nil {
                selection = repositories.first?.repoID
            }
            if let selection { await loadSettings(selection) }
        } catch is CancellationError {
        } catch {
            phase = .failed(ShellError(client: error))
        }
    }

    /// Shows a repository: the one the File menu asked for, or the one clicked in the list.
    func select(_ id: String?) async {
        guard let id, row(id) != nil else { return }
        selection = id
        if renameProblem?.repoID != id { renameProblem = nil }
        if settings[id] == nil { await loadSettings(id) }
    }

    /// Shows `id` once it is listed (File > Manage Repositories… names the window's repository before the pane loads).
    func request(_ id: String) async {
        preferred = id
        if phase == .ready { await select(id) }
    }

    func loadSettings(_ id: String) async {
        guard let service else { return }
        do {
            settings[id] = try await service.settings(repoID: id)
            settingsProblem[id] = nil
        } catch is CancellationError {
        } catch {
            settingsProblem[id] = ShellError(client: error)
        }
    }

    private func follow() async {
        guard let service else { return }
        do {
            for try await change in service.changes() {
                apply(change)
            }
        } catch {
            // The connection's own state is shown elsewhere; the next load answers from the service again.
        }
    }

    func apply(_ change: RepositoriesChange) {
        switch change {
        case let .list(rows):
            replace(rows)
            if row(selection ?? "") == nil { selection = repositories.first?.repoID }
        case let .upserted(updated):
            upsert(updated)
        case let .removed(id):
            dropRow(id)
        case let .settings(state):
            if let id = state.repoID, writing == nil { settings[id] = state }
        }
    }

    // MARK: Add

    /// Runs the Add Repository flow; the new repository appears in the list, selected.
    func add() {
        guard let addRepository, canAdd else { return }
        addRepository { [weak self] id in
            Task { await self?.added(id) }
        }
    }

    func added(_ id: String) async {
        if row(id) == nil, let rows = try? await service?.repositories() { replace(rows) }
        if phase != .ready, row(id) != nil { phase = .ready }
        await select(id)
    }

    // MARK: Rename

    /// The name as the daemon stores it: surrounding spaces trimmed, runs of spaces and line breaks made one space.
    static func cleanName(_ raw: String) -> String {
        raw.split(whereSeparator: { $0.isWhitespace || $0.isNewline }).joined(separator: " ")
    }

    /// Renames the repository (Return or leaving the field). An empty or too-long name is refused here; a failure puts
    /// the old name back and says so, with Try Again.
    func rename(_ id: String, to raw: String) async {
        guard let current = row(id) else { return }
        let name = Self.cleanName(raw)
        if name == current.name {
            renameProblem = nil
            return
        }
        if name.isEmpty {
            renameProblem = RenameProblem(repoID: id, attempted: raw, kind: .empty)
            return
        }
        if name.count > Self.maxNameLength {
            renameProblem = RenameProblem(repoID: id, attempted: raw, kind: .tooLong)
            return
        }
        guard let service else { return }
        renameProblem = nil
        setName(name, of: id)
        do {
            upsert(try await service.rename(repoID: id, to: name))
        } catch is CancellationError {
            setName(current.name, of: id)
        } catch {
            setName(current.name, of: id)
            renameProblem = RenameProblem(repoID: id, attempted: name, kind: .failed(ShellError(client: error)))
        }
    }

    func retryRename() async {
        guard let problem = renameProblem, problem.canTryAgain else { return }
        await rename(problem.repoID, to: problem.attempted)
    }

    func dismissRenameProblem() { renameProblem = nil }

    private func setName(_ name: String, of id: String) {
        guard let i = repositories.firstIndex(where: { $0.repoID == id }) else { return }
        repositories[i].name = name
        sort()
    }

    // MARK: Remove

    func requestRemove(_ id: String) {
        guard let row = row(id), canManage else { return }
        removal = .confirming(row)
    }

    func cancelRemove() { removal = nil }

    /// Removes the repository being confirmed (or tries again after a failure): Plumb stops watching it and deletes
    /// its index and cache. The folder and its files are not touched; judgments are kept. The state turns to
    /// `.removing` at once, so the confirmation closing does not read as Cancel.
    @discardableResult
    func confirmRemove() -> Task<Void, Never>? {
        guard let removal, let service else { return nil }
        if case .removing = removal { return nil }
        let row = removal.row
        self.removal = .removing(row)
        return Task {
            do {
                try await service.remove(repoID: row.repoID)
                self.removal = nil
                self.dropRow(row.repoID)
            } catch is CancellationError {
                self.removal = nil
            } catch {
                self.removal = .failed(row, ShellError(client: error))
            }
        }
    }

    /// The confirmation closed without Remove (Cancel, Esc).
    func confirmationClosed() {
        switch removal {
        case .confirming, .failed: removal = nil
        default: break
        }
    }

    // MARK: Watching and actions

    func setWatching(_ id: String, paused: Bool) async {
        guard let service, let before = row(id) else { return }
        var optimistic = before
        optimistic.state = paused ? .paused : .ready
        upsert(optimistic)
        notes[id] = nil
        do {
            try await service.setWatching(repoID: id, paused: paused)
        } catch is CancellationError {
        } catch {
            if let now = row(id), now.state == optimistic.state { upsert(before) }
            notes[id] = .failed(ShellError(client: error), .watching(paused: paused))
        }
    }

    /// Confidential on or off: on screen at once; a failure puts it back and says so with Try Again.
    func setConfidential(_ id: String, _ on: Bool) async {
        guard let service, let before = row(id) else { return }
        var optimistic = before
        optimistic.confidential = on
        upsert(optimistic)
        notes[id] = nil
        do {
            upsert(try await service.setConfidential(repoID: id, on))
        } catch is CancellationError {
        } catch {
            if let now = row(id), now.confidential == on { upsert(before) }
            notes[id] = .failed(ShellError(client: error), .confidential(on))
        }
    }

    /// Check for Changes Now (fast) or Rebuild Index (deep).
    func reconcile(_ id: String, kind: ReconcileKind) async {
        guard let service else { return }
        notes[id] = kind == .deep ? .rebuilding : .checking
        do {
            try await service.reconcile(repoID: id, kind: kind)
        } catch is CancellationError {
        } catch {
            notes[id] = .failed(ShellError(client: error), .reconcile(kind))
        }
    }

    /// Try Again on the footer's failure line.
    func retry(_ id: String) async {
        guard case let .failed(_, retry) = notes[id] else { return }
        switch retry {
        case let .setting(change): await set(change.key, to: change.value, repoID: id)
        case let .watching(paused): await setWatching(id, paused: paused)
        case let .confidential(on): await setConfidential(id, on)
        case let .reconcile(kind): await reconcile(id, kind: kind)
        }
    }

    // MARK: Indexing settings

    /// Changes one setting: on screen at once, then as the daemon answers. Changes are sent one at a time, each
    /// against the revision the last answer gave. A failure reads the settings again (the old value comes back) and
    /// says so in one line with Try Again.
    func set(_ key: String, to data: SettingData?, repoID id: String) async {
        guard let service, var optimistic = settings[id], !isLocked(key, repoID: id) else { return }
        if let data, let i = optimistic.values.firstIndex(where: { $0.key == key }) {
            optimistic.values[i].value = data
            optimistic.values[i].source = .user
        }
        settings[id] = optimistic
        notes[id] = nil
        let change = SettingChange(key: key, value: data)
        let previous = writing
        let write = Task { [weak self] in
            await previous?.value
            guard let self else { return }
            let revision = self.settings[id]?.revision ?? optimistic.revision
            do {
                let result = try await service.update(repoID: id, change: change, ifRevision: revision)
                self.settings[id] = result.settings
                if !result.reindex.isEmpty { self.notes[id] = .reindexing }
            } catch {
                if let fresh = try? await service.settings(repoID: id) { self.settings[id] = fresh }
                self.notes[id] = .failed(ShellError(client: error), .setting(change))
            }
        }
        writing = write
        await write.value
        if writing == write { writing = nil }
    }

    // MARK: Rows

    private func replace(_ rows: [RepoRow]) {
        repositories = rows
        sort()
    }

    private func upsert(_ row: RepoRow) {
        if let i = repositories.firstIndex(where: { $0.repoID == row.repoID }) {
            repositories[i] = row
        } else {
            repositories.append(row)
        }
        sort()
    }

    /// Takes a repository out of the list; when it was selected, the next one down (or the one above) is selected.
    private func dropRow(_ id: String) {
        guard let index = repositories.firstIndex(where: { $0.repoID == id }) else { return }
        repositories.remove(at: index)
        settings[id] = nil
        notes[id] = nil
        if renameProblem?.repoID == id { renameProblem = nil }
        if removal?.row.repoID == id, case .confirming = removal { removal = nil }
        if selection == id {
            selection = repositories.isEmpty ? nil : repositories[min(index, repositories.count - 1)].repoID
            if let next = selection, settings[next] == nil { Task { await loadSettings(next) } }
        }
    }

    /// By name, as Finder and Safari's Websites list sort.
    private func sort() {
        repositories.sort { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }
}
