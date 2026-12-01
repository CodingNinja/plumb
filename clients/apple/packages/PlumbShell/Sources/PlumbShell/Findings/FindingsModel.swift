import Foundation
import Observation
import PlumbClient
import PlumbCore
import PlumbRender

/// What the menu bar's Edit and Judge items ask of the Safe to archive list (and of Findings for the document-level
/// action). `ShellCommands` reaches it through the focused `TriageTarget`.
@MainActor
protocol FindingsCommandTarget: AnyObject {
    var canCopyArchiveCommands: Bool { get }
    func copyArchiveCommands()
    var canMarkDocumentsHistorical: Bool { get }
    func markDocumentsHistorical()
}

/// A one-line message under the list: what just happened, or why nothing did.
enum FindingsNotice: Equatable, Sendable {
    case fixCopied
    /// The copied prompt was drafted by on-device AI (a hypothesis); the person should read it before using it.
    case fixDraftCopied
    case archiveCommandsCopied(count: Int)
    case archivePromptCopied(count: Int)
    case markedHistorical(count: Int)
    case evidenceChanged
    /// A judgment the daemon did not take; Try Again sends it again (b2-51, the same notice and words as Today).
    case couldNotSave
    case failed(ShellError)

    var text: LocalizedStringResource {
        switch self {
        case .fixCopied: ShellText.findings("findings.notice.fixCopied", plain: "findings.plain.notice.fixCopied")
        case .fixDraftCopied: AIJudgingText.string("aij.notice.fixDraftCopied")
        case let .archiveCommandsCopied(count): ShellText.findings("findings.notice.archiveCommandsCopied \(count)")
        case let .archivePromptCopied(count): ShellText.findings("findings.notice.archivePromptCopied \(count)")
        case let .markedHistorical(count): ShellText.findings("findings.notice.markedHistorical \(count)")
        case .evidenceChanged: ShellText.findings("findings.notice.evidenceChanged")
        case .couldNotSave: ShellText.screen("screen.judgment.could_not_save")
        case let .failed(error): error.copy
        }
    }
}

/// A judgment that could not be saved: the same answer for the items that did not take it.
struct FailedFindingJudgment: Equatable {
    var judgment: FindingJudgment
    var ids: [String]
    var extent: JudgmentExtent
    var reason: String?
}

/// The model behind the Findings screen, the Safe to archive screen and the Problems list of Agent Context
/// (APP_DESIGN 4.5.15, 4.5.16, 4.5.10): the rows of a `FindingsFeed`, the filters, the groups, the selection and the
/// detail of the selected finding, and every judgment. It is the `TriageTarget` of the screen, so the Judge menu, the
/// Edit menu's Copy Fix Prompt and the context menus all end in `perform`. Filtering and grouping run here, when rows
/// or filters change, never in a view body.
@MainActor
@Observable
final class FindingsModel: TriageTarget, TriageNavigating, FindingsCommandTarget {
    enum Mode: Hashable, Sendable {
        case all, safeToArchive
        /// The Problems list of Agent Context: findings of the instructions and agent categories.
        case agentContext
    }

    enum DetailPhase: Equatable, Sendable {
        case idle
        case loading(String)
        case ready(String)
        case failed(String, ShellError)
    }

    enum ClutterPhase: Equatable, Sendable {
        case counting
        case ready(RootClutter)
        case unavailable
    }

    static var agentCategories: Set<FindingCategory> { [.instructions, .agent] }

    /// What the screen is made for: everything, or the Problems list of Agent Context.
    private let baseMode: Mode
    let scope: Scope
    let feed: FindingsFeed
    let documentOpening: DocumentOpening?

    // MARK: Filters

    /// The states shown ("Open" by default); the daemon filters on them.
    var stateChoices: Set<FindingsStateChoice> = [.open] {
        didSet {
            if stateChoices.isEmpty { stateChoices = [.open] }
            guard stateChoices != oldValue else { return }
            pushQuery()
        }
    }
    /// Severities shown; empty is every severity (the daemon filters on them).
    var severities: Set<WireSeverity> = [] {
        didSet { if severities != oldValue { pushQuery() } }
    }
    /// The lens of the Findings page (All, Safe to archive, Conflicts, Agent files); unused by Agent Context.
    var lens: FindingsLens = .all {
        didSet {
            guard lens != oldValue else { return }
            selection = []
            rebuild()
        }
    }
    var basis: WireBasis? { didSet { if basis != oldValue { rebuild() } } }
    var category: FindingCategory? { didSet { if category != oldValue { rebuild() } } }
    var searchText = "" { didSet { if searchText != oldValue { rebuild() } } }

    // MARK: Derived (rebuilt when rows or client filters change)

    private(set) var sections: [FindingSection] = []
    private(set) var visibleCount = 0
    /// The visible rows in display order (the sections flattened), for lists that draw them without sections.
    private(set) var rows: [FindingRow] = []
    private(set) var presentCategories: [FindingCategory] = []
    private(set) var presentBases: [WireBasis] = []
    /// How many loaded findings each lens holds (the capsules' VoiceOver counts and the page subtitle).
    private(set) var lensCounts: [FindingsLens: Int] = [:]
    /// The counts are of the findings loaded so far: more are still to come, so they can be lower than the sidebar's.
    var countsArePartial: Bool { feed.nextCursor != nil || feed.phase != .ready }
    /// The open findings of each lens, told apart: confirmed ones need a look, suspected ones are only possible.
    private(set) var lensSplit: (needsALook: [FindingsLens: Int], possible: [FindingsLens: Int]) = ([:], [:])
    @ObservationIgnored private(set) var flatIDs: [String] = []
    @ObservationIgnored private var index: [String: FindingRow] = [:]

    // MARK: Selection and detail

    var selection: Set<String> = [] {
        didSet { if selection != oldValue { selectionChanged() } }
    }
    var details: [String: FindingDetail] = [:]
    private(set) var detailPhase: DetailPhase = .idle
    /// "Why?" is open in the detail pane.
    var showsWhy = false
    private(set) var clutter: ClutterPhase = .counting

    // MARK: Prompts and notices

    var reasonPrompt: ReasonPrompt?
    private(set) var notice: FindingsNotice?
    /// What "Couldn't save your answer" would send again.
    @ObservationIgnored var failedJudgment: FailedFindingJudgment?

    /// Every judgment the daemon applied, in order (one consumer: the undo stack).
    let records: AsyncStream<TriageRecord>

    @ObservationIgnored let backend: any ShellBackend
    /// What on-device AI said about the findings shown (duplicate and contradiction readings, drafted prompts).
    @ObservationIgnored let ai: AIJudgingStore
    @ObservationIgnored let clock: any PlumbClock
    @ObservationIgnored let writeMeta: WriteMetaFactory
    @ObservationIgnored let pasteboard: TriagePasteboard
    @ObservationIgnored let recordSink: AsyncStream<TriageRecord>.Continuation
    @ObservationIgnored var tail: Task<Void, Never>?
    @ObservationIgnored private var detailTask: Task<Void, Never>?
    @ObservationIgnored private var clutterTask: Task<Void, Never>?
    @ObservationIgnored private var noticeTask: Task<Void, Never>?
    @ObservationIgnored private var clutterLoaded = false
    @ObservationIgnored private let rebuilder = SearchRebuilder()

    init(
        mode: Mode,
        lens: FindingsLens = .all,
        scope: Scope,
        environment: ShellEnvironment,
        pasteboard: TriagePasteboard = .general,
        retryClock: any Clock<Duration> = ContinuousClock()
    ) {
        baseMode = mode == .agentContext ? .agentContext : .all
        self.lens = mode == .safeToArchive ? .safeToArchive : lens
        self.scope = scope
        backend = environment.backend
        ai = AIJudgingStore(source: environment.backend.aiClient, repoID: scope.repoID)
        clock = environment.clock
        writeMeta = environment.writeMeta
        documentOpening = environment.documentOpening
        self.pasteboard = pasteboard
        feed = FindingsFeed(scope: scope, backend: environment.backend, query: .init(states: FindingsStateChoice.open.states, severities: []), retryClock: retryClock)
        let stream = AsyncStream<TriageRecord>.makeStream()
        records = stream.stream
        recordSink = stream.continuation
        feed.onChange = { [weak self] in self?.rebuild() }
    }

    isolated deinit {
        detailTask?.cancel()
        clutterTask?.cancel()
        noticeTask?.cancel()
        recordSink.finish()
    }

    /// What the list shows: the Problems list of Agent Context, Safe to archive (its groups and actions), or findings.
    var mode: Mode {
        if baseMode == .agentContext { return .agentContext }
        return lens == .safeToArchive ? .safeToArchive : .all
    }

    func start() {
        feed.start()
    }

    func stop() {
        feed.stop()
        detailTask?.cancel()
        clutterTask?.cancel()
    }

    /// Reads everything again (after an undo, a redo or a judgment that touched other findings).
    func reload() {
        feed.reload()
        clutterLoaded = false
    }

    var repoID: String { scope.repoID }
    var hasClientFilters: Bool { basis != nil || category != nil || !searchText.isEmpty }
    var hasFilters: Bool { hasClientFilters || stateChoices != [.open] || !severities.isEmpty }

    func clearFilters() {
        stateChoices = [.open]
        severities = []
        basis = nil
        category = nil
        searchText = ""
    }

    private func pushQuery() {
        let states = FindingsStateChoice.allCases.filter { stateChoices.contains($0) }.flatMap(\.states)
        feed.query = FindingsFeed.Query(states: states, severities: severities.sorted { $0.rawValue < $1.rawValue })
    }

    // MARK: Rebuild

    /// Groups and words the list again after the profile's wording changes (the headings are worked out when the list is
    /// arranged, so they would otherwise keep the old words until the next change of rows).
    func rewordSections() { rebuild() }

    private func rebuild() {
        var rows = feed.rows
        if mode == .agentContext { rows = rows.filter { Self.agentCategories.contains($0.category) } }
        index = Dictionary(rows.map { ($0.findingID, $0) }, uniquingKeysWith: { first, _ in first })
        presentCategories = Self.distinct(rows.map(\.category)).sorted {
            (FindingsWords.categoryOrder.firstIndex(of: $0.rawValue) ?? 99) < (FindingsWords.categoryOrder.firstIndex(of: $1.rawValue) ?? 99)
        }
        presentBases = WireBasis.allKnown.filter { basis in rows.contains { $0.basis == basis } }
        let (mode, lens, category, basis, text) = (mode, lens, category, basis, searchText)
        let filtered = rows
        rebuilder.run(
            count: filtered.count,
            compute: { (Self.arrange(filtered, mode: mode, category: category, basis: basis, text: text, lens: lens), FindingsLens.counts(of: filtered), FindingsLens.splitCounts(of: filtered)) },
            publish: { [weak self] result in
                self?.lensCounts = result.1
                self?.lensSplit = result.2
                self?.apply(result.0)
            }
        )
    }

    /// The search, the filters and the grouping: pure, so a big list runs it off the main thread (b2-34).
    nonisolated static func arrange(
        _ rows: [FindingRow], mode: Mode, category: FindingCategory?, basis: WireBasis?, text: String, lens: FindingsLens = .all
    ) -> [FindingSection] {
        let inLens = mode == .all && lens != .all ? rows.filter(lens.contains) : rows
        let shown = mode == .safeToArchive ? rows : FindingsGrouping.filter(inLens, category: category, basis: basis, text: text)
        switch mode {
        case .safeToArchive: return FindingsGrouping.archive(FindingsGrouping.filter(shown, category: nil, basis: nil, text: text))
        case .all, .agentContext: return FindingsGrouping.byCategory(shown)
        }
    }

    private func apply(_ sections: [FindingSection]) {
        self.sections = sections
        flatIDs = sections.flatMap { $0.rows.map(\.findingID) }
        visibleCount = flatIDs.count
        rows = sections.flatMap(\.rows)
        let kept = selection.intersection(index.keys)
        if kept != selection { selection = kept }
        if mode == .safeToArchive, !clutterLoaded, feed.phase == .ready {
            clutterLoaded = true
            loadClutter()
        }
    }

    /// Waits for the rebuild asked for last (tests).
    func settled() async { await rebuilder.settled() }

    private static func distinct<T: Hashable>(_ values: [T]) -> [T] {
        var seen = Set<T>()
        return values.filter { seen.insert($0).inserted }
    }

    // MARK: Reading

    func row(_ id: String) -> FindingRow? { index[id] }

    var selectedRows: [FindingRow] { flatIDs.filter(selection.contains).compactMap { index[$0] } }
    var singleSelected: FindingRow? { selection.count == 1 ? selection.first.flatMap { index[$0] } : nil }
    var selectedDetail: FindingDetail? { singleSelected.flatMap { details[$0.findingID] } }

    func openRequest(for row: FindingRow) -> DocumentOpening.Request? {
        guard let subject = row.subject else { return nil }
        return DocumentOpening.Request(
            repoID: repoID, docUID: subject.docUID, path: subject.path, evidence: row.line.map { EvidenceTarget(lineStart: Int($0)) }
        )
    }

    // MARK: Selection

    private func selectionChanged() {
        showsWhy = false
        detailTask?.cancel()
        guard let row = singleSelected else {
            detailPhase = .idle
            return
        }
        if details[row.findingID] != nil {
            detailPhase = .ready(row.findingID)
            return
        }
        detailPhase = .loading(row.findingID)
        detailTask = Task { [weak self] in await self?.fetchDetail(row.findingID) }
    }

    @discardableResult
    func fetchDetail(_ id: String) async -> FindingDetail? {
        do {
            let detail = try await backend.findingsGet(FindingsGetParams(findingID: id, meta: writeMeta.read()))
            details[id] = detail
            if singleSelected?.findingID == id { detailPhase = .ready(id) }
            return detail
        } catch is CancellationError {
            return nil
        } catch {
            if singleSelected?.findingID == id { detailPhase = .failed(id, ShellError(client: error)) }
            return nil
        }
    }

    func retryDetail() {
        guard let row = singleSelected else { return }
        detailPhase = .loading(row.findingID)
        detailTask = Task { [weak self] in await self?.fetchDetail(row.findingID) }
    }

    /// Selects every row of a section (Select All of a kind).
    func selectAll(in section: FindingSection) {
        selection = Set(section.rows.map(\.findingID))
    }

    func selectAllVisible() {
        selection = Set(flatIDs)
    }

    // MARK: Notices

    func show(_ notice: FindingsNotice) {
        self.notice = notice
        noticeTask?.cancel()
        // A notice with Try Again stays until the person answers it, as on Today.
        if notice == .couldNotSave { return }
        noticeTask = Task { [weak self] in
            try? await ContinuousClock().sleep(for: .seconds(5))
            guard !Task.isCancelled else { return }
            self?.notice = nil
        }
    }

    func dismissNotice() {
        if notice == .couldNotSave { failedJudgment = nil }
        notice = nil
        noticeTask?.cancel()
    }

    // MARK: Root clutter

    private func loadClutter() {
        clutterTask?.cancel()
        clutterTask = Task { [weak self] in
            guard let self else { return }
            do {
                let page = try await backend.documentsList(DocumentsListParams(scope: scope, limit: 200))
                let artifacts = Set(feed.rows.filter { ArchiveKind(ruleID: $0.ruleID) == .sessionArtifacts }.compactMap { $0.subject?.path })
                clutter = .ready(RootClutter(documents: page.items, artifactPaths: artifacts))
            } catch is CancellationError {
                return
            } catch {
                clutter = .unavailable
            }
        }
    }

    // MARK: TriageNavigating

    var canShowWhy: Bool { singleSelected != nil }
    var canMoveNext: Bool { nextID(after: selection) != nil }
    var canMovePrevious: Bool { previousID(before: selection) != nil }

    func showWhy() {
        guard canShowWhy else { return }
        showsWhy.toggle()
    }

    func moveNext() {
        if let id = nextID(after: selection) ?? (selection.isEmpty ? flatIDs.first : nil) { selection = [id] }
    }

    func movePrevious() {
        if let id = previousID(before: selection) { selection = [id] }
    }

    /// The row below the last selected one.
    func nextID(after ids: Set<String>) -> String? {
        guard let last = flatIDs.lastIndex(where: ids.contains), flatIDs.indices.contains(last + 1) else { return nil }
        return flatIDs[last + 1]
    }

    func previousID(before ids: Set<String>) -> String? {
        guard let first = flatIDs.firstIndex(where: ids.contains), first > 0 else { return nil }
        return flatIDs[first - 1]
    }
}
