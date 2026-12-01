import Foundation
import Observation
import PlumbClient

/// What the Thread needs from the text view: the paragraph hits it draws and a way to scroll to one. The macOS reader
/// builds one from its `ReaderTextView` (`ThreadTextTarget(textView:session:)`); tests pass closures.
struct ThreadTextTarget {
    /// Replaces the Thread's hits (an empty list clears them). The text is never touched, so nothing reflows.
    var setHits: @MainActor ([RenderOverlay]) -> Void
    /// Scrolls so the UTF-8 source offset is in view; false when that text is not installed.
    var scrollTo: @MainActor (Int) -> Bool
}

/// What the Thread pane shows, one case per designed state.
enum ThreadContent {
    case loading
    /// The repository's first index is still running: not an error and not "none" (b2-16).
    case indexing(IndexProgress)
    case failed(ReaderError)
    /// The document names no file or symbol the repository has.
    case empty
    /// "This section" is chosen and the reader's section names none.
    case emptySection
    /// The groups to draw (every section, or just the reader's), and whether more pages are still to come.
    case list([ThreadGroup], hasMore: Bool, isLoadingMore: Bool)
}

/// A request for the pane to scroll a group into view. A new `serial` is a new request, so asking for the same
/// group twice scrolls twice.
struct ThreadTrackRequest: Equatable {
    var groupID: String
    var animated: Bool
    var serial: Int
}

/// The Thread pane's state (APP_DESIGN 4.5.9, whole-document reading: decisions/b2-20-thread-whole-doc.md). The pane
/// lists the implementation of the whole document, read with one paged whole-document call, grouped by the document's
/// headings. The section at the reading position only highlights its group and keeps it in view; it never changes
/// what is listed (unless the user picks "This section") and never asks the daemon anything. The reading position is
/// debounced, and the pane follows it only while the user is not working in the pane.
@MainActor
@Observable
final class ThreadModel {
    private(set) var section: ThreadSection = .wholeDocument
    private(set) var selectedRowID: String?
    private(set) var highlight: ThreadHighlight?
    private(set) var trackRequest: ThreadTrackRequest?

    /// All sections (default) or only the reader's; the choice is kept between launches.
    var scope: ThreadScope {
        didSet {
            guard scope != oldValue else { return }
            defaults.set(scope.rawValue, forKey: ThreadScope.defaultsKey)
            if scope == .allSections {
                requestTrack(animated: false, force: true)
            }
        }
    }

    @ObservationIgnored let session: ReaderSession
    @ObservationIgnored var textTarget: ThreadTextTarget?
    @ObservationIgnored private let debounce: Duration
    @ObservationIgnored private let hold: Duration
    @ObservationIgnored private let defaults: UserDefaults
    @ObservationIgnored private var pending: Task<Void, Never>?
    @ObservationIgnored private var paneIsScrolling = false
    @ObservationIgnored private var holdUntil: ContinuousClock.Instant?
    @ObservationIgnored private var trackSerial = 0
    @ObservationIgnored private var rowCache: (key: String, rows: [ThreadRowModel])?

    /// How long the reading position must rest before the Thread follows it.
    static let defaultDebounce: Duration = .milliseconds(300)
    /// How long after the user last worked in the pane (scrolled it, clicked a row) before it follows the reader again.
    static let defaultHold: Duration = .seconds(3)
    /// The most pages read at once for grouping; further pages come from the "Show more" footer.
    static let pageLimit = 20

    init(
        session: ReaderSession,
        textTarget: ThreadTextTarget? = nil,
        debounce: Duration = ThreadModel.defaultDebounce,
        hold: Duration = ThreadModel.defaultHold,
        defaults: UserDefaults = .standard
    ) {
        self.session = session
        self.textTarget = textTarget
        self.debounce = debounce
        self.hold = hold
        self.defaults = defaults
        scope = ThreadScope.stored(in: defaults)
        section = ThreadSection.current(in: session.document, sourceOffset: session.readingSourceOffset)
    }

    // MARK: Following the reading position

    /// The reader's position moved (the session reports it when scrolling stops). Follows after the debounce.
    func readingPositionChanged(sourceOffset: Int) {
        pending?.cancel()
        let wait = debounce
        pending = Task { [weak self] in
            try? await Task.sleep(for: wait)
            guard !Task.isCancelled else { return }
            self?.follow(sourceOffset: sourceOffset)
        }
    }

    /// Settles the highlight on the section of `sourceOffset` right away; a no-op inside the same section. Nothing is
    /// read from the daemon and the selection stays: stepping through paragraphs crosses sections on purpose.
    func follow(sourceOffset: Int) {
        pending?.cancel()
        let next = ThreadSection.current(in: session.document, sourceOffset: sourceOffset)
        guard next != section else { return }
        section = next
        requestTrack(animated: true)
    }

    /// Waits for a debounced move that is already scheduled.
    func settled() async {
        await pending?.value
    }

    // MARK: The user working in the pane

    /// The pane is being scrolled by the user (dragging, swiping, momentum): it must not move under them.
    func paneScrollingChanged(_ scrolling: Bool) {
        paneIsScrolling = scrolling
        if !scrolling {
            holdUntil = ContinuousClock.now + hold
        }
    }

    /// The user clicked, stepped or otherwise used the pane: it keeps still for a moment.
    func noteUserInteraction() {
        holdUntil = ContinuousClock.now + hold
    }

    private var followsReader: Bool {
        guard !paneIsScrolling else { return false }
        guard let holdUntil else { return true }
        return ContinuousClock.now >= holdUntil
    }

    /// Asks the pane to scroll the reader's group into view, unless the user is working in the pane (`force` ignores
    /// that, for choices the user just made, like switching back to "All sections").
    private func requestTrack(animated: Bool, force: Bool = false) {
        guard scope == .allSections, force || followsReader, let id = trackTarget else { return }
        trackSerial += 1
        trackRequest = ThreadTrackRequest(groupID: id, animated: animated, serial: trackSerial)
    }

    // MARK: Rows

    /// The one whole-document read (documents.implementation without an anchor), paged.
    var loader: PagedLoader<ImplementationItem, Void>? {
        session.panels?.implementation(anchor: nil)
    }

    /// What `.task(id:)` keys on: a new document (new panels) reads again. Moving through sections never does.
    var loadKey: String {
        session.panels.map { "\(ObjectIdentifier($0).hashValue)" } ?? ""
    }

    /// The rows of everything loaded so far, built once per page rather than once per redraw.
    var rows: [ThreadRowModel] {
        guard let loader else { return [] }
        let items = loader.items
        let key = "\(ObjectIdentifier(loader).hashValue)|\(items.count)|\(items.first.map { "\($0.path)\($0.symbol ?? "")" } ?? "")|\(items.last.map { "\($0.path)\($0.symbol ?? "")" } ?? "")"
        if let rowCache, rowCache.key == key {
            return rowCache.rows
        }
        let built = items.map(ThreadRowModel.init)
        rowCache = (key, built)
        return built
    }

    var outline: ThreadOutline { ThreadOutline(document: session.document) }

    /// Every group, in document order: the sections that name something, then code no paragraph names.
    var allGroups: [ThreadGroup] {
        ThreadGroup.groups(rows: rows, outline: outline, documentIsComplete: session.document?.isComplete ?? false)
    }

    /// The group of the reader's section.
    var currentGroupID: String {
        section.blockID ?? ThreadOutline.startID
    }

    /// The group to keep in view: the reader's, or when it names nothing the nearest one above it, else the first.
    var trackTarget: String? {
        let groups = allGroups
        guard !groups.isEmpty else { return nil }
        if groups.contains(where: { $0.id == currentGroupID }) {
            return currentGroupID
        }
        let order = outline.entries.map(\.id)
        guard let here = order.firstIndex(of: currentGroupID) else { return groups.first?.id }
        let before = groups.last { group in
            order.firstIndex(of: group.id).map { $0 < here } ?? false
        }
        return (before ?? groups.first)?.id
    }

    /// The title of the reader's section for the header ("This section" mode).
    var currentTitle: String {
        let outline = outline
        guard let entry = outline.entries.first(where: { $0.id == currentGroupID }) else {
            return ThreadText.string("pane.wholeDocument", "Whole document")
        }
        return outline.title(of: entry)
    }

    var content: ThreadContent {
        guard let loader else { return .loading }
        if let progress = loader.indexingProgress {
            return .indexing(progress)
        }
        if let error = loader.error {
            return .failed(error)
        }
        guard loader.hasLoaded else { return .loading }
        let all = allGroups
        let shown = scope == .allSections ? all : all.filter { $0.id == currentGroupID }
        if shown.isEmpty {
            if loader.hasMore {
                return .loading
            }
            return all.isEmpty ? .empty : .emptySection
        }
        return .list(shown, hasMore: loader.hasMore, isLoadingMore: loader.isLoading)
    }

    /// The section filter only means something once there is a list (or the filter is why it is empty).
    var canFilter: Bool {
        switch content {
        case .list, .emptySection: true
        default: false
        }
    }

    /// Reads the first page, then the rest (up to `pageLimit` pages) so the groups are complete: still one paged
    /// whole-document read, never a read per section.
    func load() async {
        guard let loader else { return }
        await loader.load()
        var pages = 1
        while loader.hasMore, loader.error == nil, !Task.isCancelled, pages < Self.pageLimit {
            await loader.loadMore()
            pages += 1
        }
        requestTrack(animated: false, force: true)
    }

    func loadMore() {
        let loader = loader
        Task { await loader?.loadMore() }
    }

    func retry() {
        Task { await reload() }
    }

    /// Forgets the rows and reads the first page again.
    func reload() async {
        await loader?.reload()
    }

    // MARK: Selection

    /// Selects a row (again: deselects) and, when paragraphs discuss it, highlights them and scrolls to the first one
    /// in the row's own section (the first in the document when the row is not grouped).
    func select(_ row: ThreadRowModel) {
        noteUserInteraction()
        if selectedRowID == row.listID {
            clearSelection()
            return
        }
        selectedRowID = row.listID
        highlight = ThreadHighlight(row: row, document: session.document)
        if let here = row.groupBlockIDs, let first = highlight?.hits.firstIndex(where: { here.contains($0.blockID) }) {
            highlight?.current = first
        }
        publish(scroll: true)
    }

    func clearSelection() {
        guard selectedRowID != nil || highlight != nil else { return }
        selectedRowID = nil
        highlight = nil
        textTarget?.setHits([])
    }

    /// Steps to the next (+1) or previous (-1) paragraph that discusses the selection, wrapping around.
    func step(_ delta: Int) {
        guard highlight != nil else { return }
        noteUserInteraction()
        highlight?.step(delta)
        publish(scroll: true)
    }

    private func publish(scroll: Bool) {
        guard let highlight else {
            textTarget?.setHits([])
            return
        }
        textTarget?.setHits(highlight.overlays)
        if scroll {
            _ = textTarget?.scrollTo(highlight.sourceOffset)
        }
    }
}
