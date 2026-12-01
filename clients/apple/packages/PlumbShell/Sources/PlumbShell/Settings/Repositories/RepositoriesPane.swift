import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// Settings › Repositories (b2-31b), in the layout of Mail's Accounts and Safari's Websites: the repositories on the
/// left with + and − under the list, the selected one on the right (its name, folder and watching, what Plumb
/// indexes, files, privacy, and the actions). Every change applies at once; the service owns the values
/// (design/plans/daemon-settings.md). File > Manage Repositories… opens it on the window's repository.
struct RepositoriesPane: View {
    @Bindable var model: RepositoriesModel
    /// The pane's fixed height; renders draw it taller to show every section at once.
    var height: CGFloat = Self.height
    @AppStorage(RepositoriesSelection.key) private var requested = ""

    static let height: CGFloat = 560
    static let listWidth: CGFloat = 220

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading(ShellText.repositories("repos.loading"))
            case let .failed(error):
                StateView.failure(error, title: ShellText.repositories("repos.failed.title"), retry: { Task { await model.reload() } })
            case .ready where model.repositories.isEmpty:
                empty
            case .ready:
                HStack(spacing: 0) {
                    RepositoryList(model: model)
                        .frame(width: Self.listWidth)
                    Divider()
                    detail
                }
            }
        }
        .frame(width: SettingsPaneView.width, height: height)
        .background(Color(nsColor: .windowBackgroundColor))
        .task { await model.run() }
        .task(id: requested) {
            if !requested.isEmpty { await model.request(requested) }
        }
        .onChange(of: model.selection) { _, id in
            if let id, id != requested { requested = id }
        }
        .alert(removalTitle, isPresented: removalShown, presenting: model.removal) { removal in
            if case .failed = removal {
                Button(role: .destructive) { model.confirmRemove() } label: { Text(ShellText.repositories("repos.remove.tryAgain")) }
            } else {
                Button(role: .destructive) { model.confirmRemove() } label: { Text(ShellText.repositories("repos.remove.confirm")) }
            }
            Button(role: .cancel) { model.confirmationClosed() } label: { Text(ShellText.repositories("repos.cancel")) }
                .keyboardShortcut(.defaultAction)
        } message: { removal in
            if case let .failed(_, error) = removal {
                Text(ShellText.repositories("repos.remove.failed.message \(String(localized: error.copy))"))
            } else {
                Text(ShellText.repositories("repos.remove.message"))
            }
        }
    }

    // MARK: Empty

    private var empty: some View {
        StateView.empty(
            symbol: "externaldrive",
            title: ShellText.repositories("repos.empty.title"),
            message: ShellText.repositories(model.canAdd ? "repos.empty.message" : "repos.empty.message.cannotAdd"),
            action: model.canAdd
                ? StateAction(title: ShellText.repositories("repos.add"), help: ShellText.repositories("repos.add.help"), perform: model.add)
                : nil
        )
        .addRepositoryDropTarget(from: .settings) { id in Task { await model.added(id) } }
    }

    // MARK: Detail

    @ViewBuilder private var detail: some View {
        if let row = model.selected {
            RepositoryDetail(model: model, row: row)
                .id(row.repoID)
        } else {
            StateView.empty(symbol: "externaldrive", title: ShellText.repositories("repos.noSelection"))
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    // MARK: Remove confirmation

    private var removalShown: Binding<Bool> {
        Binding(
            get: {
                switch model.removal {
                case .confirming, .failed: true
                default: false
                }
            },
            set: { shown in if !shown { model.confirmationClosed() } }
        )
    }

    private var removalTitle: Text {
        guard let removal = model.removal else { return Text(verbatim: "") }
        if case .failed = removal {
            return Text(ShellText.repositories("repos.remove.failed.title \(removal.row.name)"))
        }
        return Text(ShellText.repositories("repos.remove.title \(removal.row.name)"))
    }
}

// MARK: - List

/// The repositories by name, each with its folder; + and − at the bottom edge, as in Mail's Accounts. A folder dropped
/// on the list is added. Delete (⌫) and the row's menu remove the selected one, after asking.
private struct RepositoryList: View {
    @Bindable var model: RepositoriesModel

    private var selection: Binding<String?> {
        Binding(get: { model.selection }, set: { id in
            guard let id else { return }
            Task { await model.select(id) }
        })
    }

    var body: some View {
        VStack(spacing: 0) {
            List(selection: selection) {
                ForEach(model.repositories, id: \.repoID) { row in
                    RepositoryListRow(row: row)
                        .tag(row.repoID)
                        .contextMenu { menu(for: row) }
                }
            }
            .listStyle(.sidebar)
            .accessibilityLabel(Text(ShellText.repositories("repos.list.label")))
            .onDeleteCommand {
                if let id = model.selection { model.requestRemove(id) }
            }
            .addRepositoryDropTarget(from: .settings) { id in Task { await model.added(id) } }
            Divider()
            AddRemoveBar(model: model)
        }
    }

    @ViewBuilder private func menu(for row: RepoRow) -> some View {
        if let root = row.localRoot {
            Button { RepositoryFolder.show(root) } label: { Text(ShellText.repositories("repos.showInFinder")) }
        }
        Button {
            Task { await model.setWatching(row.repoID, paused: !RepositoriesModel.isPaused(row)) }
        } label: {
            Text(ShellText.repositories(RepositoriesModel.isPaused(row) ? "repos.watching.resume" : "repos.watching.pause"))
        }
        Button { Task { await model.reconcile(row.repoID, kind: .fast) } } label: { Text(ShellText.repositories("repos.checkNow")) }
        Divider()
        Button(role: .destructive) { model.requestRemove(row.repoID) } label: { Text(ShellText.repositories("repos.remove")) }
            .disabled(!model.canManage)
    }
}

private struct RepositoryListRow: View {
    let row: RepoRow

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(verbatim: row.name)
                .lineLimit(1)
            if let caption = RepositoriesWords.listCaption(row.state) {
                Text(caption)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            } else if let root = row.localRoot {
                Text(verbatim: RepositoriesWords.path(root))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
        }
        .padding(.vertical, 2)
        .help(Text(verbatim: row.localRoot.map(RepositoriesWords.path) ?? row.name))
        .accessibilityElement(children: .combine)
    }
}

/// + and − under the list (Mail's Accounts, System Settings' lists).
private struct AddRemoveBar: View {
    let model: RepositoriesModel

    var body: some View {
        HStack(spacing: 0) {
            Button(action: model.add) {
                Image(systemName: "plus").frame(width: 24, height: 20)
            }
            .disabled(!model.canAdd)
            .help(Text(ShellText.repositories(model.canAdd ? "repos.add.help" : "repos.add.help.disabled")))
            .accessibilityLabel(Text(ShellText.repositories("repos.add")))
            Divider().frame(height: 14)
            Button {
                if let id = model.selection { model.requestRemove(id) }
            } label: {
                Image(systemName: "minus").frame(width: 24, height: 20)
            }
            .disabled(model.selection == nil || !model.canManage)
            .help(Text(ShellText.repositories(model.canManage ? "repos.remove.help" : "repos.remove.help.disabled")))
            .accessibilityLabel(Text(ShellText.repositories("repos.remove")))
            Spacer()
        }
        .buttonStyle(.borderless)
        .padding(.horizontal, 6)
        .padding(.vertical, 4)
    }
}

/// Shows a repository's folder in Finder.
enum RepositoryFolder {
    @MainActor
    static func show(_ root: String) {
        let url = URL(fileURLWithPath: (root as NSString).expandingTildeInPath, isDirectory: true)
        NSWorkspace.shared.activateFileViewerSelecting([url])
    }
}
