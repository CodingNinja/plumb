import PlumbClient
import PlumbDesign
import SwiftUI

/// The sectioned list shared by Findings and Safe to archive: native `List` with sections, multi-selection, a context
/// menu on the rows (or the selection) and a double click or Return that opens the document.
struct FindingsListColumn: View {
    @Bindable var model: FindingsModel
    @Environment(\.wordRegister) private var register
    @Environment(\.repositoryLocalRoot) private var localRoot
    @State private var preview: URL?

    /// The file of the one selected finding's document, for Space and the menu.
    private func file(of ids: Set<String>) -> URL? {
        guard ids.count == 1, let row = ids.first.flatMap({ model.row($0) }) else { return nil }
        return LocalFiles.url(root: localRoot, path: row.subject?.path)
    }

    var body: some View {
        List(selection: $model.selection) {
            ForEach(model.sections) { section in
                Section {
                    ForEach(section.rows, id: \.findingID) { row in
                        FindingRowView(row: row).tag(row.findingID)
                    }
                } header: {
                    FindingSectionHeader(section: section, selectAll: model.mode == .safeToArchive ? { model.selectAll(in: section) } : nil)
                }
            }
            if model.feed.hasMore || model.feed.moreFailure != nil { loadMore }
        }
        .listStyle(.inset)
        .contextMenu(forSelectionType: String.self) { ids in
            FindingsContextMenu(model: model, ids: ids, localRoot: localRoot) { preview = $0 }
        } primaryAction: { ids in
            guard let id = ids.first, let row = model.row(id), let request = model.openRequest(for: row) else { return }
            model.documentOpening?(request)
        }
        .onKeyPress(.return, phases: .down) { press in
            // ⌘↩ opens the document in a new tab and ⌥↩ in a new window; a plain Return is the list's own open.
            guard let id = model.selection.first, model.selection.count == 1, let row = model.row(id), let request = model.openRequest(for: row),
                  let opening = model.documentOpening, press.modifiers.contains(.command) || press.modifiers.contains(.option) else { return .ignored }
            opening.open(request, at: press.modifiers.contains(.option) ? .init(.newWindow) : .init(.newTab, inBackground: false))
            return .handled
        }
        .quickLooks($preview) { file(of: model.selection) }
        .copiesLink(of: model.selection.count == 1 ? model.selection.first.map { PlumbLink(target: .finding(repoID: model.repoID, fingerprint: $0)) } : nil)
        .accessibilityLabel(Text(model.mode == .safeToArchive ? ShellText.findings("findings.archive.list.label") : PageNames.title(of: .findings(nil), register: register)))
    }

    /// Shown only when the model did not read the rest itself (a failure part-way, or a very long list).
    private var loadMore: some View {
        HStack {
            if model.feed.moreFailure != nil { Text(ShellText.knowledge("knowledge.moreFailed")).foregroundStyle(.secondary) }
            Button { Task { await model.feed.loadMore() } } label: { Text(ShellText.knowledge("knowledge.loadMore")) }
                .disabled(model.feed.isLoadingMore)
        }
        .frame(maxWidth: .infinity)
    }
}

/// The context menu of a row or of the selection: the same actions as the Judge menu, the fix, the document and, in Safe
/// to archive, the archive commands.
struct FindingsContextMenu: View {
    @Environment(\.wordRegister) private var register
    let model: FindingsModel
    let ids: Set<String>
    /// The repository's checkout on this Mac; nil without one (Show in Finder and Quick Look are then absent).
    var localRoot: String?
    var quickLook: (URL) -> Void = { _ in }

    private var rows: [FindingRow] { model.flatIDs.filter(ids.contains).compactMap { model.row($0) } }

    var body: some View {
        let rows = rows
        let allowed = Set(model.actions(for: rows))
        if rows.isEmpty {
            EmptyView()
        } else {
            if model.mode == .safeToArchive {
                Button { model.copyArchiveCommands(for: ids) } label: { Text(ShellText.findings("findings.archive.copyCommands")) }
                Button { model.perform(.fixPrompt, extent: .item, on: ids) } label: { Text(verbatim: CommandText.copyForAI(register: register)) }
                Button { model.markDocumentsHistorical(for: ids) } label: { Text(ShellText.findings("findings.archive.markHistorical")) }
                Divider()
            } else if allowed.contains(.fixPrompt) {
                Button { model.perform(.fixPrompt, extent: .item, on: ids) } label: { Text(verbatim: CommandText.copyForAI(register: register)) }
                Divider()
            }
            ForEach([TodayAction.confirm, .verifiedCorrect, .historical, .intentional, .dismiss, .suspected].filter(allowed.contains), id: \.rawValue) { action in
                Button { model.perform(action, extent: .item, on: ids) } label: { Text(TriageActionText.title(action) ?? "") }
            }
            if allowed.contains(.intentional) {
                Button { model.perform(.intentional, extent: .document, on: ids) } label: {
                    Text(TriageActionText.title(.intentional, extent: .document) ?? "")
                }
                Button { model.perform(.intentional, extent: .docsLikeThis, on: ids) } label: {
                    Text(TriageActionText.title(.intentional, extent: .docsLikeThis) ?? "")
                }
            }
            Divider()
            if model.mode != .safeToArchive, rows.contains(where: { $0.subject != nil && $0.subject?.authority != .historical }) {
                Button { model.markDocumentsHistorical(for: ids) } label: { Text(TriageActionText.title(.markDocHistorical) ?? "") }
            }
            if let request = rows.compactMap({ model.openRequest(for: $0) }).first, let opening = model.documentOpening {
                Button { rows.compactMap { model.openRequest(for: $0) }.forEach { opening($0) } } label: { Text(ShellText.window("window.open.open")) }
                Button { rows.compactMap { model.openRequest(for: $0) }.forEach { opening.open($0, at: .init(.newTab)) } } label: { Text(ShellText.window("window.open.newTab")) }
                Button { rows.compactMap { model.openRequest(for: $0) }.forEach { opening.open($0, at: .init(.newWindow)) } } label: { Text(ShellText.window("window.open.newWindow")) }
                if rows.count == 1, let url = LocalFiles.url(root: localRoot, path: request.path) {
                    Divider()
                    Button { quickLook(url) } label: { Text(ShellText.library("library.documents.menu.quickLook")) }
                    Button { LocalFiles.reveal(url) } label: { Text(ShellText.library("library.documents.menu.showInFinder")) }
                }
            }
            if rows.count == 1, let row = rows.first {
                if let path = row.subject?.path {
                    Button { copyToPasteboard(path) } label: { Text(ShellText.library("library.documents.menu.copyPath")) }
                }
                CopyLinkMenuItem(link: PlumbLink(target: .finding(repoID: model.repoID, fingerprint: row.findingID)))
            }
        }
    }
}
