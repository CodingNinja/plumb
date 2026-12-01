import PlumbClient
import PlumbDesign
import SwiftUI

/// The Findings screen (APP_DESIGN 4.5.15): the title and count, lenses (All, Safe to archive, Conflicts, Agent files)
/// as capsules, a filter menu, findings grouped by type and the selected finding's card on the right. The lenses took
/// over the four saved filters the sidebar used to list under Findings (decisions/pp-03-lenses.md). Loading, indexing,
/// failure, empty and filtered-to-nothing are each their own state.
struct FindingsScreen: View {
    let model: FindingsModel
    let now: Date
    let undoToast: UndoToast?
    let undo: () -> Void
    /// Opened from a repository's quiet-start banner: a line says why these findings are here and not in Today.
    var heldByQuietStart = false
    /// The profile's word register, set by `FindingsHost` (`followsProfileWording`): a reader's page is "Things to check".
    @Environment(\.wordRegister) private var register
    /// Where the window says we are inside Findings (the window's history); nil in renders and tests.
    @Environment(\.drillPlace) private var environmentPlace
    /// The open group when the window gives no history to keep it in.
    @State private var localPath: DrillPath?
    @State private var returnMemory = DrillReturnMemory()

    /// Only the main Findings page drills in; Safe to archive and Agent Context keep their own layout.
    private var drills: Bool { model.mode == .all }
    private var drill: DrillPlace { environmentPlace ?? .local($localPath) }
    /// The open group's key (a lens), nil on the overview.
    private var openKey: String? { drill.item }

    private var items: [CategoryItem] {
        FindingsLens.allCases.map { lens in
            // The tooltip and VoiceOver hint say what is in it, and how many need a look apart from how many are only possible.
            let split = FindingsLens.split(needsALook: model.lensSplit.needsALook[lens] ?? 0, possible: model.lensSplit.possible[lens] ?? 0)
            let help = [lens.help(register: register), split].compactMap { $0 }.joined(separator: " ")
            return CategoryItem(id: lens.rawValue, title: lens.title(register: register), symbol: lens.symbolName, count: model.lensCounts[lens], help: help)
        }
    }

    private var lensSelection: Binding<String> {
        Binding(get: { model.lens.rawValue }, set: { key in
            let lens = FindingsLens(rawValue: key) ?? .all
            model.lens = lens
            // View > Category and the lens capsules: go into the group, or pick another while one is open.
            guard drills else { return }
            if openKey == nil { drill.enter(lens.rawValue) } else if openKey != lens.rawValue { drill.select(lens.rawValue) }
        })
    }

    var body: some View {
        FindingsFrame(model: model, now: now, undoToast: undoToast, undo: undo) {
            if drills { drillBody } else { legacyBody }
        }
        .environment(\.drillPlace, drill)
        .onChange(of: register) { model.rewordSections() }
        .onChange(of: openKey, initial: true) { _, key in
            // Whichever way a group opened (a card, the narrow column, the window's Back and Forward), it is the lens.
            if drills, let key, let lens = FindingsLens(rawValue: key), model.lens != lens { model.lens = lens }
        }
        .onChange(of: model.searchText) { _, text in
            // Searching from the overview searches every finding: open the full list to show the matches.
            if drills, openKey == nil, !text.isEmpty { model.lens = .all; drill.enter(FindingsLens.all.rawValue) }
        }
        .onAppear {
            // An old route or link to a group (Conflicts, Agent files, Held by Quiet Start) lands inside it.
            if drills, openKey == nil, model.lens != .all { drill.enter(model.lens.rawValue) }
        }
        .listSearch(
            text: Bindable(model).searchText,
            prompt: ShellText.findings(model.lens == .safeToArchive ? "findings.archive.search" : (register == .plain ? "findings.plain.search" : "findings.search.prompt")),
            resultCount: model.visibleCount
        )
        .lensTarget(items, selection: lensSelection)
    }

    /// The group names the narrow column, the announcements and the states use.
    private var collection: DrillCollection {
        let title = PageNames.string(of: .findings(nil), register: register)
        return DrillCollection(id: "findings", title: title, plural: title.lowercased(), singular: String(localized: ShellText.findings("findings.overview.collection.singular")))
    }

    private var drillBody: some View {
        let rows = FindingsLens.allCases.map { FindingsLensRow(lens: $0, model: model, register: register) }
        return DrillContainer(
            collection: collection, rows: rows, state: model.countsArePartial && model.feed.phase == .ready ? .stillReading(progress: nil) : .ready,
            style: DrillFlightStyle(pageTitleFont: Font.ds.pageTitle, detailBackground: Color.ds.bgContent)
        ) { context in
            FindingsOverview(model: model, rows: rows, context: context)
        } detail: { context in
            if let lens = FindingsLens(rawValue: context.key) { lensPage(lens) } else { StateView.loading() }
        }
    }

    /// A group opened: its title and count, the list and the finding's item view beside it.
    private func lensPage(_ lens: FindingsLens) -> some View {
        VStack(spacing: 0) {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: lens.title(register: register)).font(Font.ds.pageTitle).foregroundStyle(Color.ds.labelPrimary)
                        .accessibilityAddTraits(.isHeader).drillPageTitle()
                    Text(verbatim: subtitle).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
                Spacer(minLength: 0)
                FindingsFilterMenu(model: model)
            }
            .padding(.horizontal, 20).padding(.vertical, 12)
            lensNotes
            Divider()
            content
            if model.lens == .safeToArchive, model.visibleCount > 0 {
                Divider()
                ArchiveActionBar(model: model)
            }
        }
    }

    @ViewBuilder private var lensNotes: some View {
        if model.lens == .safeToArchive {
            ArchiveLensNote(model: model).padding(.horizontal, 20).padding(.bottom, DS.Space.s)
        } else if heldByQuietStart {
            Text(ShellText.findings("findings.quietStart.note")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                .frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 20).padding(.bottom, DS.Space.s)
        }
    }

    /// The page as it was before the drill-in: lens capsules above the list (Safe to archive and Agent Context).
    private var legacyBody: some View {
        VStack(spacing: 0) {
            LensHeader(title: PageNames.title(of: .findings(nil), register: register), subtitle: subtitle, items: items, selection: lensSelection) {
                FindingsFilterMenu(model: model)
            }
            lensNotes
            Divider()
            content
            if model.lens == .safeToArchive, model.visibleCount > 0 {
                Divider()
                ArchiveActionBar(model: model)
            }
        }
    }

    @ViewBuilder private var content: some View {
        if model.visibleCount == 0, !model.searchText.isEmpty {
            SearchEmptyView(query: model.searchText) { model.searchText = "" }
        } else if model.visibleCount == 0 {
            FindingsEmptyView(
                kind: emptyKind, checkedAt: model.feed.checkedAt, now: now, clearFilters: { model.clearFilters() },
                showAll: model.lens == .all ? nil : { model.lens = .all }
            )
        } else {
            FindingsSplit(model: model, now: now)
        }
    }

    private var emptyKind: FindingsEmptyView.Kind {
        if model.hasFilters { return .filtered }
        if model.feed.stillChecking { return .stillChecking }
        switch model.lens {
        case .all: return .healthy
        case .safeToArchive: return .nothingToArchive
        case .conflicts: return .noConflicts
        case .agentFiles: return .noAgentFileFindings
        case .quietStart: return .nothingHeld
        }
    }

    /// "12 need a look" (the open findings, in the shared words), or the plain count when the filters show something
    /// else; "Conflicts · 3 need a look" inside a lens.
    private var subtitle: String {
        let n = model.visibleCount
        let openOnly = model.stateChoices == [.open] && model.lens != .safeToArchive
        let counts = openOnly ? String(localized: HealthWords.count(n)) : String(localized: register == .plain ? ShellText.findings("findings.plain.count \(n)") : ShellText.findings("findings.count \(n)"))
        let line = model.lens == .all ? counts : String(localized: ShellText.findings("findings.subtitle.lens \(model.lens.title(register: register)) \(counts)"))
        // The sidebar counts every open finding; this page counts the ones it has loaded so far, and says so.
        guard model.countsArePartial else { return line }
        return String(localized: ShellText.findings("findings.counts.partial \(line)"))
    }
}

/// The list on the left and the detail on the right, in a native split view.
struct FindingsSplit: View {
    let model: FindingsModel
    let now: Date

    var body: some View {
        HSplitView {
            FindingsListColumn(model: model).frame(minWidth: 240, idealWidth: 400)
            FindingDetailPane(model: model, now: now).frame(minWidth: 240, idealWidth: 440, maxWidth: .infinity)
        }
    }
}

/// The states every Findings screen shares around its content, and the notice and undo toast under it.
struct FindingsFrame<Content: View>: View {
    let model: FindingsModel
    let now: Date
    let undoToast: UndoToast?
    let undo: () -> Void
    @ViewBuilder let content: () -> Content

    var body: some View {
        switch model.feed.phase {
        case .loading:
            StateView.loading()
        case let .indexing(done, total):
            FindingsIndexingView(done: done, total: total)
        case let .failed(error):
            StateView.failure(error) { model.feed.retry() }
        case .ready:
            content()
                .overlay(alignment: .bottom) {
                    VStack(spacing: DS.Space.s) {
                        if let undoToast { UndoToastView(undoToast, onUndo: undo) }
                        if let notice = model.notice {
                            if notice == .couldNotSave {
                                TodayNoticeLine(text: notice.text, dismiss: { model.dismissNotice() }, retry: { model.retryFailedJudgment() })
                            } else {
                                FindingsNoticeBar(notice: notice) { model.dismissNotice() }
                            }
                        }
                    }
                    .padding(.bottom, DS.Space.s)
                }
        }
    }
}

/// "Why did you mark this intentional?": the optional reason of "Mark intentional…" (↩ saves, Esc cancels).
struct FindingReasonSheet: View {
    @Bindable var model: FindingsModel

    var body: some View {
        if let prompt = model.reasonPrompt {
            VStack(alignment: .leading, spacing: DS.Space.m) {
                Text(ShellText.findings("findings.reason.title")).font(Font.ds.title3)
                TextField(
                    text: Binding(get: { prompt.reason }, set: { model.reasonPrompt?.reason = $0 }), axis: .vertical
                ) { Text(ReasonPrompt.placeholder) }
                    .lineLimit(2 ... 5)
                    .textFieldStyle(.roundedBorder)
                    .onSubmit { model.saveReason() }
                if !prompt.isWithinLimit {
                    Text(ShellText.findings("findings.reason.tooLong \(ReasonPrompt.maxLength)")).font(Font.ds.caption).foregroundStyle(Color.ds.signalAct)
                }
                HStack {
                    Spacer()
                    Button { model.cancelReason() } label: { Text(ShellText.findings("findings.reason.cancel")) }.keyboardShortcut(.cancelAction)
                    Button { model.saveReason() } label: { Text(ShellText.findings("findings.reason.save")) }
                        .keyboardShortcut(.defaultAction).disabled(!prompt.isWithinLimit)
                }
            }
            .padding(DS.Space.l)
            .frame(minWidth: 360, idealWidth: 420)
        }
    }
}
