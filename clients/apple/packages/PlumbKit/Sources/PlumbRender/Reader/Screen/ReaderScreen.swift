#if os(macOS)
    import PlumbClient
    import PlumbDesign
    import SwiftUI

    /// The reader's content, without chrome (APP_DESIGN 4.5.9, 4.5.24): banners, the header, the text, and every state
    /// the session can be in. Toolbar, inspector placement, sheets and commands belong to the chrome (m6b-27), which
    /// hands in the actions the buttons here call. The screen sits on solid paper, never glass (APP_DESIGN 5.1, 5.2).
    public struct ReaderScreen: View {
        let session: ReaderSession
        let extensions: RenderExtensions
        /// Nil for a screen with a plain extension set: no gutter, code controls or callout host.
        let composition: ReaderComposition?
        let branch: String?
        let actions: ReaderScreenActions
        let clock: any ReaderClock

        @Environment(\.locale) private var locale
        @Environment(\.timeZone) private var timeZone
        @Environment(\.undoManager) private var undoManager
        /// The profile's wording (pp-07); `@AppStorage` redraws the screen the moment Settings changes the profile.
        @AppStorage(ReaderWording.profileKey) private var profileRawValue: String = ""
        @Environment(\.readerWording) private var wordingOverride
        @Environment(\.readerHeaderAccessory) private var headerAccessory

        private var wording: ReaderWording { wordingOverride ?? ReaderWording(profileRawValue: profileRawValue) }

        public init(
            session: ReaderSession,
            composition: ReaderComposition = ReaderComposition(),
            branch: String? = nil,
            actions: ReaderScreenActions = .none,
            clock: any ReaderClock = SystemReaderClock()
        ) {
            self.session = session
            self.composition = composition
            extensions = composition.extensions
            self.branch = branch
            self.actions = actions
            self.clock = clock
        }

        /// A screen over a plain extension set (for example `.core`): no gutter pins, code controls or callout host.
        public init(
            session: ReaderSession,
            extensions: RenderExtensions,
            branch: String? = nil,
            actions: ReaderScreenActions = .none,
            clock: any ReaderClock = SystemReaderClock()
        ) {
            self.session = session
            self.extensions = extensions
            composition = nil
            self.branch = branch
            self.actions = actions
            self.clock = clock
        }

        private var formatting: ReaderFormatting {
            ReaderFormatting(locale: locale, timeZone: timeZone, now: clock.now)
        }

        /// A past commit reads on the archival paper.
        private var paper: Color { session.context.archival ? Color.ds.bgReaderArchival : Color.ds.bgReader }

        public var body: some View {
            VStack(spacing: 0) {
                ForEach(ReaderBannerModel.models(detail: session.detail, state: session.state, formatting: formatting, wording: wording)) { banner in
                    ReaderBanner(banner, actions: actions)
                }
                content
            }
            .background(paper)
            .onAppear { session.undoManager = undoManager }
            .onChange(of: undoManager) { _, new in session.undoManager = new }
        }

        @ViewBuilder private var content: some View {
            if let failure = session.installError {
                ReaderUnavailableView(message: failure.message, retry: { Task { await session.reopen() } })
            } else {
                states
            }
        }

        @ViewBuilder private var states: some View {
            switch session.state {
            case .idle:
                ReaderCaption(text: String(localized: "reader.state.idle", table: "ReaderScreen", bundle: .module))
            case .loading:
                if session.document != nil {
                    page
                } else {
                    loadingCaption
                }
            case .loaded, .deletedSinceIndex:
                if session.document != nil {
                    page
                } else {
                    loadingCaption
                }
            case .emptyFile:
                VStack(spacing: 0) {
                    header
                    column { ReaderEmptyFileView(text: emptyFileText, finding: emptyFileFinding) }
                    Spacer(minLength: 0)
                }
                .task { await session.panels?.findings.load() }
            case .tooLarge:
                VStack(spacing: 0) {
                    header
                    if let source = session.panels?.source {
                        ReaderSourceView(note: session.tooLargeNote, source: source)
                    }
                }
            case let .error(error, _) where error.kind == .indexing && session.document == nil:
                // Not indexed yet is not "can't find" (b2-16): say so with progress, and open it again on its own.
                VStack(spacing: 0) {
                    header
                    if let progress = error.indexProgress {
                        column {
                            ReaderIndexingView(
                                progress: progress, appears: ReaderIndexingText.document, style: .page,
                                backend: session.backend, refresh: { await reopen() }
                            )
                            .padding(.top, DS.Space.xl)
                        }
                    }
                    Spacer(minLength: 0)
                }
            case let .error(error, _) where session.document == nil:
                // Nothing to read: the whole pane says what happened and offers Try Again.
                ReaderUnavailableView(message: error.message, retry: { Task { await session.reopen() } }, locate: actions.locate)
            case let .error(error, _):
                VStack(spacing: 0) {
                    ReaderErrorView(message: error.message, retry: { Task { await session.reopen() } }, locate: actions.locate)
                    header
                    text
                }
            }
        }

        private func reopen() async {
            guard let target = session.target else { return }
            await session.open(scope: target.scope, docUID: target.docUID)
        }

        private var loadingCaption: some View {
            ReaderLoadingView(text: String(localized: "reader.state.loading", table: "ReaderScreen", bundle: .module))
        }

        private var page: some View {
            VStack(spacing: 0) {
                header
                text
            }
        }

        @ViewBuilder private var text: some View {
            if let document = session.document {
                ReaderTextRepresentable(
                    session: session,
                    extensions: extensions,
                    composition: composition,
                    document: document,
                    renderContext: session.context,
                    layoutGeneration: session.layoutGeneration,
                    overlays: session.visibleOverlays,
                    claimsLens: session.claimsLens,
                    aiEnabled: session.aiAvailable,
                    evidence: session.evidenceFocus
                )
            }
        }

        @ViewBuilder private var header: some View {
            if let detail = session.detail {
                column {
                    ReaderHeader(
                        ReaderHeaderModel(
                            detail: detail, frontmatter: session.document?.meta.frontmatter, branch: branch, formatting: formatting,
                            statements: ReaderSentenceModel.Inputs(
                                overlays: session.overlays, isReady: session.overlaysReady,
                                failed: session.overlaysError != nil, aiAvailable: session.aiAvailable
                            ),
                            wording: wording
                        ),
                        openSuccessor: actions.openSuccessor,
                        showFindings: actions.showFindings,
                        statements: ReaderStatementsContext(
                            session: session, formatting: formatting,
                            // Without a window that opens one finding, the list opens the Findings tab.
                            openFinding: openFinding
                        ),
                        statementsRequest: session.statementsRequest
                    )
                    .padding(.top, DS.Space.xl)
                    .padding(.bottom, DS.Space.m)
                }
                // The host's line under the title (the AI one-liner, m89-15); the present version only.
                if let headerAccessory, !session.context.archival {
                    column { headerAccessory(detail.docUID) }
                }
            }
        }

        /// Opens one finding where the window can; otherwise the Findings tab (the finding is in it).
        private var openFinding: (@MainActor (String) -> Void)? {
            if let open = actions.openFinding { return open }
            guard let show = actions.showFindings else { return nil }
            return { @MainActor _ in show() }
        }

        /// Lays content in the text column: the same measure and centring as the text below, so the header lines up.
        private func column(@ViewBuilder _ content: () -> some View) -> some View {
            let margin = ReaderColumnLayout.Idiom.mac.sidePadding + DS.Reader.gutter
            return content()
                .padding(.horizontal, margin)
                .frame(maxWidth: DSReaderTypography(baseSize: session.baseSize).measure + 2 * margin)
                .frame(maxWidth: .infinity)
        }

        private var emptyFileText: String {
            guard let provenance = session.detail?.provenance, let actor = provenance.createdBy else {
                return String(localized: "reader.state.empty", table: "ReaderScreen", bundle: .module)
            }
            let age = provenance.createdAt.map { formatting.age($0) } ?? ""
            return String(localized: "reader.state.empty.created \(actor.name) \(age)", table: "ReaderScreen", bundle: .module)
        }

        private var emptyFileFinding: FindingRow? {
            session.panels?.findings.items.first { $0.ruleID == "quality.empty_document" }
        }
    }

    extension EnvironmentValues {
        /// A line the host shows under the reader's header for the document with this uid (nil: none). PlumbRender
        /// knows nothing of what it is; the Mac app puts the document's AI one-liner here (m89-15).
        @Entry public var readerHeaderAccessory: (@MainActor (String) -> AnyView)?
    }
#endif
