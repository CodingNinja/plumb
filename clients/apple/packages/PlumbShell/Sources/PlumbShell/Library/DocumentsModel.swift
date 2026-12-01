import Foundation
import Observation
import PlumbClient

/// The Documents list of one repository scope (APP_DESIGN 4.5.8, list mode): `documents.list` walked to the end,
/// then the `documents.list` topic (snapshot, then `document.listed` and `document.removed` deltas; a `.reset`
/// keeps what is shown until the fresh snapshot replaces it). It shows what the daemon sends and invents nothing:
/// the engine columns are absent on a row until an engine has filled them.
@MainActor
@Observable
public final class DocumentsModel {
    public enum Phase: Equatable, Sendable {
        case loading
        case ready
        case failed(ShellError)
    }

    public let scope: Scope
    public internal(set) var phase: Phase = .loading
    /// Every document in path order.
    public internal(set) var rows: [DocumentRow] = [] {
        didSet { rowsChanged() }
    }

    /// What the three views show: sorted, grouped or as a folder outline, built off the main thread for `options`.
    public internal(set) var layout = DocumentsLayout.empty
    /// What the layout is arranged for. The screen writes it from the window's stored choice.
    public internal(set) var options = DocumentsViewOptions()
    /// What the search field says (b2-34): the layout is rebuilt, off the main thread, for documents that match every word.
    public var searchText = "" {
        didSet {
            guard searchText != oldValue else { return }
            // A pause after the last keystroke folds typing into one rebuild.
            scheduleLayout(folding: true)
        }
    }

    /// The moment ages and "Today" are measured from.
    @ObservationIgnored var now = Date()

    /// The daemon's own count of what it has read so far, while it still indexes this repository (from the last
    /// `documents.list` answer's meta and the live index progress). Nil when the index is complete.
    public internal(set) var indexing: IndexProgress?
    /// True while the first answer is being waited for because the daemon is still on its first index.
    public internal(set) var isWaitingForFirstIndex = false
    /// True from a `.reset` until the next snapshot: what is shown may be behind.
    public internal(set) var isStale = false

    @ObservationIgnored let backend: any ShellBackend
    @ObservationIgnored var task: Task<Void, Never>?
    @ObservationIgnored var indexTask: Task<Void, Never>?
    @ObservationIgnored var loadedMeta: ResultMeta?
    @ObservationIgnored var awaitingSnapshot = false
    /// The path each document was last placed at, so one listed event finds its row without a scan.
    @ObservationIgnored private var pathByUID: [String: String] = [:]

    /// How many times a failed first load is repeated, `retryDelay` apart, before the screen shows the error: a
    /// repository the daemon is still indexing answers `not_found` until its first index is done, and the screen
    /// should keep saying "Loading" meanwhile (Retry stays the user's action after that).
    public static let automaticRetries = 8

    /// The pause between automatic retries.
    public static let retryDelay: Duration = .seconds(2)

    @ObservationIgnored let retryClock: any Clock<Duration>

    public init(scope: Scope, backend: any ShellBackend, retryClock: any Clock<Duration> = ContinuousClock()) {
        self.scope = scope
        self.backend = backend
        self.retryClock = retryClock
    }

    isolated deinit {
        task?.cancel()
        indexTask?.cancel()
        layoutTask?.cancel()
    }

    /// True when some row carries an engine column, so the table shows those columns (and none before that).
    public var hasEngineColumns: Bool { rows.contains { $0.hasEngineValue } }

    /// Beyond this many documents a burst of `document.listed` events (an index run) is folded into one arrangement.
    static let immediateRebuildLimit = 400
    /// The pause that folds such a burst.
    static let rebuildDelay: Duration = .milliseconds(100)

    @ObservationIgnored var layoutTask: Task<Void, Never>?
    @ObservationIgnored private var layoutGeneration = 0

    private func rowsChanged() {
        scheduleLayout(folding: rows.count > Self.immediateRebuildLimit)
    }

    /// Changes how the documents are arranged; the layout follows a moment later, off the main thread.
    public func setOptions(_ new: DocumentsViewOptions, now: Date? = nil) {
        if let now { self.now = now }
        guard new != options else { return }
        options = new
        scheduleLayout(folding: false)
    }

    private func scheduleLayout(folding: Bool) {
        layoutTask?.cancel()
        layoutTask = Task { [weak self] in
            if folding { try? await Task.sleep(for: Self.rebuildDelay) }
            guard !Task.isCancelled else { return }
            await self?.arrange()
        }
    }

    /// Sorts, groups and builds the outline of `rows` for `options` on a background task and publishes the result
    /// unless something newer was asked for meanwhile.
    func arrange() async {
        layoutGeneration += 1
        let generation = layoutGeneration
        let rows = rows
        let options = options
        let now = now
        let search = SearchQuery(searchText)
        let built = await Task.detached(priority: .userInitiated) {
            DocumentsLayoutBuilder.build(rows: rows, options: options, now: now, search: search)
        }.value
        guard generation == layoutGeneration, !Task.isCancelled else { return }
        layout = built
    }

    /// Waits for the arrangement asked for last (tests, and a bulk load that must not show a stale layout).
    func settled() async {
        await layoutTask?.value
    }

    // MARK: Lifecycle

    /// Starts loading and following the list; safe to call twice.
    public func start() {
        guard task == nil else { return }
        task = Task { [weak self] in
            await self?.run()
        }
        indexTask = Task { [weak self] in
            await self?.followIndex()
        }
    }

    public func stop() {
        task?.cancel()
        task = nil
        indexTask?.cancel()
        indexTask = nil
    }

    /// The daemon finishing an index run for this repository (the first one, or after changes) changes what the list
    /// holds without a `document.listed` for each row, so the list is read again.
    func followIndex() async {
        do {
            for try await update in backend.subscribe(.indexProgress(repoID: scope.repoID)) {
                guard case let .event(event) = update else { continue }
                switch event {
                case let .indexProgressV1(progress) where progress.repoID == scope.repoID:
                    indexing = progress
                case let .indexIdleV1(idle) where idle.repoID == scope.repoID:
                    indexing = nil
                    if phase == .ready { try? await load() }
                default:
                    break
                }
            }
        } catch {}
    }

    /// Retry after a failure: loads again from the start.
    public func retry() {
        stop()
        phase = .loading
        start()
    }

    func run() async {
        var failures = 0
        while true {
            do {
                try await load()
                break
            } catch is CancellationError {
                return
            } catch {
                // A repository still on its first index answers `indexing`: not a failure, so the screen keeps
                // waiting quietly instead of running out of retries (b2-16).
                if ShellError(client: error).plumbCode != .indexing {
                    failures += 1
                    isWaitingForFirstIndex = false
                } else {
                    isWaitingForFirstIndex = true
                }
                guard failures <= Self.automaticRetries else {
                    phase = .failed(ShellError(client: error))
                    break
                }
                do { try await retryClock.sleep(for: Self.retryDelay) } catch { return }
            }
        }
        do {
            for try await update in backend.subscribe(.documentsList(scope)) {
                await handle(update)
            }
        } catch is CancellationError {
            return
        } catch {
            if phase != .ready {
                phase = .failed(ShellError(client: error))
            }
        }
    }

    /// `documents.list`, every page; replaces what is shown.
    func load() async throws {
        let result = try await backend.documentsList(DocumentsListParams(scope: scope))
        rows = Self.ordered(result.items)
        reindex()
        layoutTask?.cancel()
        await arrange()
        loadedMeta = result.meta
        indexing = result.meta.indexing
        isWaitingForFirstIndex = false
        phase = .ready
    }

    func handle(_ update: ShellTopicUpdate) async {
        switch update {
        case let .snapshot(snapshot):
            guard case let .documentsList(fresh) = snapshot else { return }
            awaitingSnapshot = false
            isStale = false
            if phase == .ready, fresh.meta == loadedMeta {
                return
            }
            if fresh.nextCursor == nil {
                rows = Self.ordered(fresh.items)
                reindex()
                layoutTask?.cancel()
                await arrange()
                loadedMeta = fresh.meta
                indexing = fresh.meta.indexing
                phase = .ready
            } else {
                do {
                    try await load()
                } catch is CancellationError {
                    return
                } catch where phase != .ready {
                    phase = .failed(ShellError(client: error))
                } catch {}
            }
        case let .event(data):
            guard !awaitingSnapshot else { return }
            apply(data)
        case .reset:
            awaitingSnapshot = true
            isStale = true
        }
    }

    func apply(_ data: EventData) {
        switch data {
        case let .documentListedV1(row):
            upsert(row)
        case let .documentRemovedV1(removed):
            if let index = index(of: removed.docUID) { rows.remove(at: index) }
            pathByUID[removed.docUID] = nil
        default:
            break
        }
    }

    /// Puts a listed document in its place by path (a binary search, DOC-03): an index run announces every document, so
    /// a scan and a full re-sort per event would grow with the square of the repository.
    func upsert(_ row: DocumentRow) {
        let existing = index(of: row.docUID)
        pathByUID[row.docUID] = row.path
        if let index = existing {
            if rows[index].path == row.path {
                rows[index] = row
                return
            }
            rows.remove(at: index)
        }
        rows.insert(row, at: insertionPoint(for: row.path))
    }

    private func reindex() {
        pathByUID = Dictionary(rows.map { ($0.docUID, $0.path) }, uniquingKeysWith: { _, last in last })
    }

    /// Where a path goes: the first row that does not sort before it.
    func insertionPoint(for path: String) -> Int {
        var low = 0
        var high = rows.count
        while low < high {
            let mid = (low + high) / 2
            if rows[mid].path.localizedStandardCompare(path) == .orderedAscending { low = mid + 1 } else { high = mid }
        }
        return low
    }

    /// The position of a document, found by the path it was last seen at; a linear scan only when it moved.
    private func index(of docUID: String) -> Int? {
        if let known = pathByUID[docUID] {
            var index = insertionPoint(for: known)
            while index < rows.count, rows[index].path == known {
                if rows[index].docUID == docUID { return index }
                index += 1
            }
        }
        return rows.firstIndex { $0.docUID == docUID }
    }

    /// What opening a row in the reader asks of the host; nil when the document is no longer in the list.
    func openRequest(for docUID: String) -> DocumentOpening.Request? {
        rows.first { $0.docUID == docUID }.map {
            DocumentOpening.Request(repoID: scope.repoID, docUID: $0.docUID, path: $0.path)
        }
    }

    static func ordered(_ rows: [DocumentRow]) -> [DocumentRow] {
        rows.sorted { $0.path.localizedStandardCompare($1.path) == .orderedAscending }
    }
}

/// `DocumentRow` under a name that stays unambiguous in files that also import PlumbDesign (which has a row view).
public typealias WireDocumentRow = DocumentRow

extension DocumentRow: @retroactive Identifiable {
    public var id: String { docUID }

    /// True when an engine has filled at least one of the four engine columns (absent and `unknown` both mean not
    /// computed).
    var hasEngineValue: Bool {
        (intent.map { $0 != .unknown } ?? false)
            || (authority.map { $0 != .unknown } ?? false)
            || (freshness.map { $0 != .unknown } ?? false)
            || (validity.map { $0 != .unknown } ?? false)
    }

    /// The open string a client shows for an engine value: nothing for absent or `unknown`.
    static func engineText(_ raw: String?) -> String {
        guard let raw, raw != "unknown" else { return "" }
        return raw.replacingOccurrences(of: "_", with: " ")
    }

    var intentText: String { Self.engineText(intent?.rawValue) }
    /// The intent's name for the table ("Design proposal"); empty until classified.
    var intentTitle: String { intent == nil || intent == .unknown ? "" : DocumentIntents.title(intent) }
    var authorityText: String { Self.engineText(authority?.rawValue) }
    var freshnessText: String { Self.engineText(freshness?.rawValue) }
    var validityText: String { Self.engineText(validity?.rawValue) }
    var authorText: String { lastAuthor?.name ?? "" }
    /// Sort key of the Changed column: an uncommitted new file has no date and sorts as the oldest.
    var changedSortKey: Date { lastChangedAt ?? .distantPast }
    /// Position of the intent in the section order; documents not classified yet come last.
    var intentRank: Int { DocumentIntents.rank(intent) }
    /// Stale, or with evidence that is broken or doubted: what the header counts as "need a look" (the shared health words).
    var needsAttention: Bool {
        freshness?.rawValue == "stale" || validity?.rawValue == "evidence_broken" || validity?.rawValue == "suspected_inaccurate"
    }
    /// 0 source of truth ... 5 superseded, 6 not labelled yet.
    var trustRank: Int { Self.trustOrder.firstIndex(of: authority?.rawValue ?? "") ?? Self.trustOrder.count }
    /// 0 fresh, 1 drifting, 2 stale, 3 exempt, 4 not checked yet.
    var freshnessRank: Int { Self.freshnessOrder.firstIndex(of: freshness?.rawValue ?? "") ?? Self.freshnessOrder.count }
    static let trustOrder = ["source_of_truth", "current", "proposal", "working_notes", "historical", "superseded"]
    static let freshnessOrder = ["fresh", "drifting", "stale", "exempt"]
    /// Sort key of the Words column: a document not read yet sorts first.
    var wordsSortKey: Int64 { words ?? -1 }
}
