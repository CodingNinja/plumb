import CoreGraphics
import Foundation
import Observation
import PlumbClient

/// The model behind one open document in the reader (APP_DESIGN 4.5.9, 4.5.24, 8.5). It opens a document, follows
/// its render pages and overlays, lives on documents.detail, and keeps the reading surface still: content, overlay
/// and banner changes that arrive in the background are STAGED and applied only when the view calls
/// `commitPendingUpdates()` at a scroll stop (APP_DESIGN 5.9: background work never reflows the reading surface).
/// Pages after the first are appended below what is on screen, so they apply at once.
///
/// Observation only (no Combine). Time comes from the injected `ReaderClock` (S14); wire types and errors come from
/// the injected `ReaderBackend`; building from render pages is `RenderBuilding`'s (m6b-04's RenderService).
@MainActor
@Observable
public final class ReaderSession {

    // MARK: What the views read

    public private(set) var state: ReaderState = .idle
    /// The gutter of the text view that shows this session (set when the view is made; the window's pin commands use it).
    @ObservationIgnored public weak var attachedGutter: ReaderGutter?
    public private(set) var target: ReaderTarget?
    /// documents.get: header, clocks, banners, provenance, tab counts. Header and clocks refresh at once; anything
    /// that changes the reading surface (banners, content, empty, mode limit, read problem) is staged.
    public internal(set) var detail: DocumentDetail?
    /// The built document: appears with the first page, grows with the next ones.
    public private(set) var document: RenderDocument? {
        didSet { updateCodeAnchors() }
    }

    /// Every overlay of the displayed content, before the lens and AI filters (`visibleOverlays`).
    public internal(set) var overlays: [RenderOverlay] = [] {
        didSet { updateCodeAnchors() }
    }
    public private(set) var overlaysError: ReaderError?
    /// The overlays of the displayed content have arrived (even if there are none). The header sentence says "Checking…"
    /// until then and never claims a page is up to date before its statements are known (pp-10).
    public internal(set) var overlaysReady = false
    /// Increments when something asks to see the statements that may no longer be true (a menu item or shortcut): the
    /// header opens its list. A counter, not a flag, so each request is seen once.
    public internal(set) var statementsRequest = 0
    /// A finding someone asked to open (the statements list's Open Finding): the inspector opens its Findings tab on
    /// it, takes the request and clears it. Nil when nothing is waiting.
    public internal(set) var findingRequest: FindingRequest?
    var findingRequestCount = 0
    /// Why later pages stopped arriving (the first page is on screen); `resumePaging()` retries.
    public private(set) var pagingError: ReaderError?
    /// Why the live subscription ended.
    public private(set) var liveUpdateError: ReaderError?
    /// Increments each time the displayed document is replaced (not appended to): the view restores the reading
    /// position from `readingSourceOffset` when it changes.
    public private(set) var layoutGeneration = 0
    /// The span of the finding the reader was opened on (`focusEvidence`), while it is marked or explained.
    public internal(set) var evidenceFocus: EvidenceFocus?
    /// The reading position as a UTF-8 source offset.
    public private(set) var readingSourceOffset = 0
    /// What a commit would apply. Empty when nothing waits.
    public private(set) var pendingUpdates: ReaderCommit.Applied = []
    /// Subscription updates consumed so far (diagnostics and tests).
    public private(set) var receivedUpdateCount = 0
    /// Secondary data of the open document (connections, history, findings, implementation, lock, peeks, source,
    /// section diff); a new one for each document the session opens.
    public internal(set) var panels: ReaderPanels?
    /// Called when the document the session shows turns out to have another uid than the one it was opened with (the
    /// first scan's provisional uid replaced by the real one): the window rewrites the same document in its history.
    @ObservationIgnored public var onDocumentMoved: (@MainActor (_ old: String, _ new: String) -> Void)?
    /// The state of the intent in flight (verify, refute, finding action, undo).
    /// The built document could not be put on screen (a real failure, not a superseded install); the screen says so
    /// and offers Try Again instead of leaving the pane blank.
    public private(set) var installError: ReaderError?
    public internal(set) var intentPhase: ReaderIntentPhase = .idle
    /// The last judgment this session made, while its undo window may still be open.
    public internal(set) var lastJudgment: ReaderJudgment?
    /// The window's undo manager (the views hand it in). Every judgment registers one undo on it, so Edit > Undo
    /// takes the judgment back while plumbd's undo window is open, as Mail undoes a flag change.
    @ObservationIgnored public weak var undoManager: UndoManager?
    @ObservationIgnored var undoExpiry: Task<Void, Never>?

    public var mode: ReaderMode = .rendered
    /// The claims lens: only claim pins show.
    public var claimsLens = false
    /// Hypothesis-basis overlays (AI's guesses) show. Off hides them; the deterministic pins stay.
    public var showHypotheses = true
    /// False when AI is off: hypothesis overlays are hidden whatever `showHypotheses` says.
    public var aiAvailable: Bool

    /// What the document was built with: base size 13...21, style, archival, code wrapping.
    public private(set) var context: RenderContext

    // MARK: Collaborators (not observed)

    @ObservationIgnored let backend: any ReaderBackend
    @ObservationIgnored private let renderer: any RenderBuilding
    @ObservationIgnored private let extensions: RenderExtensions
    @ObservationIgnored private let positions: any ReadingPositionStore
    @ObservationIgnored let clock: any ReaderClock
    /// One idempotency key per intent, reused on a retry of the same intent (AM1 5.4).
    @ObservationIgnored var intentKeys: IntentKeys

    // MARK: Loading state (not observed)

    @ObservationIgnored private var loadGeneration = 0
    @ObservationIgnored var evidenceRequests = 0
    @ObservationIgnored var evidenceFallsBackToHeading = true
    /// Increments whenever the displayed document is replaced; background work started for an older one drops out.
    @ObservationIgnored private var contentEpoch = 0
    @ObservationIgnored private var pages: [RenderPage] = []
    @ObservationIgnored private var staged = Staged()
    @ObservationIgnored private var stagingOid: String?
    /// An overlays_changed event named the content being staged after its overlays were asked for.
    @ObservationIgnored private var stagingOverlaysDirty = false
    @ObservationIgnored private var refreshOverlaysAfterSnapshot = false
    @ObservationIgnored private var loadTask: Task<Void, Never>?
    @ObservationIgnored private var pagingTask: Task<Void, Never>?
    @ObservationIgnored private var overlaysTask: Task<Void, Never>?
    @ObservationIgnored private var stagingTask: Task<Void, Never>?
    @ObservationIgnored private var stagedOverlaysTask: Task<Void, Never>?
    @ObservationIgnored private var rebuildTask: Task<Void, Never>?
    @ObservationIgnored private var subscriptionTask: Task<Void, Never>?

    public init(
        backend: any ReaderBackend,
        renderer: any RenderBuilding,
        extensions: RenderExtensions = .none,
        positions: any ReadingPositionStore = UserDefaultsReadingPositionStore(),
        clock: any ReaderClock = SystemReaderClock(),
        context: RenderContext = .standard,
        aiAvailable: Bool = true,
        idempotencyKey: @escaping @Sendable () -> String = { UUID().uuidString.lowercased() }
    ) {
        intentKeys = IntentKeys(make: idempotencyKey)
        self.backend = backend
        self.renderer = renderer
        self.extensions = extensions
        self.positions = positions
        self.clock = clock
        self.context = context
        self.aiAvailable = aiAvailable
    }

    // MARK: Derived

    /// The mode in force: a file over 2 MB is source only.
    public var effectiveMode: ReaderMode {
        state == .tooLarge ? .source : mode
    }

    public var availableModes: [ReaderMode] {
        state == .tooLarge ? [.source] : ReaderMode.allCases
    }

    /// The overlays to draw after the claims lens, the hypothesis toggle and AI availability.
    public var visibleOverlays: [RenderOverlay] {
        overlays.filter { overlay in
            if claimsLens, overlay.kind != .claim {
                return false
            }
            if overlay.basis == .hypothesis, !(aiAvailable && showHypotheses) {
                return false
            }
            return true
        }
    }

    public var hasPendingUpdates: Bool { !pendingUpdates.isEmpty }

    /// The note under a too-large file's source view.
    public var tooLargeNote: String? {
        state == .tooLarge ? ReaderCatalog.required("reader.note.tooLarge") : nil
    }

    /// The one footnote that says why AI rows are absent (APP_DESIGN 4.5.24 rules).
    public var aiOffFootnote: String? {
        aiAvailable ? nil : ReaderCatalog.required("reader.footnote.aiOff")
    }

    /// The installed offset of the reading position, when the document already holds it.
    public var readingRenderedOffset: Int? {
        document?.renderedOffset(forSourceOffset: readingSourceOffset)
    }

    // MARK: Opening

    /// Opens a document: documents.get and the first render page go out together; the render shows as soon as its
    /// first page is built. Returns when both have answered and the state is settled; later pages, overlays and the
    /// live subscription continue in the background (`settled()` waits for them).
    public func open(scope: Scope, docUID: String) async {
        cancelBackgroundWork()
        loadGeneration += 1
        contentEpoch += 1
        installError = nil
        let generation = loadGeneration
        let target = ReaderTarget(scope: scope, docUID: docUID)
        self.target = target
        state = .loading
        detail = nil
        // The per-block code choices belong to the document that is closing.
        context.codeFormat = [:]
        context.codeAnchored = []
        document = nil
        evidenceFocus = nil
        pages = []
        overlays = []
        overlaysError = nil
        overlaysReady = false
        pagingError = nil
        liveUpdateError = nil
        staged = Staged()
        stagingOid = nil
        refreshOverlaysAfterSnapshot = false
        refreshPending()
        resetIntents()
        panels = ReaderPanels(backend: backend, target: target)
        restorePosition(for: target)
        layoutGeneration += 1
        let task = Task { await self.runInitialLoad(target, generation: generation) }
        loadTask = task
        await withTaskCancellationHandler { await task.value } onCancel: { task.cancel() }
        if Task.isCancelled, generation == loadGeneration {
            // The caller gave up: nothing is loading any more, so do not stay in `.loading`.
            close()
        }
    }

    /// A view reports that putting the document on screen failed, or (nil) that it worked.
    public func reportInstall(failure: (any Error)?) {
        installError = failure.map { ReaderError(kind: .render, details: ["reason": String(describing: $0)]) }
    }

    /// Opens the same document again: Try Again after a failed open.
    public func reopen() async {
        guard let target else { return }
        await open(scope: target.scope, docUID: target.docUID)
    }

    /// Stops everything in flight (the requests are cancelled and plumbd gets `$/cancel`) and clears the session.
    public func close() {
        cancelBackgroundWork()
        loadGeneration += 1
        contentEpoch += 1
        target = nil
        state = .idle
        detail = nil
        // The per-block code choices belong to the document that is closing.
        context.codeFormat = [:]
        context.codeAnchored = []
        document = nil
        evidenceFocus = nil
        pages = []
        overlays = []
        overlaysReady = false
        staged = Staged()
        stagingOid = nil
        refreshPending()
        resetIntents()
        panels = nil
    }

    /// Waits for the background work an open or an update started: remaining pages, overlays, staging, rebuilds.
    /// The live subscription is not waited for.
    public func settled() async {
        for _ in 0 ..< 20 {
            let running = [loadTask, pagingTask, overlaysTask, stagingTask, stagedOverlaysTask, rebuildTask].compactMap(\.self)
            for task in running {
                await task.value
            }
            let after = [loadTask, pagingTask, overlaysTask, stagingTask, stagedOverlaysTask, rebuildTask].compactMap(\.self)
            if after == running {
                return
            }
        }
    }

    /// Retries the pages after a paging error.
    public func resumePaging() {
        startPaging()
    }

    private func cancelBackgroundWork() {
        for task in [loadTask, pagingTask, overlaysTask, stagingTask, stagedOverlaysTask, rebuildTask, subscriptionTask] {
            task?.cancel()
        }
        loadTask = nil
        pagingTask = nil
        overlaysTask = nil
        stagingTask = nil
        stagedOverlaysTask = nil
        rebuildTask = nil
        subscriptionTask = nil
    }

    private func isLive(_ generation: Int, epoch: Int? = nil) -> Bool {
        generation == loadGeneration && epoch.map { $0 == contentEpoch } ?? true && !Task.isCancelled
    }

    private enum LoadPart: Sendable {
        case detail(Result<DocumentDetail, ReaderError>)
        case page(Result<RenderPage, ReaderError>)
    }

    private func runInitialLoad(_ target: ReaderTarget, generation: Int) async {
        let backend = backend
        var detailResult: Result<DocumentDetail, ReaderError>?
        var pageResult: Result<RenderPage, ReaderError>?
        var buildError: ReaderError?
        await withTaskGroup(of: LoadPart.self) { group in
            group.addTask {
                do {
                    return try await .detail(.success(backend.documentsGet(DocumentsGetParams(scope: target.scope, docUID: target.docUID))))
                } catch {
                    return .detail(.failure(ReaderError(error)))
                }
            }
            group.addTask {
                do {
                    return try await .page(.success(backend.documentsRender(DocumentsRenderParams(scope: target.scope, docUID: target.docUID))))
                } catch {
                    return .page(.failure(ReaderError(error)))
                }
            }
            for await part in group {
                guard isLive(generation) else {
                    group.cancelAll()
                    return
                }
                switch part {
                case let .detail(result):
                    detailResult = result
                    if case let .success(value) = result {
                        detail = value
                        adoptRealUID(of: value)
                        adoptArchival(from: value)
                    }
                case let .page(result):
                    pageResult = result
                    if case let .success(page) = result {
                        do {
                            let built = try await renderer.build(firstPage: page, context: context, extensions: extensions)
                            guard isLive(generation) else {
                                group.cancelAll()
                                return
                            }
                            pages = [page]
                            document = built
                            layoutGeneration += 1
                            reconcileEvidence()
                        } catch {
                            buildError = ReaderError(error)
                        }
                    }
                }
            }
        }
        guard isLive(generation) else { return }
        switch detailResult {
        case let .failure(error):
            state = .error(error, lastIndexed: nil)
        case let .success(value):
            var pageError = buildError
            if case let .failure(error) = pageResult {
                pageError = error
            }
            state = classify(value, pageError: pageError)
        case nil:
            state = .error(ReaderError(kind: .unknown), lastIndexed: nil)
        }
        guard detail != nil else { return }
        startSubscription(self.target ?? target, generation: generation)
        startOverlays()
        startPaging()
    }

    /// Which state a document detail puts the reader in (APP_DESIGN 4.5.9 table).
    private func classify(_ detail: DocumentDetail, pageError: ReaderError?) -> ReaderState {
        if detail.modeLimit == .sourceOnly {
            return .tooLarge
        }
        if let problem = detail.readProblem {
            let last = LastIndexedVersion(commit: problem.shownFromCommit)
            if problem.kind == .deleted {
                return .deletedSinceIndex(last)
            }
            // Access lost is the real reason a file cannot be read; say that instead of the generic problem.
            if let pageError, pageError.kind == .repoMissing {
                return .error(pageError, lastIndexed: last)
            }
            return .error(ReaderError(problem: problem, path: detail.path), lastIndexed: last)
        }
        if let banner = detail.banners.first(where: { $0.kind == .deleted }) {
            return .deletedSinceIndex(LastIndexedVersion(commit: banner.commit))
        }
        if detail.empty {
            return .emptyFile
        }
        if let pageError {
            return .error(pageError, lastIndexed: nil)
        }
        return .loaded
    }

    /// Superseded and historical documents draw on the archival background (part of the build context).
    private func adoptArchival(from detail: DocumentDetail) {
        let archival = detail.banners.contains { $0.kind == .superseded || $0.kind == .historical }
        guard archival != context.archival else { return }
        context.archival = archival
        if document != nil {
            rebuild()
        }
    }

    // MARK: Pages and overlays

    private func startPaging() {
        pagingTask?.cancel()
        pagingTask = nil
        guard let target, let document, document.nextCursor != nil else { return }
        let generation = loadGeneration
        let epoch = contentEpoch
        pagingTask = Task { await self.fetchRemainingPages(target, generation: generation, epoch: epoch) }
    }

    private func fetchRemainingPages(_ target: ReaderTarget, generation: Int, epoch: Int) async {
        pagingError = nil
        while isLive(generation, epoch: epoch), let current = document, let cursor = current.nextCursor {
            do {
                let params = DocumentsRenderParams(scope: target.scope, docUID: target.docUID, contentOid: current.id.contentOid, cursor: cursor)
                let page = try await backend.documentsRender(params)
                guard isLive(generation, epoch: epoch) else { return }
                let next = try await renderer.append(page, to: current, context: context, extensions: extensions)
                guard isLive(generation, epoch: epoch) else { return }
                document = next
                pages.append(page)
                reconcileEvidence()
            } catch {
                guard isLive(generation, epoch: epoch) else { return }
                pagingError = ReaderError(error)
                return
            }
        }
    }

    private func startOverlays() {
        overlaysTask?.cancel()
        overlaysTask = nil
        guard let target, let oid = document?.id.contentOid else { return }
        let generation = loadGeneration
        let epoch = contentEpoch
        overlaysTask = Task {
            do {
                let result = try await backend.allOverlays(scope: target.scope, docUID: target.docUID)
                guard isLive(generation, epoch: epoch), result.contentOid == oid else { return }
                overlays = result.overlays.compactMap { RenderOverlay($0) }
                overlaysError = nil
                overlaysReady = true
            } catch {
                guard isLive(generation, epoch: epoch) else { return }
                overlaysError = ReaderError(error)
            }
        }
    }

    /// A judgment of the user changed pins: ask for the overlays again and show them at once. This is the result of
    /// the user's own action, not background work, so it does not wait for a scroll stop.
    func refreshOverlaysNow() async {
        guard let target, let oid = document?.id.contentOid else { return }
        let generation = loadGeneration
        let epoch = contentEpoch
        do {
            let result = try await backend.allOverlays(scope: target.scope, docUID: target.docUID)
            guard isLive(generation, epoch: epoch), result.contentOid == oid else { return }
            overlays = result.overlays.compactMap { RenderOverlay($0) }
            overlaysError = nil
            overlaysReady = true
            staged.overlays = nil
            refreshPending()
        } catch {
            guard isLive(generation, epoch: epoch) else { return }
            overlaysError = ReaderError(error)
        }
    }

    /// Asks documents.get again (an undo moved the seal back) and takes it the way a subscription update is taken.
    func refreshDetailNow() async {
        guard let target else { return }
        let generation = loadGeneration
        guard let fresh = try? await backend.documentsGet(DocumentsGetParams(scope: target.scope, docUID: target.docUID)),
              isLive(generation) else { return }
        receive(detail: fresh)
    }

    // MARK: Text size and style

    public var baseSize: CGFloat { context.baseSize }
    public var canIncreaseTextSize: Bool { context.baseSize < RenderContext.baseSizes.upperBound }
    public var canDecreaseTextSize: Bool { context.baseSize > RenderContext.baseSizes.lowerBound }
    public var isDefaultTextSize: Bool { context.baseSize == RenderContext.defaultBaseSize }

    /// VoiceOver value for the current size.
    public var textSizeDescription: String {
        String(format: ReaderCatalog.required("reader.textSize.value"), Int(context.baseSize))
    }

    public func increaseTextSize() {
        setBaseSize(context.baseSize + 1)
    }

    public func decreaseTextSize() {
        setBaseSize(context.baseSize - 1)
    }

    public func resetTextSize() {
        setBaseSize(RenderContext.defaultBaseSize)
    }

    /// Sets the base size (clamped to 13...21) and rebuilds the document from the pages already fetched.
    public func setBaseSize(_ size: CGFloat) {
        let next = context.withBaseSize(size)
        guard next != context else { return }
        context = next
        rebuild()
    }

    public func setStyle(_ style: RenderContext.Style) {
        guard style != context.style else { return }
        context.style = style
        rebuild()
    }

    /// View > Reader > Wrap Code Lines (also the code block's context menu): long code lines wrap at whitespace and
    /// after `,` or `;`, or (the default) scroll sideways.
    public func setWrapCode(_ wrap: Bool) {
        guard wrap != context.wrapCode else { return }
        context.wrapCode = wrap
        rebuild()
    }

    /// The reader's choice for one code block: its pretty-printed view (JSON) or the text as written. Remembered
    /// for the session's document in the context, so a rebuild (text size, style, wrap) keeps it.
    public func setCodeFormat(blockID: String, formatted: Bool) {
        guard context.codeFormat[blockID] != formatted else { return }
        context.codeFormat[blockID] = formatted
        rebuild()
    }

    /// Code blocks that a claim, finding or living reference points into default to the text as written, because
    /// their line numbers mean the original lines. Only JSON-looking blocks matter (nothing else is reformatted), and
    /// the document is rebuilt only when that set changes.
    private func updateCodeAnchors() {
        guard let document, !overlays.isEmpty || !context.codeAnchored.isEmpty else { return }
        var anchored = Set<String>()
        if !overlays.isEmpty {
            for block in document.blocks where block.kind == .code {
                guard let first = block.text.characters.first(where: { !$0.isWhitespace }), first == "{" || first == "[" else { continue }
                let range = Int(block.sourceRange.startOffset) ..< Int(block.sourceRange.endOffset)
                if CodeBlockCatalog.showsLineNumbers(blockID: block.id, blockRange: range, overlays: overlays) {
                    anchored.insert(block.id)
                }
            }
        }
        guard anchored != context.codeAnchored else { return }
        context.codeAnchored = anchored
        rebuild()
    }

    /// Rebuilds the displayed document with the current context from the pages in hand. The reading position is the
    /// source offset, so the view restores it when `layoutGeneration` changes.
    private func rebuild() {
        rebuildTask?.cancel()
        rebuildTask = nil
        pagingTask?.cancel()
        pagingTask = nil
        guard document != nil, !pages.isEmpty else { return }
        contentEpoch += 1
        let generation = loadGeneration
        let epoch = contentEpoch
        let source = pages
        let context = context
        rebuildTask = Task {
            do {
                var built = try await renderer.build(firstPage: source[0], context: context, extensions: extensions)
                for page in source.dropFirst() {
                    built = try await renderer.append(page, to: built, context: context, extensions: extensions)
                }
                guard isLive(generation, epoch: epoch) else { return }
                document = built
                layoutGeneration += 1
                reconcileEvidence()
                startPaging()
            } catch {
                guard isLive(generation, epoch: epoch) else { return }
                pagingError = ReaderError(error)
            }
        }
    }

    // MARK: The first scan's swap (provisional uid to real uid)

    /// A first scan names every document with a provisional uid (`p_`) and swaps in the real one, in place, minutes
    /// later. The daemon answers a provisional uid with the real document, whose detail carries the real uid. The
    /// session switches to it where it stands: same text, scroll position, selection and inspector data (nothing is
    /// reloaded), the saved reading position and the window's history entry move to the real uid, and every later
    /// request names it.
    private func adoptRealUID(of latest: DocumentDetail) {
        guard var current = target, current.docUID != latest.docUID, Self.isProvisional(current.docUID) else { return }
        let old = current.docUID
        if let saved = positions.position(repoID: current.scope.repoID, docUID: old) {
            positions.save(saved, repoID: current.scope.repoID, docUID: latest.docUID)
        }
        current.docUID = latest.docUID
        target = current
        panels?.follow(docUID: latest.docUID)
        onDocumentMoved?(old, latest.docUID)
    }

    private static func isProvisional(_ docUID: String) -> Bool { docUID.hasPrefix("p_") }

    // MARK: Reading position

    /// The view reports where the reader is (a UTF-8 source offset) at scroll stops; it is saved per document.
    public func updateReadingPosition(sourceOffset: Int) {
        readingSourceOffset = max(0, sourceOffset)
        guard let target else { return }
        let position = ReadingPosition(sourceOffset: readingSourceOffset, contentOid: document?.id.contentOid ?? detail?.contentOid, savedAt: clock.now)
        positions.save(position, repoID: target.scope.repoID, docUID: target.docUID)
    }

    private func restorePosition(for target: ReaderTarget) {
        readingSourceOffset = positions.position(repoID: target.scope.repoID, docUID: target.docUID)?.sourceOffset ?? 0
    }

    // MARK: Live updates and staging

    private struct StagedContent {
        var oid: String
        var document: RenderDocument
        var pages: [RenderPage]
        var overlays: [RenderOverlay]
        var overlaysError: ReaderError?
        var context: RenderContext
    }

    private struct Staged {
        var detail: DocumentDetail?
        var content: StagedContent?
        var overlays: [RenderOverlay]?
        var deleted: LastIndexedVersion?

        var applied: ReaderCommit.Applied {
            var applied: ReaderCommit.Applied = []
            if content != nil {
                applied.insert(.content)
            }
            if overlays != nil {
                applied.insert(.overlays)
            }
            if detail != nil {
                applied.insert(.detail)
            }
            if deleted != nil {
                applied.insert(.deleted)
            }
            return applied
        }
    }

    /// The parts of a detail the reading surface depends on.
    private struct SurfaceKey: Equatable {
        var contentOid: String?
        var banners: [Banner]
        var empty: Bool
        var modeLimit: ModeLimit
        var readProblem: ReadProblem?

        init(_ detail: DocumentDetail) {
            contentOid = detail.contentOid
            banners = detail.banners
            empty = detail.empty
            modeLimit = detail.modeLimit
            readProblem = detail.readProblem
        }
    }

    private func refreshPending() {
        pendingUpdates = staged.applied
    }

    private func startSubscription(_ target: ReaderTarget, generation: Int) {
        subscriptionTask?.cancel()
        subscriptionTask = Task {
            let stream = await backend.subscribeDocumentsDetail(DocumentDetailTopicParams(scope: target.scope, docUID: target.docUID), cursor: nil)
            do {
                for try await update in stream {
                    guard generation == loadGeneration, !Task.isCancelled else { return }
                    receive(update)
                }
            } catch {
                guard generation == loadGeneration, !Task.isCancelled else { return }
                liveUpdateError = ReaderError(error)
            }
        }
    }

    /// Applies one subscription update (AM1 5.5): a snapshot replaces what the session knows, an event is a delta,
    /// a reset waits for the fresh snapshot PlumbClient fetches (it already resubscribes and refetches on gaps).
    func receive(_ update: PlumbSubscriptionUpdate) {
        receivedUpdateCount += 1
        switch update {
        case let .snapshot(result):
            guard case let .documentsDetail(snapshot) = result.snapshot else { return }
            receive(detail: snapshot)
            if refreshOverlaysAfterSnapshot {
                refreshOverlaysAfterSnapshot = false
                stageOverlays()
            }
        case .reset:
            // Events may have been missed: the snapshot that follows may differ in overlays too.
            refreshOverlaysAfterSnapshot = true
        case let .event(event):
            switch event.data {
            case let .documentUpdatedV1(updated):
                receive(detail: updated)
            case let .documentContentChangedV1(changed):
                receive(contentOid: changed.contentOid)
            case let .documentOverlaysChangedV1(changed):
                if changed.contentOid == stagingOid {
                    stagingOverlaysDirty = true
                } else if changed.contentOid == staged.content?.oid {
                    restageOverlaysOfStagedContent()
                } else if changed.contentOid == document?.id.contentOid {
                    // Another actor's judgment (or this one's echo) moved the pins; cards read before are stale.
                    panels?.invalidateEvidence(contentChanged: false)
                    stageOverlays()
                } else {
                    receive(contentOid: changed.contentOid)
                }
            case let .documentDeletedV1(deleted):
                staged.deleted = LastIndexedVersion(commit: deleted.commit)
                refreshPending()
            default:
                break
            }
        }
    }

    private func receive(detail latest: DocumentDetail) {
        guard var shown = detail else { return }
        if latest.docUID != shown.docUID {
            // The first scan's swap: the provisional document this session shows is now a real one, at the same path.
            guard Self.isProvisional(shown.docUID), latest.path == shown.path else { return }
            shown.docUID = latest.docUID
            detail = shown
            adoptRealUID(of: latest)
        }
        if latest.clocks.validity != shown.clocks.validity {
            // Claim cards and peeks say "verified" or show hunks against the old baseline.
            panels?.invalidateEvidence(contentChanged: false)
        }
        if SurfaceKey(latest) == SurfaceKey(shown) {
            // Header, clocks, provenance and counts live outside the reading surface.
            detail = latest
            staged.detail = nil
        } else {
            // Validity, the seal and the counts show at once (header and inspector are not the reading surface);
            // banners, content, empty and read problems wait for the commit.
            detail = shown.takingLiveFields(from: latest)
            staged.detail = latest
            if let oid = latest.contentOid {
                receive(contentOid: oid)
            }
        }
        refreshPending()
    }

    private func receive(contentOid oid: String) {
        guard oid != document?.id.contentOid, oid != stagingOid, oid != staged.content?.oid else { return }
        stageContent(oid: oid)
    }

    /// Fetches the new content version in the background (detail, every page, overlays) and holds it until commit.
    private func stageContent(oid: String) {
        guard let target else { return }
        stagingTask?.cancel()
        stagedOverlaysTask?.cancel()
        stagingOid = oid
        stagingOverlaysDirty = false
        let generation = loadGeneration
        let build = context
        stagingTask = Task {
            do {
                let fresh = try await backend.documentsGet(DocumentsGetParams(scope: target.scope, docUID: target.docUID))
                guard isLive(generation), stagingOid == oid else { return }
                if fresh.modeLimit == .sourceOnly || fresh.readProblem != nil {
                    staged.detail = fresh
                    stagingOid = nil
                    refreshPending()
                    return
                }
                let first = try await backend.documentsRender(DocumentsRenderParams(scope: target.scope, docUID: target.docUID, contentOid: oid))
                var built = try await renderer.build(firstPage: first, context: build, extensions: extensions)
                var fetched = [first]
                while let cursor = built.nextCursor {
                    let page = try await backend.documentsRender(DocumentsRenderParams(
                        scope: target.scope, docUID: target.docUID, contentOid: first.contentOid, cursor: cursor
                    ))
                    built = try await renderer.append(page, to: built, context: build, extensions: extensions)
                    fetched.append(page)
                }
                var overlayList: [RenderOverlay] = []
                var overlayError: ReaderError?
                // An overlays_changed event during the fetch marks it stale: ask again (a few times at most).
                for _ in 0 ..< 3 {
                    stagingOverlaysDirty = false
                    do {
                        let result = try await backend.allOverlays(scope: target.scope, docUID: target.docUID)
                        overlayError = nil
                        if result.contentOid == first.contentOid {
                            overlayList = result.overlays.compactMap { RenderOverlay($0) }
                        }
                    } catch {
                        overlayError = ReaderError(error)
                    }
                    guard isLive(generation), stagingOid == oid else { return }
                    if !stagingOverlaysDirty {
                        break
                    }
                }
                guard isLive(generation), stagingOid == oid else { return }
                staged.detail = fresh
                staged.overlays = nil
                staged.content = StagedContent(
                    oid: first.contentOid, document: built, pages: fetched, overlays: overlayList, overlaysError: overlayError, context: build
                )
                stagingOid = nil
                refreshPending()
            } catch {
                guard isLive(generation), stagingOid == oid else { return }
                stagingOid = nil
                liveUpdateError = ReaderError(error)
            }
        }
    }

    /// Fetches the overlays of the content already staged again (an overlays_changed event named it).
    private func restageOverlaysOfStagedContent() {
        guard let target, let oid = staged.content?.oid else { return }
        stagedOverlaysTask?.cancel()
        let generation = loadGeneration
        let epoch = contentEpoch
        stagedOverlaysTask = Task {
            do {
                let result = try await backend.allOverlays(scope: target.scope, docUID: target.docUID)
                guard isLive(generation, epoch: epoch), result.contentOid == oid, staged.content?.oid == oid else { return }
                staged.content?.overlays = result.overlays.compactMap { RenderOverlay($0) }
                staged.content?.overlaysError = nil
            } catch {
                guard isLive(generation, epoch: epoch), staged.content?.oid == oid else { return }
                staged.content?.overlaysError = ReaderError(error)
            }
        }
    }

    /// Fetches the overlays of the displayed content again and holds them until commit.
    private func stageOverlays() {
        guard let target, let oid = document?.id.contentOid, stagingOid == nil else { return }
        stagedOverlaysTask?.cancel()
        let generation = loadGeneration
        let epoch = contentEpoch
        stagedOverlaysTask = Task {
            do {
                let result = try await backend.allOverlays(scope: target.scope, docUID: target.docUID)
                guard isLive(generation, epoch: epoch), result.contentOid == oid, stagingOid == nil else { return }
                let fresh = result.overlays.compactMap { RenderOverlay($0) }
                staged.overlays = fresh == overlays ? nil : fresh
                refreshPending()
            } catch {
                guard isLive(generation, epoch: epoch) else { return }
                overlaysError = ReaderError(error)
            }
        }
    }

    /// Applies every staged update at once. The view calls it at scroll stops (and when the user asks); between
    /// calls the reading surface does not change. The result says where the reading position now sits.
    @discardableResult
    public func commitPendingUpdates() -> ReaderCommit {
        let applied = staged.applied
        guard !applied.isEmpty else { return .nothing }
        let pending = staged
        staged = Staged()
        var replacedDocument = false
        if let content = pending.content {
            contentEpoch += 1
            pagingTask?.cancel()
            overlaysTask?.cancel()
            document = content.document
            clearEvidenceFocus()
            pages = content.pages
            overlays = content.overlays
            overlaysError = content.overlaysError
            overlaysReady = content.overlaysError == nil
            pagingError = nil
            layoutGeneration += 1
            replacedDocument = true
            panels?.invalidateEvidence(contentChanged: true)
        } else if let fresh = pending.overlays {
            overlays = fresh
        }
        if let latest = pending.detail {
            detail = latest
            adoptArchival(from: latest)
            let next = classify(latest, pageError: nil)
            if next != .loaded || document != nil {
                state = next
            }
        }
        if let deleted = pending.deleted {
            state = .deletedSinceIndex(deleted)
        }
        refreshPending()
        if replacedDocument, context != pending.content?.context {
            rebuild()
        }
        return ReaderCommit(applied: applied, renderedOffset: readingRenderedOffset)
    }
}
