import PlumbClient
import PlumbDesign
import SwiftUI

/// The toolbar Scope pill (APP_DESIGN §4.2): a system `Menu` listing worktrees, tracked branches and tags with their
/// "Not yet in main" deltas, and "Pick a commit or tag…", which opens a small system sheet with a search field over
/// `scopes.list`. It is chrome: no glass pills, no custom colours. Hidden in "All repositories".
/// VoiceOver reads it as a pop-up button: "Scope, main, 3 uncommitted changes, pop-up button", with the hint
/// "Choose a branch, worktree or tag to look at". The accessibility modifiers sit on the Menu itself: flattening the
/// label inside it dropped the press action ("Action is missing", SCP-01).
public struct ScopePill: View {
    private let model: ScopeModel

    public init(model: ScopeModel) {
        self.model = model
    }

    public var body: some View {
        if !model.window.isAllRepositories {
            pill
                .task(id: model.window.repo) { await model.reload() }
                .sheet(isPresented: Bindable(model).isPickerPresented) { ScopePicker(model: model) }
        }
    }

    private var pill: some View {
        Menu {
            menuContents
        } label: {
            HStack(spacing: DS.Space.xs) {
                if model.isNonDefault {
                    Image(systemName: "arrow.triangle.branch")
                }
                Text(verbatim: model.pillTitle).font(.ds.body)
            }
        }
        .menuIndicator(.visible)
        .help(Text(verbatim: model.pillHelp))
        .accessibilityLabel(Text(verbatim: model.pillAccessibilityLabel))
        .accessibilityValue(Text(verbatim: model.pillAccessibilityValue))
        .accessibilityHint(Text(ShellText.scope("scope.pill.hint")))
    }

    @ViewBuilder var menuContents: some View {
        if model.error != nil {
            // A failed load says so, in a dimmed line, and offers the retry (not only "Pick a commit or tag…").
            let anyRows = !model.rows.isEmpty
            Button(ShellText.scope(anyRows ? "scope.menu.error_partial" : "scope.menu.error")) {}.disabled(true)
            Button(ShellText.scope("scope.menu.retry")) { Task { await model.reload() } }
            Divider()
        }
        if !model.worktrees.isEmpty {
            Section(ShellText.scope("scope.menu.worktrees")) { rows(model.worktrees) }
        }
        if !model.branches.isEmpty {
            Section(ShellText.scope("scope.menu.branches")) { rows(model.branches) }
        }
        if !model.tags.isEmpty {
            Section(ShellText.scope("scope.menu.tags")) { rows(model.tags) }
        }
        notReadContents
        mergedContents
        Divider()
        if model.isTruncated {
            Button(ShellText.scope("scope.menu.truncated \(model.rows.count)")) {}.disabled(true)
        }
        Button(ShellText.scope("scope.menu.pick")) { model.open() }
    }

    /// Branches and copies Plumb has not read: each says so and offers "Index Now" (a plain "Read Now" in words); one
    /// being read says so; one the settings keep out says that, greyed.
    @ViewBuilder private var notReadContents: some View {
        let notRead = model.notIndexedRows
        if let failed = model.readError {
            Text(verbatim: failed)
        }
        if !notRead.isEmpty {
            Section(ShellText.scope("scope.menu.not_read")) {
                ForEach(notRead, id: \.scope) { row in
                    if model.isReading(row) {
                        Button(ShellText.scope("scope.row.reading \(row.label)")) {}.disabled(true)
                    } else if model.canIndexNow(row) {
                        Button(ShellText.scope("scope.row.read_now \(row.label)")) { model.indexNow(row) }
                            .help(Text(ShellText.scope("scope.row.read_now_help \(row.label)")))
                    } else {
                        Button {} label: { Text(verbatim: ScopeModel.rowTitle(row)) }.disabled(true)
                            .help(Text(ShellText.scope("scope.row.not_read_off_help")))
                    }
                }
            }
        }
    }

    /// Merged worktrees, greyed and not selectable (an unavailable item stays visible and disabled, as in Finder and
    /// Mail's menus). A few sit in a section; many fold into one submenu so the live rows stay in reach.
    @ViewBuilder private var mergedContents: some View {
        let merged = model.mergedWorktrees
        if merged.count > ScopeModel.mergedInlineLimit {
            let shown = Array(merged.prefix(ScopeModel.mergedMenuLimit))
            Menu(ShellText.scope("scope.menu.merged_count \(merged.count)")) {
                rows(shown)
                if merged.count > shown.count {
                    Text(ShellText.scope("scope.menu.merged_more \(merged.count - shown.count)"))
                }
            }
        } else if !merged.isEmpty {
            Section(ShellText.scope("scope.menu.merged")) { rows(merged) }
        }
    }

    /// One single-choice group: a system inline `Picker`, so the current row carries the standard check mark.
    private func rows(_ rows: [ScopeRow]) -> some View {
        Picker(selection: choice(in: rows)) {
            ForEach(rows, id: \.scope) { row in
                Text(verbatim: ScopeModel.rowTitle(row))
                    .tag(Optional(row.scope))
                    .disabled(ScopeModel.isMerged(row))
            }
        } label: {
            Text(ShellText.scope("scope.pill.a11y_label"))
        }
        .pickerStyle(.inline)
        .labelsHidden()
    }

    /// The checked row of one group: the window's scope when it is one of these rows; choosing a row switches to it.
    private func choice(in rows: [ScopeRow]) -> Binding<Scope?> {
        Binding(
            get: { rows.first(where: model.isCurrent)?.scope },
            set: { scope in
                if let row = rows.first(where: { $0.scope == scope }) { model.select(row) }
            }
        )
    }
}

/// A row of the picker: a fixed check column keeps the names aligned, current row or not. It is a plain list row (the
/// list supplies the selection, the highlight and the VoiceOver role); a merged worktree is dimmed and cannot be chosen.
private struct ScopePickerRow: View {
    let model: ScopeModel
    let row: ScopeRow

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Image(systemName: "checkmark")
                .opacity(model.isCurrent(row) ? 1 : 0)
                .accessibilityHidden(true)
            Text(verbatim: ScopeModel.rowTitle(row))
                .foregroundStyle(ScopeModel.isMerged(row) ? .secondary : .primary)
            Spacer(minLength: 0)
            if model.isReading(row) {
                ProgressView().controlSize(.small)
                Text(ShellText.scope("scope.row.reading_short")).font(.ds.caption).foregroundStyle(.secondary)
            } else if model.canIndexNow(row) {
                Button(ShellText.scope("scope.row.read_now_short")) { model.indexNow(row) }
                    .controlSize(.small)
                    .help(Text(ShellText.scope("scope.row.read_now_help \(row.label)")))
            }
        }
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(model.isCurrent(row) ? .isSelected : [])
        .selectionDisabled(ScopeModel.isMerged(row))
    }
}

/// "Pick a commit or tag…" and ⇧⌘B (Open Quickly's shape): a search field over `scopes.list` and the matching rows.
/// The first row is highlighted; the arrow keys move the highlight while the field keeps focus; Return or a double
/// click switches (so does the default "Switch" button); Esc cancels. It has a model of its own (`list`), so typing
/// here never filters or reloads the toolbar menu.
struct ScopePicker: View {
    let model: ScopeModel
    @State private var list: ScopeModel
    @State private var text = ""
    @State private var highlighted: Scope?
    @FocusState private var searchFocused: Bool

    /// `list` is the picker's own model; tests pass one that is already loaded.
    init(model: ScopeModel, list: ScopeModel? = nil) {
        self.model = model
        let own = list ?? model.makePickerModel()
        _list = State(initialValue: own)
        // A list that already has rows (tests) starts with its first choosable row highlighted.
        _highlighted = State(initialValue: own.rows.first { !ScopeModel.isMerged($0) }?.scope)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(ShellText.scope("scope.picker.title")).font(.ds.sectionLabel)
            TextField(ShellText.scope("scope.picker.search"), text: $text)
                .textFieldStyle(.roundedBorder)
                .focused($searchFocused)
                .onSubmit(switchToHighlighted)
                .onKeyPress(.downArrow) { move(1) }
                .onKeyPress(.upArrow) { move(-1) }
            results
                .frame(minHeight: 180)
            HStack {
                if list.isLoading {
                    ProgressView().controlSize(.small)
                    Text(ShellText.scope("scope.picker.searching")).font(.ds.caption).foregroundStyle(.secondary)
                }
                Spacer()
                Button(ShellText.scope("scope.picker.cancel")) { model.closePicker() }
                    .keyboardShortcut(.cancelAction)
                Button(ShellText.scope("scope.picker.switch"), action: switchToHighlighted)
                    .keyboardShortcut(.defaultAction)
                    .disabled(highlightedRow == nil)
            }
        }
        .padding(DS.Space.l)
        .frame(minWidth: 380)
        .task(id: text) {
            // A picker handed a loaded list (tests) shows it as it is until the person types.
            if text.isEmpty, !list.rows.isEmpty, list.error == nil { return }
            await list.search(text)
            if highlightedRow == nil { highlighted = firstChoosable?.scope }
        }
        .onAppear { searchFocused = true }
        .onDisappear { model.closePicker() }
    }

    @ViewBuilder private var results: some View {
        if list.error != nil {
            VStack(spacing: DS.Space.s) {
                Text(ShellText.scope("scope.picker.error")).foregroundStyle(.secondary)
                Button(ShellText.scope("scope.picker.retry")) { Task { await list.search(text) } }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if list.rows.isEmpty, !list.isLoading {
            Text(ShellText.scope("scope.picker.empty")).foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            List(selection: $highlighted) {
                ForEach(list.rows, id: \.scope) { row in
                    ScopePickerRow(model: model, row: row)
                        .tag(Optional(row.scope))
                        .onAppear {
                            if row.scope == list.rows.last?.scope { Task { await list.loadMore() } }
                        }
                }
            }
            .contextMenu(forSelectionType: Scope.self) { _ in } primaryAction: { scopes in
                // A double click (or Return in the list) on a row.
                if let row = list.rows.first(where: { scopes.contains($0.scope) }) { model.select(row) }
            }
        }
    }

    private var highlightedRow: ScopeRow? {
        list.rows.first { $0.scope == highlighted && !ScopeModel.isMerged($0) }
    }

    private var firstChoosable: ScopeRow? {
        list.rows.first { !ScopeModel.isMerged($0) }
    }

    private func switchToHighlighted() {
        if let row = highlightedRow ?? firstChoosable { model.select(row) }
    }

    /// Moves the highlight by `step` over the rows that can be chosen, without leaving the search field.
    private func move(_ step: Int) -> KeyPress.Result {
        let choosable = list.rows.filter { !ScopeModel.isMerged($0) }
        guard !choosable.isEmpty else { return .ignored }
        let current = choosable.firstIndex { $0.scope == highlighted } ?? (step > 0 ? -1 : choosable.count)
        let next = min(max(current + step, 0), choosable.count - 1)
        highlighted = choosable[next].scope
        return .handled
    }
}
