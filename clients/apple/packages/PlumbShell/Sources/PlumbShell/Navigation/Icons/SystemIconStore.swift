import Foundation
import Observation

/// One stored icon: the symbol, and whether Plumb picked it or the person did.
public struct SystemIconRecord: Codable, Hashable, Sendable {
    public enum Origin: String, Codable, Sendable {
        /// Plumb picked it from the system's name, folders and summary, once. It is never recomputed behind your back.
        case automatic
        /// The person chose it with Change Icon…
        case chosen
    }

    public var symbol: CuratedSymbol.ID
    public var origin: Origin

    public init(symbol: CuratedSymbol.ID, origin: Origin) {
        self.symbol = symbol
        self.origin = origin
    }
}

/// The JSON file's content: `repos[repositoryID][systemKey]`. `version` is for migrations.
public struct SystemIconFile: Codable, Equatable, Sendable {
    public var version = 1
    public var repos: [String: [String: SystemIconRecord]] = [:]

    public init(repos: [String: [String: SystemIconRecord]] = [:]) {
        self.repos = repos
    }
}

/// Where the icons live. v1 is a JSON file on this Mac (`FileSystemIconPersistence`); it moves to the daemon later if
/// icons need to sync between Macs (no backend field is added now). `save` must not block the caller.
public protocol SystemIconPersisting: Sendable {
    func load() -> SystemIconFile
    func save(_ file: SystemIconFile)
}

/// `<data dir>/shell/system-icons.json`, where the data dir is `$PLUMB_DATA_DIR` (each worktree has its own) or
/// `~/Library/Application Support/Plumb`. Writes happen in order on a background queue and replace the file atomically.
public final class FileSystemIconPersistence: SystemIconPersisting {
    private let url: URL
    private let queue = DispatchQueue(label: "plumb.system-icons.save", qos: .utility)

    public init(url: URL) {
        self.url = url
    }

    public static func standard(environment: [String: String] = ProcessInfo.processInfo.environment) -> FileSystemIconPersistence {
        let data = if let explicit = environment["PLUMB_DATA_DIR"], !explicit.isEmpty {
            URL(fileURLWithPath: explicit, isDirectory: true)
        } else {
            URL.applicationSupportDirectory.appending(path: "Plumb", directoryHint: .isDirectory)
        }
        return FileSystemIconPersistence(url: data.appending(path: "shell/system-icons.json"))
    }

    /// A missing file is an empty store. A file that cannot be read is set aside (`.unreadable`) so the next save does
    /// not destroy it, and icons are picked afresh.
    public func load() -> SystemIconFile {
        guard let data = try? Data(contentsOf: url) else { return SystemIconFile() }
        if let file = try? JSONDecoder().decode(SystemIconFile.self, from: data) { return file }
        try? FileManager.default.removeItem(at: url.appendingPathExtension("unreadable"))
        try? FileManager.default.moveItem(at: url, to: url.appendingPathExtension("unreadable"))
        return SystemIconFile()
    }

    public func save(_ file: SystemIconFile) {
        let url = url
        queue.async {
            let encoder = JSONEncoder()
            encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
            guard let data = try? encoder.encode(file) else { return }
            try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            try? data.write(to: url, options: .atomic)
        }
    }
}

/// Every system's icon, per repository. The first pick is stored, so new systems or new summaries never reshuffle the
/// icons you already see (design/ideas.drill-in-navigation.md §7). Only `useAutomatic` clears a pick.
///
/// How a page uses it: call `assign` when the systems list loads, draw `symbol(forSystem:in:)` beside each name, and
/// attach `changeIconPopover` to "Change Icon…". Reads are cheap (a dictionary lookup) so rows may call them in `body`.
@MainActor @Observable
public final class SystemIconStore {
    private var records: [String: [String: SystemIconRecord]]
    @ObservationIgnored private let persistence: any SystemIconPersisting
    @ObservationIgnored private var pickerReplaced = false
    @ObservationIgnored private var picker: any SystemIconPicking
    @ObservationIgnored private let symbols: [CuratedSymbol]
    @ObservationIgnored private let matcher = KeywordSymbolMatcher()

    public init(
        persistence: any SystemIconPersisting = FileSystemIconPersistence.standard(),
        picker: any SystemIconPicking = KeywordSymbolMatcher(),
        symbols: [CuratedSymbol] = CuratedSymbols.all
    ) {
        self.persistence = persistence
        self.picker = picker
        self.symbols = symbols
        records = persistence.load().repos
    }

    /// Hands icon picking to another picker (the on-device model). Only icons picked from now on are affected.
    /// Asked on every list load, so only the first call counts (a fresh picker would forget it was paused).
    public func usePicker(_ picker: @autoclosure () -> any SystemIconPicking) {
        guard !pickerReplaced else { return }
        pickerReplaced = true
        self.picker = picker()
    }

    // MARK: Reading

    /// The symbol to draw beside the system's name: its stored icon, or the generic system symbol until one is picked.
    public func symbol(forSystem key: String, in repoID: String) -> CuratedSymbol.ID {
        records[repoID]?[key]?.symbol ?? CuratedSymbols.generic
    }

    /// True when the person chose this icon (so "Use Automatic Icon" has something to undo).
    public func isChosen(system key: String, in repoID: String) -> Bool {
        records[repoID]?[key]?.origin == .chosen
    }

    // MARK: Automatic icons

    /// Picks and stores an icon for every system in `systems` that has none yet. Systems that already have one are never
    /// touched. The strongest matches choose first, so when two systems want the same symbol the weaker one takes its
    /// next best and no two systems share a symbol. A system nothing matches keeps the generic symbol and is *not*
    /// stored, so it can still get a fitting icon once its summary arrives.
    public func assign(_ systems: [SystemIconInput], in repoID: String) async {
        let existing = records[repoID] ?? [:]
        var taken = Set(systems.compactMap { existing[$0.key]?.symbol })
        let pending = systems.filter { existing[$0.key] == nil }
        let strength = pending.map { (input: $0, score: matcher.best(for: $0, from: symbols)?.score ?? 0) }
            .sorted { ($0.score, $1.input.key) > ($1.score, $0.input.key) }
        var picked: [(key: String, symbol: CuratedSymbol.ID)] = []
        for entry in strength {
            let available = symbols.filter { !taken.contains($0.id) }
            guard let id = await choosePick(for: entry.input.with(repo: repoID), from: available) else { continue }
            taken.insert(id)
            picked.append((entry.input.key, id))
        }
        // Back on the main actor after the awaits: never overwrite an icon that arrived (or was chosen) meanwhile.
        var changed = false
        for pick in picked where records[repoID]?[pick.key] == nil {
            records[repoID, default: [:]][pick.key] = SystemIconRecord(symbol: pick.symbol, origin: .automatic)
            changed = true
        }
        if changed { save() }
    }

    /// "Use Automatic Icon": forget the stored pick and pick again from the system's current name, folders and summary,
    /// avoiding the symbols its siblings (`among`) already show. Undoable.
    public func useAutomatic(
        for system: SystemIconInput, among systems: [SystemIconInput], in repoID: String, undoManager: UndoManager?
    ) async {
        let others = records[repoID] ?? [:]
        let taken = Set(systems.filter { $0.key != system.key }.compactMap { others[$0.key]?.symbol })
        let available = symbols.filter { !taken.contains($0.id) }
        let id = await choosePick(for: system.with(repo: repoID), from: available)
        replace(
            id.map { SystemIconRecord(symbol: $0, origin: .automatic) }, forSystem: system.key, in: repoID, undoManager: undoManager,
            actionName: SystemIconText.string("icons.automatic.title"))
    }

    // MARK: Choosing

    /// "Change Icon…": the person picked `symbol`. Stored as a choice, never recomputed. Undoable (⌘Z).
    public func choose(_ symbol: CuratedSymbol.ID, forSystem key: String, in repoID: String, undoManager: UndoManager?) {
        guard CuratedSymbols.symbol(symbol) != nil else { return }
        replace(
            SystemIconRecord(symbol: symbol, origin: .chosen), forSystem: key, in: repoID, undoManager: undoManager,
            actionName: SystemIconText.string("icons.action.change"))
    }

    // MARK: Internals

    /// The seam first; the keyword matcher when the seam has nothing (a model that is unavailable changes nothing).
    private func choosePick(for input: SystemIconInput, from available: [CuratedSymbol]) async -> CuratedSymbol.ID? {
        if let id = await picker.pick(input, from: available), available.contains(where: { $0.id == id }) { return id }
        return matcher.best(for: input, from: available)?.symbol.id
    }

    /// Writes `record` (nil removes the stored pick) and registers the way back. Undo calls this again with the old
    /// record, which registers the redo.
    private func replace(
        _ record: SystemIconRecord?, forSystem key: String, in repoID: String, undoManager: UndoManager?, actionName: String
    ) {
        let previous = records[repoID]?[key]
        guard previous != record else { return }
        records[repoID, default: [:]][key] = record
        save()
        guard let undoManager else { return }
        undoManager.registerUndo(withTarget: self) { store in
            MainActor.assumeIsolated {
                store.replace(previous, forSystem: key, in: repoID, undoManager: undoManager, actionName: actionName)
            }
        }
        if !undoManager.isUndoing, !undoManager.isRedoing { undoManager.setActionName(actionName) }
    }

    private func save() {
        persistence.save(SystemIconFile(repos: records))
    }
}

private extension SystemIconInput {
    func with(repo: String) -> SystemIconInput {
        var copy = self
        copy.repoID = repo
        return copy
    }
}
