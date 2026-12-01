import AppKit
import Foundation
import Observation
import PlumbClient
import PlumbRender
import PlumbShell
import SwiftUI

/// A sheet over a reader window.
enum ReaderSheet: Identifiable {
    case verify
    /// Verify was chosen while it cannot start: a short sheet says why and what to do next.
    case cannotVerify(VerifyBlocker)
    case refute(claimID: String)
    case mermaid(MermaidZoomRequest)

    var id: String {
        switch self {
        case .verify: "verify"
        case let .cannotVerify(blocker): "cannotVerify.\(blocker.rawValue)"
        case let .refute(claimID): "refute.\(claimID)"
        case let .mermaid(request): "mermaid.\(request.blockID)"
        }
    }
}

/// The light haptic that confirms a seal (APP_DESIGN 4.5.9): `NSHapticFeedbackManager`, alignment.
@MainActor
protocol HapticPerforming {
    func alignment()
}

struct SystemHaptic: HapticPerforming {
    func alignment() {
        NSHapticFeedbackManager.defaultPerformer.perform(.alignment, performanceTime: .now)
    }
}

/// Everything one reader window owns: its session, composition, the chrome state (inspector, Thread, sheets) and the
/// handles on its text view (the gutter for the pins, the hover peeks). The views read it; the menu commands reach it
/// through `FocusedValues`.
@MainActor
@Observable
final class ReaderWindowModel {
    /// The route the window (or tab) was opened with: the scene's value, which identifies the window to SwiftUI.
    let sceneRoute: DocumentRoute
    /// Where this window has been: following a link in the same tab, Back and Forward move along it. One per window
    /// and per tab (APP_DESIGN 4.2).
    private(set) var history: NavigationHistory<DocumentRoute>
    /// The document the window shows now.
    var route: DocumentRoute { history.current }
    let session: ReaderSession
    let composition: ReaderComposition
    var inspectorShown = true
    var inspectorTab: InspectorTab = .about
    var threadShown = false
    var sheet: ReaderSheet?
    /// A problem opening the route (unknown repository, a path that is no document), as a sentence.
    private(set) var routeProblem: String?
    private(set) var repoID: String?
    private(set) var branch: String?
    /// How many times a verify was confirmed: the header seal's `.symbolEffect(.replace)` keys on it.
    private(set) var sealCount = 0
    /// The window's text view once the document has one; the Thread, the pins and the peeks hang off it.
    private(set) var textView: ReaderTextView?
    private(set) var pinCount = 0

    @ObservationIgnored let app: ReaderAppModel
    @ObservationIgnored private let openWindow: @MainActor (DocumentRoute) -> Void
    /// Opens a route as a tab of this window's tab group (behind this one when the flag is set).
    @ObservationIgnored private let openTab: @MainActor (DocumentRoute, _ inBackground: Bool) -> Void
    @ObservationIgnored private var loadTask: Task<Void, Never>?
    @ObservationIgnored private let haptic: any HapticPerforming
    @ObservationIgnored private var peeks: ReaderHoverPeekController?
    @ObservationIgnored private var gutter: ReaderGutter?
    @ObservationIgnored private var started = false
    /// The heading the page scrolls to once the document has it: the route's, then each followed link's.
    @ObservationIgnored private var pendingAnchor: String?
    /// The last span a finding asked this window to mark.
    @ObservationIgnored private(set) var requestedEvidence: EvidenceTarget?
    @ObservationIgnored private var evidenceTask: Task<Void, Never>?

    init(
        route: DocumentRoute,
        app: ReaderAppModel,
        openWindow: @escaping @MainActor (DocumentRoute) -> Void,
        openTab: (@MainActor (DocumentRoute, _ inBackground: Bool) -> Void)? = nil,
        haptic: any HapticPerforming = SystemHaptic()
    ) {
        sceneRoute = route
        history = NavigationHistory(route)
        self.openTab = openTab ?? { route, _ in openWindow(route) }
        pendingAnchor = route.anchor
        self.app = app
        self.openWindow = openWindow
        self.haptic = haptic
        let relay = ZoomRelay()
        let composition = ReaderComposition(onMermaidZoom: { relay.handler?($0) })
        self.composition = composition
        session = app.makeSession(composition: composition)
        relay.handler = { [weak self] in self?.sheet = .mermaid($0) }
        session.onDocumentMoved = { [weak self] old, new in self?.replaceStops(of: old, with: new) }
        ReaderWindowRegistry.shared.register(self)
        followSettingsChanges()
    }

    // MARK: Style and text size (Settings > General)

    /// Where the style and text size live: Settings writes them, and so do the View menu's size and style commands.
    @ObservationIgnored var settings: UserDefaults = .standard

    /// A change made in Settings (or by another window's zoom) shows in this window at once: the two values are
    /// re-read whenever the preferences change, and the session ignores a value it already has.
    private func followSettingsChanges() {
        guard !ReaderAppearanceOptions.launch.freshReader else { return }
        Task { [weak self] in
            for await _ in NotificationCenter.default.notifications(named: UserDefaults.didChangeNotification).map({ _ in }) {
                guard let self else { break }
                applySettings()
            }
        }
    }

    private func applySettings() {
        session.setStyle(ReaderPreferences.style(in: settings))
        session.setBaseSize(ReaderPreferences.textSize(in: settings))
    }

    /// View > Zoom In, Zoom Out, Actual Size: the setting itself changes, so every window and Settings follow.
    func setTextSize(_ size: CGFloat) {
        ReaderPreferences.setTextSize(size, in: settings)
        session.setBaseSize(ReaderPreferences.textSize(in: settings))
    }

    private final class ZoomRelay {
        var handler: (@MainActor (MermaidZoomRequest) -> Void)?
    }

    // MARK: Opening

    /// Connects, resolves the route and opens the document; then honours the route's intent and anchor.
    func start() async {
        guard !started else { return }
        started = true
        await app.start()
        await load(isNewStep: true)
    }

    /// Opens the current route's document in this window. A step back or forward (`isNewStep` false) shows the
    /// document where the reader left it (the saved reading position) and does not repeat the route's anchor, Verify
    /// sheet or evidence mark.
    private func load(isNewStep: Bool) async {
        routeProblem = nil
        sheet = nil
        pendingAnchor = isNewStep ? route.anchor : nil
        let route = route
        do {
            let target = try await app.resolve(route)
            guard !Task.isCancelled else { return }
            repoID = target.scope.repoID
            branch = target.branch
            await session.open(scope: target.scope, docUID: target.docUID)
            guard !Task.isCancelled, isNewStep else { return }
            if route.intent == .verify, session.state == .loaded {
                sheet = .verify
            }
            if route.intent == .showImplementation, session.state == .loaded, commandState.canShowImplementation {
                threadShown = true
            }
            if let evidence = route.evidence, session.state == .loaded {
                requestedEvidence = evidence
                await session.focusEvidence(evidence, headingFallback: route.anchor == nil)
            }
        } catch {
            guard !Task.isCancelled else { return }
            routeProblem = ReaderRouteError.message(for: error)
        }
    }

    // MARK: History (⌘[ and ⌘], the toolbar's Back and Forward)

    var canGoBack: Bool { history.canGoBack }
    var canGoForward: Bool { history.canGoForward }

    /// Opens `route` in this window as a new history step (following a link with "Open links in: Same tab"). Where
    /// the reader was is already saved (the reading position is saved at every scroll stop), so Back returns to it.
    func navigate(to route: DocumentRoute) {
        guard history.push(route) else { return }
        reload(isNewStep: true)
    }

    func goBack() {
        guard history.goBack() != nil else { return }
        reload(isNewStep: false)
    }

    func goForward() {
        guard history.goForward() != nil else { return }
        reload(isNewStep: false)
    }

    private func reload(isNewStep: Bool) {
        loadTask?.cancel()
        loadTask = Task { await load(isNewStep: isNewStep) }
    }

    /// Opens `route` as the user's "Open links in" choice says (`LinkOpenPreference`): this window, a tab beside it, or
    /// a window of its own.
    func open(_ route: DocumentRoute, as preference: LinkOpenPreference) {
        switch preference {
        case .sameTab: navigate(to: route)
        case .newTab: openInNewTab(route)
        case .newWindow: openInNewWindow(route)
        }
    }

    func openInNewTab(_ route: DocumentRoute, inBackground: Bool = false) {
        openTab(route, inBackground)
    }

    func openInNewWindow(_ route: DocumentRoute) {
        openWindow(route)
    }

    /// The reader's connection to plumbd (shared by every reader window).
    var connection: ConnectionModel { app.connection }

    /// The clock the screen shows dates against: fixed under `-PlumbFixedClock`.
    var clock: any ReaderClock { app.options.shell.fixedClockInstant.map { FixedReaderClock($0) } ?? SystemReaderClock() }

    var documentPath: String? { session.detail?.path ?? route.path }

    var title: String { session.detail?.header.title ?? documentPath ?? ReaderText.string("window.title") }

    // MARK: Jump bar (b2-40)

    /// The window's place in its repository: repository › folders › document, and the folder tree its menus list.
    @ObservationIgnored let jumpBar = JumpBarModel()

    /// Lists the repository's documents for the jump bar, through the reader's own connection.
    var documentLister: FolderTreeLoader.ListPage {
        let client = app.client
        return { try await client.api.documentsList($0) }
    }

    var repositoryLister: @Sendable () async throws -> [JumpBarRepository] {
        let client = app.client
        return { try await client.api.reposList(ReposListParams()).repos.map { JumpBarRepository(id: $0.repoID, name: $0.name) } }
    }

    /// Tells the jump bar where the window is now (after a load or a step through history).
    func updateJumpBar() async {
        await jumpBar.update(
            repoID: repoID, documentPath: documentPath, documentTitle: session.detail?.header.title,
            list: documentLister, repositories: repositoryLister
        )
    }

    /// Opens `document` in this window as a new step (the jump bar's menus, Previous and Next Document).
    func openFromJumpBar(_ document: FolderDocument) {
        guard let repoID else { return }
        navigate(to: DocumentRoute(repoID: repoID, docUID: document.docUID, path: document.path))
    }

    // MARK: Finding evidence

    /// Marks the lines a finding points at (a finding opened for this window, or chosen in its Findings tab): the
    /// reader scrolls to them, tints them and shows the find indicator.
    func showEvidence(_ target: EvidenceTarget) {
        requestedEvidence = target
        evidenceTask?.cancel()
        evidenceTask = Task { await session.focusEvidence(target) }
    }

    /// The Findings tab's Open (and choosing a card): the finding's lines in the open document. Nothing to mark when the
    /// finding names no line.
    func openFinding(_ row: FindingRow) {
        let subject = session.detail.map { DocRef(docUID: $0.docUID, path: $0.path) }
        guard let target = EvidenceTarget(row: row, detail: session.panels?.findingDetails[row.findingID], subject: subject) else { return }
        showEvidence(target)
    }

    /// Open Finding in the header's statements list: the inspector opens on the Findings tab with that finding chosen,
    /// and its lines are marked in the text. (The Findings page does not take a chosen finding in its route, so this
    /// stays in the reader window, where the finding is about this very page.)
    func openFinding(id findingID: String) {
        inspectorTab = .findings
        inspectorShown = true
        session.requestFinding(findingID)
    }

    /// The line under the page when the span a finding points at no longer exists (APP_DESIGN gains it with PO approval).
    var evidenceNotice: String? {
        session.evidenceFocus?.phase == .changed ? ReaderWording.current().evidenceChanged : nil
    }

    // MARK: Command state

    var successor: DocRef? {
        session.detail?.banners.first { $0.kind == .superseded }?.successor
    }

    var commandState: ReaderCommandState {
        session.commandState(pinCount: pinCount, hasSuccessor: successor != nil)
    }

    // MARK: Actions

    func setMode(_ mode: ReaderMode) {
        guard commandState.canSelect(mode) else { return }
        session.mode = mode
    }

    func toggleInspector() {
        inspectorShown.toggle()
    }

    func toggleThread() {
        guard commandState.canShowImplementation || threadShown else { return }
        threadShown.toggle()
    }

    /// Why Verify cannot start now, or nil when it can. A route that never opened (an unknown repository) reads as
    /// "not in a repository Plumb watches".
    var verifyBlocker: VerifyBlocker? {
        guard let blocker = commandState.verifyBlocker else { return nil }
        return routeProblem != nil ? .notWatched : blocker
    }

    /// Verify... opens the Verify sheet, or, when it cannot start, a sheet that says why (never a silent no-op).
    func showVerify() {
        if let blocker = verifyBlocker {
            sheet = .cannotVerify(blocker)
        } else {
            sheet = .verify
        }
    }

    func verifyClosed(_ outcome: ReaderSheetOutcome) {
        sheet = nil
        if outcome == .confirmed {
            sealCount += 1
            haptic.alignment()
        }
    }

    func openInNewWindow() {
        guard let repoID, let uid = session.target?.docUID else { return }
        openWindow(DocumentRoute(repoID: repoID, docUID: uid, path: documentPath))
    }

    func goToSuccessor() {
        openSuccessor(successor)
    }

    func openSuccessor(_ successor: DocRef?) {
        guard let successor, let repoID else { return }
        openWindow(DocumentRoute(repoID: repoID, docUID: successor.docUID, path: successor.path))
    }

    /// An inspector link: the document in this repository, in a new window.
    func openRelated(docUID: String) {
        guard let repoID else { return }
        openWindow(DocumentRoute(repoID: repoID, docUID: docUID))
    }

    /// History's "View at this commit": the same document as of that commit, in its own window (archival paper).
    func viewAtCommit(_ commit: String) {
        guard let repoID, let uid = session.target?.docUID else { return }
        openWindow(DocumentRoute(repoID: repoID, docUID: uid, commit: commit))
    }

    /// ⌘E: the document's file in the editor.
    func openInEditor() {
        guard let repoID, let path = documentPath else { return }
        app.openInEditor(repoID: repoID, path: path)
    }

    func nextPin() {
        gutter?.nextPin()
        focusPage()
    }

    func previousPin() {
        gutter?.previousPin()
        focusPage()
    }

    /// Stepping to a pin moves the keyboard focus to the page, so Return opens the focused pin's card (as in Xcode's
    /// issue navigation, the item stepped to is the one the keyboard acts on).
    private func focusPage() {
        guard let view = textView?.nsTextView, let window = view.window, window.firstResponder !== view else { return }
        window.makeFirstResponder(view)
    }

    func toggleClaimsLens() {
        guard commandState.canToggleClaimsLens else { return }
        session.claimsLens.toggle()
    }

    func toggleHypotheses() {
        session.showHypotheses.toggle()
    }

    func toggleWrapCode() {
        guard commandState.canChangeRenderedText else { return }
        session.setWrapCode(!session.context.wrapCode)
    }

    func setStyle(_ style: RenderContext.Style) {
        guard commandState.canChangeRenderedText else { return }
        ReaderPreferences.setStyle(style, in: settings)
        session.setStyle(style)
    }

    // MARK: The text view

    /// Called with the view that shows the rendered text (nil when none): hooks the pins, the evidence card and the peeks.
    func textViewChanged(_ view: ReaderTextView?) {
        guard view !== textView else { return }
        peeks?.stop()
        peeks = nil
        textView = view
        guard let view else {
            pinCount = 0
            return
        }
        view.onLinkActivated = { [weak self] in self?.openLink($0) }
        view.onProbableLink = { [weak self] in self?.probableLink($0, request: $1) }
        view.linkCopyText = { [weak self] in self?.copyText(for: $0) }
        let peeks = ReaderHoverPeekController(textView: view, session: session)
        peeks.start()
        self.peeks = peeks
        resolveGutter()
        refreshPinCount()
    }

    /// The gutter is installed with the view's extensions, which can happen after the locator reports the view: it is
    /// looked up again whenever the pin count is refreshed, and hooked once per gutter.
    private func resolveGutter() {
        guard let found = session.attachedGutter, found !== gutter else { return }
        gutter = found
        found.onPinActivated = { [weak self] overlay, block in self?.pinActivated(overlay, block: block) }
        found.onShownChanged = { [weak self] in self?.refreshPinCount() }
    }

    /// The pins can change with every overlay update; the commands read the count.
    func refreshPinCount() {
        resolveGutter()
        // The overlays the margin draws as pins (claims, findings, broken references): known as soon as they arrive, whether
        // or not the text view and its gutter are hooked yet. Stepping itself goes through the gutter.
        pinCount = session.visibleOverlays.filter { GutterMarkerKind($0) != nil }.count
    }

    /// A click or Return on a pin: a claim opens its popover, pointing at the pin (again closes it), a finding shows the
    /// Findings tab.
    private func pinActivated(_ overlay: RenderOverlay, block: GutterBlockRange) {
        switch overlay.kind {
        case .claim:
            toggleClaimPopover(overlay)
        case .finding:
            inspectorTab = .findings
            inspectorShown = true
        default:
            break
        }
    }

    /// The claim's popover (APP_DESIGN 5.7.6): it floats over the page in its own window, arrow at the pin, on the pin's
    /// gutter side, and never moves the text or the scroll position (decisions/b2-10-reader-popover-and-scroll.md).
    private func toggleClaimPopover(_ overlay: RenderOverlay) {
        guard let textView else { return }
        let id = "claim.\(overlay.id)"
        if textView.isPopoverShown(id: id) {
            textView.closePopover(id: id)
            return
        }
        let claimID = overlay.id
        let hooks = EvidenceCardHooks(
            openCode: { [weak self] chip in
                guard let self, let repoID, let path = chip.path else { return }
                app.openInEditor(repoID: repoID, path: path, line: chip.line.map(Int.init))
            },
            recordRefuted: { [weak self] claimID in
                self?.textView?.closePopover(id: id)
                self?.sheet = .refute(claimID: claimID)
            }
        )
        let controller = EvidenceCardController(claimID: claimID, session: session, formatting: ReaderFormatting(now: clock.now), hooks: hooks)
        // The anchor is read again whenever the text moves: the pin's rect now, or nil once the pin is gone.
        textView.showPopover(ClaimPopoverHost(controller: controller), id: id) { [weak self] in
            guard let self, let gutter, let current = gutter.shown.first(where: { $0.id == claimID }) else { return nil }
            return gutter.pinRect(of: current)
        }
    }

    /// The route's heading anchor, once the document has it: the reading position moves to that heading, and the
    /// screen's text view opens there (it restores the session's position as it installs the first page).
    func applyRouteAnchor() {
        guard let anchor = pendingAnchor, let block = session.document?.block(anchor: anchor) else { return }
        pendingAnchor = nil
        session.updateReadingPosition(sourceOffset: Int(block.sourceRange.startOffset))
    }

    // MARK: Following links (APP_DESIGN 4.5.9, 10.5)

    /// A click, a menu choice or Return on a link of the page. Documents open where the "Open links in" preference and the
    /// modifier keys say; source files and symbols open in the editor; web addresses in the browser. Every in-app open goes
    /// through the one `LinkOpener` (PlumbShell).
    func openLink(_ click: ReaderLinkClick) {
        if case let .openSource(path, line, _) = click.action {
            openFile(path: path, line: line, from: click)
            return
        }
        guard let destination = LinkDestination(click.action) else { return }
        linkOpener.open(target: destination, modifiers: LinkClickModifiers(click.modifiers))
    }

    /// The one way a link to a file opens (b2-41; b2-43's file page repoints this). A file that is a document opens as
    /// one (in this tab, or a new tab or window with ⌘ / ⌥); any other file opens in the person's editor, and the reader
    /// says so at the link. Never a silent no-op: every failure says why at the link.
    func openFile(path: String, line: Int?, from click: ReaderLinkClick?) {
        let range = click?.range
        guard let repoID else {
            textView?.showLinkNotice(String(format: ReaderLinkText.string("link.file.noFolder"), path), over: range)
            return
        }
        let scope = route.commit.map { Scope(repoID: repoID, kind: .commit, commit: $0) } ?? Scope(repoID: repoID, kind: .default)
        let modifiers = LinkClickModifiers(click?.modifiers ?? [])
        Task { @MainActor [weak self, client = app.client] in
            let outcome = await ReaderFileOpening.open(client: client, scope: scope, path: path, line: line)
            guard let self else { return }
            switch outcome {
            case let .document(docUID):
                linkOpener.open(target: .document(docUID: docUID, anchor: nil), modifiers: modifiers)
            case let .notice(text):
                textView?.showLinkNotice(text, over: range)
            case .filePage:
                openFilePage(repoID: repoID, path: path)
            }
        }
    }

    private var linkOpener: LinkOpener {
        LinkOpener(host: LinkOpener.Host(
            sameTab: { [weak self] docUID, anchor in self?.followInSameTab(docUID: docUID, anchor: anchor) },
            newTab: { [weak self] docUID, anchor in self?.openLinkedDocument(docUID: docUID, anchor: anchor) { $0.openInNewTab($1) } },
            newBackgroundTab: { [weak self] docUID, anchor in
                self?.openLinkedDocument(docUID: docUID, anchor: anchor) { $0.openInNewTab($1, inBackground: true) }
            },
            newWindow: { [weak self] docUID, anchor in self?.openLinkedDocument(docUID: docUID, anchor: anchor) { $0.openInNewWindow($1) } },
            source: { [weak self] path, line, _ in self?.openFile(path: path, line: line, from: nil) },
            external: { NSWorkspace.shared.open($0) }
        ))
    }

    /// A document of this window's repository (and commit, when it shows one), at `anchor`.
    private func linkedRoute(docUID: String, anchor: String?) -> DocumentRoute? {
        guard let repoID else { return nil }
        return DocumentRoute(repoID: repoID, docUID: docUID, anchor: anchor, commit: route.commit)
    }

    private func openLinkedDocument(docUID: String, anchor: String?, _ open: (ReaderWindowModel, DocumentRoute) -> Void) {
        if let route = linkedRoute(docUID: docUID, anchor: anchor) { open(self, route) }
    }

    /// Opens the document in this window as a new history step (Back returns to the one it replaces).
    private func followInSameTab(docUID: String, anchor: String?) {
        if let route = linkedRoute(docUID: docUID, anchor: anchor) { navigate(to: route) }
    }

    /// The first scan's provisional uid of a document became its real one: the same document is renamed in place in
    /// this window's Back and Forward entries and in the current one. No step is pushed, and Back and Forward still
    /// arrive at it.
    func replaceStops(of old: String, with new: String) {
        func renamed(_ route: DocumentRoute) -> DocumentRoute {
            guard route.docUID == old else { return route }
            var next = route
            next.docUID = new
            return next
        }
        let behind = history.back.map(renamed)
        let ahead = history.forward.map(renamed)
        let current = renamed(history.current)
        guard behind != history.back || ahead != history.forward || current != history.current else { return }
        // NavigationHistory only grows by push, so rebuild it: every entry in order (an entry that now equals its
        // neighbour merges into it), then step back over the forward ones.
        var line: [DocumentRoute] = []
        var currentAt = 0
        for (offset, entry) in (behind + [current] + ahead.reversed()).enumerated() {
            if line.last != entry { line.append(entry) }
            if offset == behind.count { currentAt = line.count - 1 }
        }
        var rebuilt = NavigationHistory(line[0])
        for entry in line.dropFirst() { rebuilt.push(entry) }
        for _ in 0 ..< line.count - 1 - currentAt { rebuilt.goBack() }
        history = rebuilt
    }

    /// What Copy Link puts on the pasteboard for a link to a document: its `plumb://` link; the written form otherwise.
    func copyText(for click: ReaderLinkClick) -> String? {
        if case let .openDocument(docUID, anchor) = click.action, let repoID {
            return PlumbLink(target: .document(repoID: repoID, docUID: docUID, anchor: anchor)).url.absoluteString
        }
        return click.action.copyText(for: click.link)
    }
}

extension LinkClickModifiers {
    init(_ flags: NSEvent.ModifierFlags) {
        var result: LinkClickModifiers = []
        if flags.contains(.command) { result.insert(.command) }
        if flags.contains(.option) { result.insert(.option) }
        self = result
    }
}
