import Foundation
import PlumbClient
import PlumbDesign
import SwiftUI
#if canImport(AppKit)
    import AppKit
#endif

/// The reader inspector's five tabs (the fifth is shown as "Verification"; `lock` is its internal name) (APP_DESIGN 4.5.9).
public enum InspectorTab: String, CaseIterable, Identifiable, Sendable, Hashable {
    case about, links, history, findings, lock

    public var id: String { rawValue }

    /// The tooltip: what the tab shows, in plain words (the tab itself is only an icon).
    public var help: String {
        switch self {
        case .about: InspectorText.string("tab.about.help", "About: who wrote this document, when, and how far it can be trusted.")
        case .links: InspectorText.string("tab.links.help", "Links: the documents and code this one connects to.")
        case .history: InspectorText.string("tab.history.help", "History: every change to this document, newest first.")
        case .findings: ReaderWording.technical.findingsTabHelp
        case .lock: InspectorText.string("tab.lock.help", "Verification: when this document was last checked against its code, and whether any of it has changed since.")
        }
    }

    public var title: String {
        switch self {
        case .about: InspectorText.string("tab.about", "About")
        case .links: InspectorText.string("tab.links", "Links")
        case .history: InspectorText.string("tab.history", "History")
        case .findings: ReaderWording.technical.findingsName
        case .lock: InspectorText.string("tab.lock", "Verification")
        }
    }

    /// The tab's name in the profile's wording (the findings tab is "Things to check" for a reader).
    func title(wording: ReaderWording) -> String { self == .findings ? wording.findingsName : title }

    /// The tab's tooltip in the profile's wording.
    func help(wording: ReaderWording) -> String { self == .findings ? wording.findingsTabHelp : help }
}

/// The inspector's tab switcher, as Xcode's inspector: a row of SF Symbol tabs, the chosen one in the accent colour,
/// each with its name as a tooltip and its VoiceOver label. Text segments ("About | Links | History | Findings | Lock")
/// clipped at the inspector's minimum width (PO, b2-40); five icons fit at any width the column allows.
struct InspectorTabPicker: View {
    @Binding var selection: InspectorTab
    private let reading = ReaderWordingReading()

    private var label: String { InspectorText.string("tab.picker", "Inspector") }

    var body: some View {
        HStack(spacing: 2) {
            ForEach(InspectorTab.allCases) { tab in
                let selected = tab == selection
                Button {
                    selection = tab
                } label: {
                    Image(systemName: tab.symbolName)
                        .symbolVariant(selected ? .fill : .none)
                        .font(.system(size: 13))
                        .frame(width: 28, height: 22)
                        .foregroundStyle(selected ? Color.accentColor : Color.secondary)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(tab.help(wording: reading.wording))
                .accessibilityLabel(tab.title(wording: reading.wording))
                .accessibilityAddTraits(selected ? .isSelected : [])
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.bottom, 4)
        .overlay(alignment: .bottom) { Divider() }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(label)
    }
}

extension InspectorTab {
    /// The tab's symbol (Xcode's inspector shows its tabs as icons).
    var symbolName: String {
        switch self {
        case .about: "info.circle"
        case .links: "link"
        case .history: "clock"
        case .findings: "stethoscope"
        case .lock: "lock"
        }
    }
}

/// What the inspector asks the rest of the app to do. Each closure is optional: an action nobody wired is not drawn.
public struct ReaderInspectorActions {
    /// Open another document (a link, an "informed by" entry).
    public var openDocument: ((String) -> Void)?
    /// Open the version at a commit on the archival background ("View at this commit").
    public var viewAtCommit: ((String) -> Void)?
    /// Show the implementation panel.
    public var showImplementation: (() -> Void)?
    /// Show a finding's evidence in the document: the Open button of a finding card, and choosing the card.
    public var openFinding: ((FindingRow) -> Void)?
    /// Open the Verify sheet.
    public var verify: (() -> Void)?
    /// Put text on the pasteboard (the fix prompt). The default writes to the general pasteboard.
    public var copyText: (String) -> Void

    public init(
        openDocument: ((String) -> Void)? = nil,
        viewAtCommit: ((String) -> Void)? = nil,
        showImplementation: (() -> Void)? = nil,
        openFinding: ((FindingRow) -> Void)? = nil,
        verify: (() -> Void)? = nil,
        copyText: @escaping (String) -> Void = ReaderInspectorActions.copyToPasteboard
    ) {
        self.openDocument = openDocument
        self.viewAtCommit = viewAtCommit
        self.showImplementation = showImplementation
        self.openFinding = openFinding
        self.verify = verify
        self.copyText = copyText
    }

    public static func copyToPasteboard(_ text: String) {
        #if canImport(AppKit)
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(text, forType: .string)
        #endif
    }
}

/// The reader's inspector content: a tab picker (About, Links, History, Findings, Lock) over the open document's
/// data. The container (the window's inspector pane) is not part of it. Every tab fills as its data arrives and says
/// so in a static caption; nothing here spins.
public struct ReaderInspector: View {
    private let session: ReaderSession
    private let actions: ReaderInspectorActions
    private let boundTab: Binding<InspectorTab>?
    @State private var ownTab: InspectorTab = .about
    private let reading = ReaderWordingReading()
    @State private var selectedFinding: String?
    /// One sentence under the findings: what the last action did ("Fix copied", "Saved") or why it did not happen.
    @State private var notice: String?
    @Environment(\.undoManager) private var undoManager
    @Environment(\.locale) private var locale
    @Environment(\.timeZone) private var timeZone

    public init(session: ReaderSession, tab: Binding<InspectorTab>? = nil, actions: ReaderInspectorActions = ReaderInspectorActions()) {
        self.session = session
        self.actions = actions
        boundTab = tab
    }

    private var tab: Binding<InspectorTab> { boundTab ?? $ownTab }

    private var format: InspectorFormat { InspectorFormat(now: session.clock.now, locale: locale, timeZone: timeZone) }

    private struct LoadKey: Hashable {
        var tab: InspectorTab
        var panels: ObjectIdentifier?
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            InspectorTabPicker(selection: tab)
            content
            // Where the page's checks are explained, not on every page: AI is off, so only checks that don't need it show.
            if let footnote = session.aiOffFootnote, tab.wrappedValue == .about || tab.wrappedValue == .findings {
                InspectorCaption(footnote)
                    .accessibilityIdentifier("inspector.aiOffNote")
            }
            if let notice {
                InspectorCaption(notice)
                    .accessibilityIdentifier("inspector.notice")
            }
            if case let .failed(error) = session.intentPhase {
                InspectorFailure(error: error, retry: nil)
            }
        }
        .onAppear { session.undoManager = undoManager }
        .onChange(of: undoManager) { _, new in session.undoManager = new }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .task(id: LoadKey(tab: tab.wrappedValue, panels: session.panels.map(ObjectIdentifier.init))) {
            await load(tab.wrappedValue)
        }
        // Open Finding in the statements list: choose that card here (also when the inspector has just opened).
        .task(id: session.findingRequest) { showRequestedFinding() }
    }

    @ViewBuilder
    private var content: some View {
        switch tab.wrappedValue {
        case .about: scrolling { about }
        case .links: links
        case .history: scrolling { history }
        case .findings: scrolling { findings }
        case .lock: scrolling { lock }
        }
    }

    private func scrolling(@ViewBuilder _ content: () -> some View) -> some View {
        ScrollView { content().frame(maxWidth: .infinity, alignment: .leading) }
    }

    private func load(_ tab: InspectorTab) async {
        guard let panels = session.panels else { return }
        switch tab {
        case .about: break
        case .links: await panels.connections().load()
        case .history: await panels.history.load()
        case .findings: await panels.findings.load()
        case .lock: await panels.loadVerification()
        }
    }

    // MARK: About

    @ViewBuilder private var about: some View {
        if let detail = session.detail {
            InspectorAboutView(
                model: InspectorAboutModel(detail: detail, overlays: session.overlays, format: format),
                actions: InspectorAboutActions(
                    showTab: { tab.wrappedValue = $0 },
                    openDocument: actions.openDocument,
                    showImplementation: actions.showImplementation,
                    verify: actions.verify
                )
            )
        } else {
            InspectorCaption(InspectorText.string("about.loading", "Reading document details…"))
        }
    }

    // MARK: Links, History

    @ViewBuilder private var links: some View {
        if let panels = session.panels {
            let loader = panels.connections()
            if let progress = loader.indexingProgress {
                ReaderIndexingView(progress: progress, appears: ReaderIndexingText.links, backend: panels.backend, refresh: { await loader.refresh() })
            } else {
                InspectorLinksView(
                    state: loader.inspectorState,
                    openDocument: actions.openDocument,
                    loadMore: { Task { await loader.loadMore() } },
                    retry: { Task { await loader.reload() } }
                )
            }
        } else {
            InspectorCaption(InspectorText.string("links.loading", "Reading links…"))
        }
    }

    @ViewBuilder private var history: some View {
        if let panels = session.panels {
            let loader = panels.history
            let current = session.detail?.clocks.age.changedCommit
            let source = loader.inspectorState
            if let progress = loader.indexingProgress {
                ReaderIndexingView(progress: progress, appears: ReaderIndexingText.history, backend: panels.backend, refresh: { await loader.refresh() })
            } else {
                InspectorHistoryView(
                    state: source.mapItems { InspectorHistoryRow($0, currentCommit: current, format: format) },
                    viewAtCommit: actions.viewAtCommit,
                    loadMore: { Task { await loader.loadMore() } },
                    retry: { Task { await loader.reload() } }
                )
            }
        } else {
            InspectorCaption(InspectorText.string("history.loading", "Reading history…"))
        }
    }

    // MARK: Findings

    @ViewBuilder private var findings: some View {
        if let panels = session.panels {
            let loader = panels.findings
            let chosen = selectedFinding
            if let progress = loader.indexingProgress {
                ReaderIndexingView(progress: progress, appears: reading.wording.findingsAppearWhenDone, backend: panels.backend, refresh: { await loader.refresh() })
            } else {
                InspectorFindingsView(
                    state: loader.inspectorState,
                    details: panels.findingDetails,
                    selectedID: chosen,
                    available: chosen.flatMap { panels.findingDetails[$0] }.map(session.availableActions(for:)) ?? [],
                    actions: InspectorFindingActions(
                        open: actions.openFinding,
                        copyFixPrompt: { row in copyFixPrompt(row) },
                        judge: { action, row in judge(action, row) },
                        select: { row in select(row) }
                    ),
                    now: session.clock.now,
                    loadMore: { Task { await loader.loadMore() } },
                    retry: { Task { await loader.reload() } }
                )
            }
        } else {
            InspectorCaption(reading.wording.findingsLoading)
        }
    }

    private func showRequestedFinding() {
        guard let request = session.takeFindingRequest() else { return }
        tab.wrappedValue = .findings
        selectedFinding = request.findingID
        let findingID = request.findingID
        // Not tied to the task that started it: taking the request changes the task's id, which cancels that task.
        Task { @MainActor in
            _ = try? await session.loadFinding(findingID)
            await session.panels?.findings.load()
            if let row = session.panels?.findings.inspectorState.items.first(where: { $0.findingID == findingID }) {
                actions.openFinding?(row)
            }
        }
    }

    private func select(_ row: FindingRow) {
        selectedFinding = selectedFinding == row.findingID ? nil : row.findingID
        guard selectedFinding != nil else { return }
        // Choosing a finding also shows where it is: the host marks the lines that caused it.
        actions.openFinding?(row)
        Task { _ = try? await session.loadFinding(row.findingID) }
    }

    private func copyFixPrompt(_ row: FindingRow) {
        let copy = actions.copyText
        notice = nil
        Task {
            do {
                copy(try await session.fixPrompt(findingID: row.findingID))
                notice = reading.wording.fixCopiedNotice
            } catch {
                notice = InspectorText.string("finding.copy.failed", "Plumb couldn't copy the fix. Try again.")
            }
        }
    }

    /// Records a judgment. The session registers it with the window's Undo (Edit menu), and this says it was saved; a
    /// failure shows under the list with the reason (the session's error line).
    private func judge(_ action: ReaderFindingAction, _ row: FindingRow) {
        notice = nil
        Task {
            do {
                _ = try await session.apply(action, toFinding: row.findingID)
                notice = InspectorText.string("finding.judged", "Saved. You can undo this from the Edit menu.")
            } catch {
                // `session.intentPhase` holds the sentence and is drawn below.
            }
        }
    }

    // MARK: Lock

    @ViewBuilder private var lock: some View {
        if let panels = session.panels {
            if let progress = panels.verificationError?.indexProgress {
                ReaderIndexingView(
                    progress: progress,
                    appears: ReaderIndexingText.lock,
                    backend: panels.backend,
                    refresh: { _ = await panels.loadVerification(force: true) }
                )
            } else {
                InspectorLockView(phase: lockPhase(panels), verify: actions.verify, retry: { Task { await panels.loadVerification(force: true) } })
            }
        } else {
            InspectorCaption(InspectorText.string("lock.loading", "Reading the verification…"))
        }
    }

    private func lockPhase(_ panels: ReaderPanels) -> InspectorLockView.Phase {
        if let info = panels.verification {
            return InspectorLockModel(info, format: format).map(InspectorLockView.Phase.locked) ?? .none
        }
        if let error = panels.verificationError {
            return .failed(error)
        }
        return .loading
    }
}
