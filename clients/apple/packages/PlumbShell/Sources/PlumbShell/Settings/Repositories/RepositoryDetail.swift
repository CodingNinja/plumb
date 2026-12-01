import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// The service settings' keys this pane uses (backend/internal/core/settings is the schema).
enum RepositorySettingKeys {
    static let worktrees = "index.worktrees"
    static let branches = "index.branches"
    static let recentDays = "index.recent_days"
    static let recentMax = "index.recent_max"
    static let pinned = "index.pinned"
    static let others = "index.others"
    static let skipFolders = "files.skip_folders"
    static let maxKnowledge = "files.max_knowledge_mb"
    static let maxSource = "files.max_source_mb"
    static let discoverTranscripts = "agents.discover_transcripts"
}

/// The selected repository: its name, folder and watching; what Plumb indexes; files; privacy; actions. The line at
/// the bottom says what the last change or action is doing, or why it failed, with Try Again.
struct RepositoryDetail: View {
    @Bindable var model: RepositoriesModel
    let row: RepoRow

    private typealias Keys = RepositorySettingKeys
    private var id: String { row.repoID }

    var body: some View {
        VStack(spacing: 0) {
            Form {
                RepositoryIdentity(model: model, row: row)
                if model.settings[id] != nil {
                    indexes
                    history
                    files
                    agentSessions
                    RepositoryPrivacySection(model: model, row: row)
                } else if let problem = model.settingsProblem[id] {
                    Section {
                        HStack {
                            Text(ShellText.repositories("repos.settings.failed \(String(localized: problem.copy))"))
                                .foregroundStyle(.secondary)
                            Spacer()
                            Button { Task { await model.loadSettings(id) } } label: { Text(ShellText.repositories("repos.tryAgain")) }
                        }
                    } header: {
                        Text(ShellText.repositories("repos.section.indexes"))
                    }
                } else {
                    Section {
                        HStack(spacing: 8) {
                            ProgressView().controlSize(.small)
                            Text(ShellText.repositories("repos.settings.loading")).foregroundStyle(.secondary)
                        }
                    } header: {
                        Text(ShellText.repositories("repos.section.indexes"))
                    }
                }
                actions
            }
            .formStyle(.grouped)
            if let note = model.notes[id] {
                Divider()
                NoteBar(model: model, repoID: id, note: note)
            } else if case let .removing(removing) = model.removal, removing.repoID == id {
                Divider()
                HStack(spacing: 8) {
                    ProgressView().controlSize(.small)
                    Text(ShellText.repositories("repos.removing")).foregroundStyle(.secondary)
                    Spacer()
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 8)
            }
        }
    }

    // MARK: What Plumb indexes

    private var usesRecent: Bool {
        model.string(Keys.worktrees, repoID: id) == "recent" || model.string(Keys.branches, repoID: id) == "recent"
    }

    @ViewBuilder private var indexes: some View {
        Section {
            RepositorySettingRow(model: model, key: Keys.worktrees, repoID: id) {
                Picker(selection: enumBinding(Keys.worktrees)) {
                    Text(ShellText.repositories("repos.worktrees.recent")).tag("recent")
                    Text(ShellText.repositories("repos.worktrees.all")).tag("all")
                    Text(ShellText.repositories("repos.worktrees.current")).tag("current")
                    Text(ShellText.repositories("repos.worktrees.none")).tag("none")
                } label: {
                    Text(ShellText.repositories("repos.worktrees"))
                    Text(ShellText.repositories("repos.worktrees.about"))
                }
            }
            RepositorySettingRow(model: model, key: Keys.branches, repoID: id) {
                Picker(selection: enumBinding(Keys.branches)) {
                    Text(ShellText.repositories("repos.branches.recent")).tag("recent")
                    Text(ShellText.repositories("repos.branches.all")).tag("all")
                    Text(ShellText.repositories("repos.branches.default")).tag("default")
                } label: {
                    Text(ShellText.repositories("repos.branches"))
                    Text(ShellText.repositories("repos.branches.about"))
                }
            }
            if usesRecent {
                RepositorySettingRow(model: model, key: Keys.recentDays, repoID: id) {
                    Stepper(value: intBinding(Keys.recentDays), in: model.range(Keys.recentDays)) {
                        Text(ShellText.repositories("repos.recentDays \(Int(model.int(Keys.recentDays, repoID: id)))"))
                    }
                }
                RepositorySettingRow(model: model, key: Keys.recentMax, repoID: id) {
                    Stepper(value: intBinding(Keys.recentMax), in: model.range(Keys.recentMax)) {
                        Text(ShellText.repositories("repos.recentMax \(Int(model.int(Keys.recentMax, repoID: id)))"))
                    }
                }
            }
            RepositorySettingRow(model: model, key: Keys.pinned, repoID: id) {
                StringListEditor(
                    title: ShellText.repositories("repos.pinned"),
                    about: ShellText.repositories("repos.pinned.about"),
                    prompt: ShellText.repositories("repos.pinned.prompt"),
                    items: model.strings(Keys.pinned, repoID: id),
                    disabled: model.isLocked(Keys.pinned, repoID: id)
                ) { items in
                    Task { await model.set(Keys.pinned, to: SettingData(kind: .stringList, strings: items), repoID: id) }
                }
            }
            RepositorySettingRow(model: model, key: Keys.others, repoID: id) {
                Picker(selection: enumBinding(Keys.others)) {
                    Text(ShellText.repositories("repos.others.onDemand")).tag("on_demand")
                    Text(ShellText.repositories("repos.others.never")).tag("never")
                } label: {
                    Text(ShellText.repositories("repos.others"))
                    Text(ShellText.repositories("repos.others.about"))
                }
            }
        } header: {
            Text(ShellText.repositories("repos.section.indexes"))
        }
    }

    // MARK: History

    @ViewBuilder private var history: some View {
        if let edge = model.history(id) {
            Section {
                RepositoryHistoryRow(edge: edge)
                    .id(id)
            } header: {
                Text(ShellText.library("library.history.label"))
            }
        }
    }

    // MARK: Files

    @ViewBuilder private var files: some View {
        Section {
            RepositorySettingRow(model: model, key: Keys.skipFolders, repoID: id) {
                StringListEditor(
                    title: ShellText.repositories("repos.skip"),
                    about: ShellText.repositories("repos.skip.about"),
                    prompt: ShellText.repositories("repos.skip.prompt"),
                    items: model.strings(Keys.skipFolders, repoID: id),
                    disabled: model.isLocked(Keys.skipFolders, repoID: id)
                ) { items in
                    Task { await model.set(Keys.skipFolders, to: SettingData(kind: .stringList, strings: items), repoID: id) }
                }
            }
            RepositorySettingRow(model: model, key: Keys.maxKnowledge, repoID: id) {
                Stepper(value: intBinding(Keys.maxKnowledge), in: model.range(Keys.maxKnowledge)) {
                    LabeledContent {
                        Text(ShellText.repositories("repos.megabytes \(Int(model.int(Keys.maxKnowledge, repoID: id)))"))
                    } label: {
                        Text(ShellText.repositories("repos.maxKnowledge"))
                    }
                }
            }
            RepositorySettingRow(model: model, key: Keys.maxSource, repoID: id) {
                Stepper(value: intBinding(Keys.maxSource), in: model.range(Keys.maxSource)) {
                    LabeledContent {
                        Text(ShellText.repositories("repos.megabytes \(Int(model.int(Keys.maxSource, repoID: id)))"))
                    } label: {
                        Text(ShellText.repositories("repos.maxSource"))
                    }
                }
            }
        } header: {
            Text(ShellText.repositories("repos.section.files"))
        }
    }

    // MARK: Agent sessions

    /// "Find recent Claude Code sessions" (off until turned on): Review Agent Session… lists this repository's recent
    /// session files only while it is on.
    @ViewBuilder private var agentSessions: some View {
        if model.value(Keys.discoverTranscripts, repoID: id) != nil {
            Section {
                RepositorySettingRow(model: model, key: Keys.discoverTranscripts, repoID: id) {
                    Toggle(isOn: Binding(
                        get: { model.value(Keys.discoverTranscripts, repoID: id)?.value.bool ?? false },
                        set: { on in Task { await model.set(Keys.discoverTranscripts, to: SettingData(kind: .bool, bool: on), repoID: id) } }
                    )) {
                        Text(ShellText.repositories("repos.sessions.discover"))
                        Text(ShellText.repositories("repos.sessions.discover.about"))
                    }
                }
            } header: {
                Text(ShellText.repositories("repos.section.agents"))
            }
        }
    }

    // MARK: Actions

    private var actions: some View {
        Section {
            HStack {
                Button { Task { await model.reconcile(id, kind: .fast) } } label: {
                    Text(ShellText.repositories("repos.checkNow"))
                }
                .help(Text(ShellText.repositories("repos.checkNow.help")))
                Button { Task { await model.reconcile(id, kind: .deep) } } label: {
                    Text(ShellText.repositories("repos.rebuild"))
                }
                .help(Text(ShellText.repositories("repos.rebuild.help")))
                Spacer()
                Button(role: .destructive) { model.requestRemove(id) } label: {
                    Text(ShellText.repositories("repos.remove"))
                }
                .disabled(!model.canManage)
                .help(Text(ShellText.repositories(model.canManage ? "repos.remove.help" : "repos.remove.help.disabled")))
            }
        } header: {
            Text(ShellText.repositories("repos.section.actions"))
        }
    }

    // MARK: Bindings

    private func enumBinding(_ key: String) -> Binding<String> {
        Binding(
            get: { model.string(key, repoID: id) },
            set: { value in Task { await model.set(key, to: SettingData(kind: .enum, string: value), repoID: id) } }
        )
    }

    private func intBinding(_ key: String) -> Binding<Int64> {
        Binding(
            get: { model.int(key, repoID: id) },
            set: { value in Task { await model.set(key, to: SettingData(kind: .int, int: value), repoID: id) } }
        )
    }
}

/// Name, folder, status and watching.
private struct RepositoryIdentity: View {
    @Bindable var model: RepositoriesModel
    let row: RepoRow
    @State private var draft = ""
    @FocusState private var editing: Bool

    private var problem: RepositoriesModel.RenameProblem? {
        model.renameProblem?.repoID == row.repoID ? model.renameProblem : nil
    }

    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: 4) {
                TextField(text: $draft, prompt: Text(verbatim: row.name)) {
                    Text(ShellText.repositories("repos.name"))
                }
                .focused($editing)
                .disabled(!model.canManage)
                .help(Text(ShellText.repositories(model.canManage ? "repos.name.help" : "repos.name.help.disabled")))
                .onSubmit(commit)
                .onExitCommand {
                    draft = row.name
                    model.dismissRenameProblem()
                    editing = false
                }
                .onChange(of: editing) { _, now in if !now { commit() } }
                if let problem {
                    HStack(alignment: .firstTextBaseline) {
                        Label {
                            Text(RepositoriesWords.renameProblem(problem))
                        } icon: {
                            Image(systemName: "exclamationmark.circle").foregroundStyle(.secondary)
                        }
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        Spacer()
                        if problem.canTryAgain {
                            Button { Task { await model.retryRename() } } label: { Text(ShellText.repositories("repos.tryAgain")) }
                                .controlSize(.small)
                        }
                    }
                    .accessibilityElement(children: .combine)
                }
            }
            if let root = row.localRoot {
                LabeledContent {
                    HStack(spacing: 8) {
                        Text(verbatim: RepositoriesWords.path(root))
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .textSelection(.enabled)
                        Button { RepositoryFolder.show(root) } label: { Text(ShellText.repositories("repos.showInFinder")) }
                            .help(Text(ShellText.repositories("repos.showInFinder.help")))
                    }
                } label: {
                    Text(ShellText.repositories("repos.location"))
                    Text(ShellText.repositories("repos.location.about"))
                }
            }
            LabeledContent {
                Text(RepositoriesWords.status(row.state))
            } label: {
                Text(ShellText.repositories("repos.status"))
                if let date = row.lastIndexedAt, row.state != .missing {
                    Text(ShellText.repositories("repos.status.lastRead \(date.formatted(.relative(presentation: .named)))"))
                }
            }
            .accessibilityElement(children: .combine)
            Toggle(isOn: Binding(
                get: { !RepositoriesModel.isPaused(row) },
                set: { on in Task { await model.setWatching(row.repoID, paused: !on) } }
            )) {
                Text(ShellText.repositories("repos.watching"))
                Text(ShellText.repositories("repos.watching.about"))
            }
            .disabled(row.state == .missing)
        }
        .onAppear { draft = row.name }
        .onChange(of: row.name) { _, name in if !editing { draft = name } }
        .onChange(of: model.renameProblem) { _, problem in
            if problem?.repoID == row.repoID { draft = row.name }
        }
    }

    private func commit() {
        let typed = draft
        // Leaving the field after Return, or after a refused name put the old one back, changes nothing.
        guard RepositoriesModel.cleanName(typed) != model.row(row.repoID)?.name else { return }
        Task {
            await model.rename(row.repoID, to: typed)
            if model.renameProblem != nil || RepositoriesModel.cleanName(typed) != typed { draft = model.row(row.repoID)?.name ?? row.name }
        }
    }
}

/// The one line at the bottom of the detail: what the last change or action is doing, or why it failed (Try Again).
private struct NoteBar: View {
    let model: RepositoriesModel
    let repoID: String
    let note: RepositoriesModel.Note

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(RepositoriesWords.note(note))
                .font(.callout)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            Spacer()
            if case .failed = note {
                Button { Task { await model.retry(repoID) } } label: { Text(ShellText.repositories("repos.tryAgain")) }
                    .controlSize(.small)
            }
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 8)
        .accessibilityElement(children: .combine)
    }
}

/// One setting's row: the control, dimmed, with a lock and the reason beside it when a layer above the person's own
/// (an organisation policy, a launch option) sets it.
struct RepositorySettingRow<Content: View>: View {
    let model: RepositoriesModel
    let key: String
    let repoID: String
    @ViewBuilder var content: Content

    var body: some View {
        let reason = model.lockReason(key, repoID: repoID)
        VStack(alignment: .leading, spacing: 4) {
            content.disabled(reason != nil)
            if let reason {
                Label {
                    Text(RepositoriesWords.lock(reason))
                } icon: {
                    Image(systemName: "lock.fill")
                }
                .font(.caption)
                .foregroundStyle(.secondary)
                .help(Text(RepositoriesWords.lockHelp(reason)))
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Text(RepositoriesWords.lock(reason)))
                .accessibilityHint(Text(RepositoriesWords.lockHelp(reason)))
            }
        }
    }
}

/// An editable list of short strings (folders to skip, branches to always index): each item with a remove button,
/// and a field that adds one on Return, like the lists in System Settings.
struct StringListEditor: View {
    let title: LocalizedStringResource
    let about: LocalizedStringResource
    let prompt: LocalizedStringResource
    let items: [String]
    let disabled: Bool
    let commit: ([String]) -> Void
    @State private var draft = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
            Text(about)
                .font(.callout)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if !items.isEmpty {
                ChipLayout(spacing: 6) {
                    ForEach(items, id: \.self) { item in
                        Chip(item: item, disabled: disabled) { commit(items.filter { $0 != item }) }
                    }
                }
            }
            if !disabled {
                TextField(text: $draft, prompt: Text(prompt)) { Text(title) }
                    .textFieldStyle(.roundedBorder)
                    .labelsHidden()
                    .onSubmit {
                        let item = draft.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard !item.isEmpty else { return }
                        if !items.contains(item) { commit(items + [item]) }
                        draft = ""
                    }
            }
        }
    }
}

private struct Chip: View {
    let item: String
    let disabled: Bool
    let remove: () -> Void

    var body: some View {
        HStack(spacing: 4) {
            Text(verbatim: item)
                .font(.callout.monospaced())
                .lineLimit(1)
            if !disabled {
                Button(action: remove) {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
                .help(Text(ShellText.repositories("repos.list.removeItem \(item)")))
                .accessibilityLabel(Text(ShellText.repositories("repos.list.removeItem \(item)")))
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 3)
        .background(.quaternary, in: Capsule())
        .accessibilityElement(children: .contain)
    }
}

/// Lays chips out in rows, wrapping at the available width.
private struct ChipLayout: Layout {
    var spacing: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache _: inout ()) -> CGSize {
        let width = proposal.width ?? 400
        var x: CGFloat = 0, y: CGFloat = 0, row: CGFloat = 0
        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if x > 0, x + size.width > width {
                x = 0
                y += row + spacing
                row = 0
            }
            x += size.width + spacing
            row = max(row, size.height)
        }
        return CGSize(width: width, height: y + row)
    }

    func placeSubviews(in bounds: CGRect, proposal _: ProposedViewSize, subviews: Subviews, cache _: inout ()) {
        var x = bounds.minX, y = bounds.minY, row: CGFloat = 0
        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if x > bounds.minX, x + size.width > bounds.maxX {
                x = bounds.minX
                y += row + spacing
                row = 0
            }
            subview.place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(size))
            x += size.width + spacing
            row = max(row, size.height)
        }
    }
}

/// The History row of What Plumb indexes: how far back Plumb has read, and the buttons that read further.
private struct RepositoryHistoryRow: View {
    let edge: HistoryEdgeModel

    var body: some View {
        HistoryEdgeLine(model: edge, offersAll: true)
            .task {
                edge.start()
            }
            .onDisappear { edge.stop() }
    }
}
