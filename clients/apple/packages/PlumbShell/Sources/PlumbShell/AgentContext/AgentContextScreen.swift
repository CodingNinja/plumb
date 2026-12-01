import PlumbClient
import PlumbDesign
import SwiftUI

/// The Agents page (APP_DESIGN 4.5.10 and decisions/pp-12-agents.md): one page for what AI agents do here, with three
/// lenses. "What they read" lists the files each agent loads for a folder and the ones that need a look, "Rules" lists
/// every rule those files give, and "Sessions" lists each time an agent worked here. Each
/// lens opens with one plain sentence; the selected thing's page is on the right.
struct AgentContextScreen: View {
    @Bindable var model: AgentContextModel
    /// The Sessions lens's list; a screen made without one (a snapshot) keeps the plain note.
    var sessions: AgentSessionsModel?
    let now: Date
    let undoToast: UndoToast?
    let undo: () -> Void
    @State private var copied = false
    /// The profile's word register, set by `AgentContextHost`: a reader's page is "AI assistants".
    @Environment(\.wordRegister) private var register

    private var items: [CategoryItem] {
        AgentsLens.allCases.map { CategoryItem(id: $0.rawValue, title: $0.title, symbol: $0.symbolName, count: model.lensCount($0), help: $0.help) }
    }

    private var lensSelection: Binding<String> {
        Binding(get: { model.lens.rawValue }, set: { model.lens = AgentsLens(rawValue: $0) ?? .reads })
    }

    var body: some View {
        DrillContainer(
            collection: collection, rows: model.drillRows(sessions: sessions), state: listState,
            style: DrillFlightStyle(pageTitleFont: Font.ds.title1, detailBackground: Color.ds.bgContent)
        ) { context in
            VStack(spacing: 0) {
                LensHeader(
                    title: PageNames.title(of: .agents, register: register), subtitle: model.subtitle, items: items, selection: lensSelection
                ) {
                    copyButton
                }
                Text(model.lens.intro).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    .frame(maxWidth: .infinity, alignment: .leading).padding(.horizontal, 20).padding(.bottom, DS.Space.s)
                Divider()
                content(context.enter)
            }
        } detail: { context in
            drillDetail(context.key)
        }
        .background(Color.ds.bgContent)
        .modifier(AgentsSearch(model: model))
        .lensTarget(items, selection: lensSelection)
        .overlay(alignment: .bottom) {
            VStack(spacing: DS.Space.s) {
                if let undoToast { UndoToastView(undoToast, onUndo: undo) }
                if let notice = model.problems.notice { FindingsNoticeBar(notice: notice) { model.problems.dismissNotice() } }
            }
            .padding(.bottom, DS.Space.s)
        }
    }

    // MARK: Copy for an AI Agent

    private var copyButton: some View {
        Button {
            TriagePasteboard.general.copy(model.briefText)
            AccessibilityNotification.Announcement(AgentWords.string("agents.action.copied.announce")).post()
            copied = true
            Task {
                try? await Task.sleep(for: .seconds(2))
                copied = false
            }
        } label: {
            Label {
                copied ? Text(ShellText.agentContext("agents.action.copied")) : Text(verbatim: CommandText.copyForAI(register: register))
            } icon: { Image(systemName: copied ? "checkmark" : "doc.on.doc") }
        }
        .disabled(model.phase != .ready)
        .help(Text(ShellText.agentContext("agents.action.copy.help")))
    }

    // MARK: Content

    @ViewBuilder private func content(_ enter: @escaping @MainActor (String) -> Void) -> some View {
        if model.lens == .sessions {
            if let sessions { AgentSessionsOverview(model: sessions, search: model.search, enter: enter) } else { AgentsSessionsNote() }
        } else {
            switch model.phase {
            case .loading:
                StateView.loading()
            case let .indexing(done, total):
                FindingsIndexingView(done: done, total: total)
            case let .failed(error):
                StateView.failure(error) {
                    model.stacks.retry()
                    model.directives.retry()
                }
            case .empty:
                // An empty answer while Plumb is still reading is not "no files": it says so and waits.
                if model.problems.feed.stillChecking {
                    StateView.stillReading(message: ShellText.agentContext("agentContext.reading.message"))
                } else {
                    AgentContextEmptyView()
                }
            case .ready:
                ready(enter)
            }
        }
    }

    @ViewBuilder private func ready(_ enter: @escaping @MainActor (String) -> Void) -> some View {
        if model.searchFoundNothing {
            SearchEmptyView(query: model.search) { model.clearSearch() }
        } else if model.lens == .rules {
            if model.directives.entries.isEmpty {
                StateView.empty(
                    symbol: AgentsLens.rules.symbolName, title: ShellText.agentContext("agents.rules.empty.title"),
                    message: ShellText.agentContext("agents.rules.empty.message")
                )
            } else {
                rulesList(enter)
            }
        } else {
            VStack(spacing: 0) {
                if model.folders.count > 1 {
                    folderBar
                    Divider()
                }
                readsList(enter)
            }
        }
    }

    // MARK: Folder

    private var folderBar: some View {
        HStack(spacing: DS.Space.m) {
            Picker(selection: Binding(get: { model.folder ?? "" }, set: { model.folder = $0 })) {
                ForEach(model.folders, id: \.self) { folder in
                    Text(verbatim: AgentWords.folder(folder)).tag(folder)
                }
            } label: { Text(ShellText.agentContext("agentContext.folder.label")) }
                .pickerStyle(.menu).fixedSize()
            Spacer(minLength: 0)
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
    }

    // MARK: Lists

    private func readsList(_ enter: @escaping @MainActor (String) -> Void) -> some View {
        List(selection: $model.selected) {
            Section {
                ForEach(model.loads, id: \.listID) { load in
                    AgentLoadRow(load: load).tag(AgentContextItem.stack(load.id)).opensOnDoubleClick { enter(AgentDrillKey.key(.stack(load.id))) }
                        .contextMenu {
                            Button { copyFiles(load) } label: { Text(ShellText.agentContext("agentContext.action.copyFiles")) }
                        }
                }
            } header: {
                sectionHeader("agentContext.section.loads")
            }
            let counts = model.problemCounts
            Section {
                if counts.isEmpty {
                    Text(ShellText.agentContext("agentContext.problems.none")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                        .selectionDisabled()
                } else if counts.checked == 0 {
                    // Never "nothing needs a look" while there are guesses still to decide on.
                    Text(ShellText.agentContext("agentContext.problems.noneChecked")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                        .selectionDisabled()
                }
                ForEach(model.checkedProblemRows, id: \.findingID) { row in
                    problemRow(row, enter)
                }
            } header: {
                sectionHeader("agentContext.section.problems", count: counts.checked)
            }
            if counts.possible > 0 {
                Section {
                    ForEach(model.possibleProblemRows, id: \.findingID) { row in
                        problemRow(row, enter)
                    }
                } header: {
                    sectionHeader("agentContext.section.possible", count: counts.possible, help: AgentWords.possibleHelp)
                }
            }
        }
        .listStyle(.inset)
        .opensOnReturn(model.selected) { enter(AgentDrillKey.key($0)) }
        .accessibilityLabel(Text(ShellText.agentContext("agentContext.list.label")))
    }

    private func problemRow(_ row: FindingRow, _ enter: @escaping @MainActor (String) -> Void) -> some View {
        FindingRowView(row: row).tag(AgentContextItem.problem(row.findingID)).opensOnDoubleClick { enter(AgentDrillKey.key(.problem(row.findingID))) }
            .contextMenu { FindingsContextMenu(model: model.problems, ids: [row.findingID]) }
    }

    private func rulesList(_ enter: @escaping @MainActor (String) -> Void) -> some View {
        VStack(spacing: 0) {
            Picker(selection: $model.modality) {
                ForEach(ModalityFilter.allCases) { filter in
                    Text(verbatim: "\(filter.title) \(model.count(filter).formatted())").tag(filter)
                }
            } label: { Text(ShellText.agentContext("agentContext.filter.label")) }
                .pickerStyle(.segmented).labelsHidden()
                .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.s)
            Divider()
            List(selection: $model.selected) {
                ForEach(model.shownDirectives, id: \.directiveListID) { entry in
                    DirectiveRowView(row: entry.row).tag(AgentContextItem.directive(entry.id)).opensOnDoubleClick { enter(AgentDrillKey.key(.directive(entry.id))) }
                        .contextMenu { directiveMenu(entry.row) }
                }
                if model.shownDirectives.isEmpty {
                    Text(ShellText.agentContext("agentContext.directives.none")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                        .selectionDisabled()
                }
            }
            .listStyle(.inset)
            .opensOnReturn(model.selected) { enter(AgentDrillKey.key($0)) }
            .accessibilityLabel(Text(ShellText.agentContext("agents.lens.rules")))
        }
    }

    private func sectionHeader(_ key: String.LocalizationValue, count: Int? = nil, help: String? = nil) -> some View {
        HStack(spacing: DS.Space.s) {
            Text(ShellText.agentContext(key)).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            if let count { Text(count, format: .number).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelTertiary).monospacedDigit() }
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
        .modifier(OptionalHelp(help: help))
    }

    @ViewBuilder private func directiveMenu(_ row: DirectiveRow) -> some View {
        Button { TriagePasteboard.general.copy(row.text) } label: { Text(ShellText.agentContext("agentContext.action.copyRule")) }
        if let path = row.sourcePath, let request = model.openRequest(path: path, docUID: row.docUID, line: row.line), let opening = model.documentOpening {
            Button { opening(request) } label: { Text(ShellText.findings("findings.action.show")) }
        }
    }

    private func copyFiles(_ load: AgentLoad) {
        TriagePasteboard.general.copy(load.files.joined(separator: "\n"))
    }

    // MARK: Detail

    @ViewBuilder private func drillDetail(_ key: String) -> some View {
        if let id = AgentDrillKey.sessionID(key) {
            if let receipt = sessions?.sessions.first(where: { $0.sessionID == id }) { AgentSessionDetail(receipt: receipt) } else { StateView.loading() }
        } else {
            detail.onChange(of: key, initial: true) { _, key in model.selected = AgentDrillKey.item(key) }
        }
    }

    /// The names the narrow column and the announcements use, for the lens that is open.
    private var collection: DrillCollection {
        let title = PageNames.string(of: .agents, register: register)
        switch model.lens {
        case .reads:
            return DrillCollection(id: "agents.reads", title: title, plural: AgentWords.string("agents.drill.plural.reads"), singular: AgentWords.string("agents.drill.singular.reads"))
        case .rules:
            return DrillCollection(id: "agents.rules", title: title, plural: AgentWords.string("agents.drill.plural.rules"), singular: AgentWords.string("agents.drill.singular.rules"))
        case .sessions:
            return DrillCollection(id: "agents.sessions", title: title, plural: AgentWords.string("agents.drill.plural.sessions"), singular: AgentWords.string("agents.drill.singular.sessions"))
        }
    }

    /// What the top line of the narrow column says: never replaces the rows.
    private var listState: DrillListState {
        if model.lens == .sessions {
            switch sessions?.phase {
            case .loading: return .loading
            case .failed: return .failed { if let sessions { Task { await sessions.load() } } }
            default: return .ready
            }
        }
        switch model.phase {
        case .loading: return .loading
        case let .indexing(done, total): return .stillReading(progress: total > 0 ? Double(done) / Double(total) : nil)
        case .failed:
            return .failed {
                model.stacks.retry()
                model.directives.retry()
            }
        default: return .ready
        }
    }

    @ViewBuilder private var detail: some View {
        switch model.selected {
        case let .stack(id):
            if let load = model.load(id) { AgentLoadDetail(model: model, load: load) } else { nothing }
        case let .directive(id):
            if let row = model.directive(id) { DirectiveDetail(model: model, row: row) } else { nothing }
        case .problem:
            FindingDetailPane(model: model.problems, now: now)
        case nil:
            nothing
        }
    }

    private var nothing: some View {
        FindingsNothingSelected(symbol: "text.and.command.macwindow", title: ShellText.agentContext("agentContext.noneSelected"))
            .frame(maxWidth: .infinity, maxHeight: .infinity).background(Color.ds.bgContent)
    }
}

extension ListEntry {
    /// Rows of different sections share one list, so their identities must not collide (two sections with an entry 0).
    var directiveListID: String { "directive-\(id)" }
}

/// The search field of the page: on Sessions it narrows the sessions, on the other lenses the files and rules.
private struct AgentsSearch: ViewModifier {
    let model: AgentContextModel

    func body(content: Content) -> some View {
        content.listSearch(
            text: Bindable(model).search,
            prompt: ShellText.agentContext(model.lens == .sessions ? "agents.sessions.search" : "agentContext.search")
        )
    }
}

/// The Sessions lens on a screen with no sessions list (a snapshot): one honest sentence, no sample data.
struct AgentsSessionsNote: View {
    var body: some View {
        StateView.empty(
            symbol: AgentsLens.sessions.symbolName, title: ShellText.agentContext("agents.sessions.title"),
            message: ShellText.agentContext("agents.sessions.message")
        )
    }
}

/// No agent file at all: say what Plumb looks for and offer a starter (to the clipboard only; Plumb writes nothing).
struct AgentContextEmptyView: View {
    var body: some View {
        StateView.empty(
            symbol: "text.and.command.macwindow", title: ShellText.agentContext("agentContext.empty.title"),
            message: ShellText.agentContext("agentContext.empty.message"),
            action: StateAction(
                title: ShellText.agentContext("agentContext.empty.copyStarter"), help: ShellText.agentContext("agentContext.empty.copyStarter.help"),
                perform: { TriagePasteboard.general.copy(AgentContextModel.starterSnippet) }
            )
        )
    }
}

/// One agent and what it loads here: the files in order, their size, their imports, and what is wrong with them.
struct AgentLoadRow: View {
    let load: AgentLoad

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: AgentWords.agent(load.agent)).font(Font.ds.bodyEmph)
                Text(verbatim: load.files.joined(separator: "  →  ")).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(2).truncationMode(.middle)
                if let origin = load.inheritedFrom {
                    Text(ShellText.agentContext("agentContext.inherited \(AgentWords.folder(origin))")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                }
            }
            Spacer(minLength: DS.Space.s)
            VStack(alignment: .trailing, spacing: DS.Space.xxs) {
                Text(ShellText.agentContext("agentContext.tokens \(Int(load.row.tokensEst))")).font(Font.ds.callout).monospacedDigit()
                if load.imports > 0 {
                    Text(importsText).font(Font.ds.caption).foregroundStyle(load.brokenImports > 0 ? Color.ds.signalWatch : Color.ds.labelSecondary)
                }
                if load.problems > 0 || load.possible > 0 {
                    // What needs a look and what is only possible, each in words and counted apart (the header says the same).
                    HStack(spacing: DS.Space.s) {
                        if load.problems > 0 {
                            Label { Text(verbatim: String(localized: HealthWords.count(load.problems))) } icon: { Image(systemName: "exclamationmark.triangle") }
                                .labelStyle(.titleAndIcon).foregroundStyle(Color.ds.signalWatch)
                                .help(Text(ShellText.agentContext("agentContext.problemsBadge.help")))
                        }
                        if load.possible > 0 {
                            Text(verbatim: AgentWords.possibleCount(load.possible)).foregroundStyle(Color.ds.labelSecondary)
                                .help(Text(verbatim: AgentWords.possibleHelp))
                        }
                    }
                    .font(Font.ds.caption).monospacedDigit()
                }
            }
        }
        .padding(.vertical, DS.Space.xxs)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(AgentWords.agent(load.agent)). \(load.files.joined(separator: ", "))"))
        .accessibilityValue(Text(verbatim: spokenValue))
    }

    private var importsText: String {
        let imports = String(localized: ShellText.agentContext("agentContext.imports \(load.imports)"))
        guard load.brokenImports > 0 else { return imports }
        return imports + " · " + String(localized: ShellText.agentContext("agentContext.imports.broken \(load.brokenImports)"))
    }

    private var spokenValue: String {
        var parts = [String(localized: ShellText.agentContext("agentContext.tokens \(Int(load.row.tokensEst))"))]
        if load.imports > 0 { parts.append(importsText) }
        if load.problems > 0 { parts.append(String(localized: ShellText.agentContext("agentContext.problems.count \(load.problems)"))) }
        if load.possible > 0 { parts.append("\(AgentWords.possibleCount(load.possible)). \(AgentWords.possibleHelp)") }
        return parts.joined(separator: ". ")
    }
}

/// A tooltip that is only there when there is something to say.
private struct OptionalHelp: ViewModifier {
    let help: String?

    @ViewBuilder func body(content: Content) -> some View {
        if let help { content.help(Text(verbatim: help)) } else { content }
    }
}

/// One rule: how firm it is, what it says, where it applies, who wrote it and where.
struct DirectiveRowView: View {
    let row: DirectiveRow

    private var tint: Color {
        switch row.modality {
        case "must", "must_not": Color.ds.accent
        case "info": Color.ds.labelTertiary
        default: Color.ds.labelSecondary
        }
    }

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            DSPill(AgentWords.modality(row.modality), variant: .outline, tint: tint, compact: true).frame(minWidth: 62, alignment: .leading)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: row.text).font(Font.ds.body).lineLimit(3)
                Text(verbatim: subtitle).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(1).truncationMode(.middle)
            }
            Spacer(minLength: DS.Space.s)
            if row.isAbsolute {
                Image(systemName: "exclamationmark.circle").foregroundStyle(Color.ds.signalWatch)
                    .help(Text(ShellText.agentContext("agentContext.absolute.help")))
            }
        }
        .padding(.vertical, DS.Space.xxs)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(AgentWords.modality(row.modality)). \(row.text)"))
        .accessibilityValue(Text(verbatim: spokenValue))
    }

    private var subtitle: String {
        [AgentWords.appliesTo(row.scopeGlob), AgentWords.origin(row.origin), KnowledgeText.place(path: row.sourcePath, line: row.line)]
            .filter { !$0.isEmpty }.joined(separator: " · ")
    }

    private var spokenValue: String {
        var parts = [AgentWords.appliesTo(row.scopeGlob), AgentWords.origin(row.origin), KnowledgeText.place(path: row.sourcePath, line: row.line)]
        if row.isAbsolute { parts.append(AgentWords.string("agentContext.absolute.spoken")) }
        return parts.filter { !$0.isEmpty }.joined(separator: ". ")
    }
}
