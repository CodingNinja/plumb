import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// A repository the jump bar's first menu offers.
public struct JumpBarRepository: Hashable, Sendable {
    public let id: String
    public let name: String

    public init(id: String, name: String) {
        self.id = id
        self.name = name
    }
}

/// What the reader's jump bar shows (b2-40): the document's place, repository › folder › … › document, and the
/// folder tree its menus list. One per reader window; the tree comes from documents.list, cached per scope.
@MainActor
@Observable
public final class JumpBarModel {
    public private(set) var repoID: String?
    public private(set) var repoName: String?
    public private(set) var repositories: [JumpBarRepository] = []
    public private(set) var documentPath: String?
    public private(set) var documentTitle: String?
    public private(set) var tree: FolderTree?

    public init() {}

    /// Where the window is now. Loads the tree (and the repository list) the first time a repository is known.
    public func update(
        repoID: String?, documentPath: String?, documentTitle: String?,
        list: @escaping FolderTreeLoader.ListPage,
        repositories loadRepositories: @escaping @Sendable () async throws -> [JumpBarRepository]
    ) async {
        let repoChanged = repoID != self.repoID
        self.repoID = repoID
        self.documentPath = documentPath
        self.documentTitle = documentTitle
        guard let repoID else { return }
        if repoChanged || tree == nil {
            tree = nil
            if let loaded = try? await loadRepositories() {
                repositories = loaded
                repoName = loaded.first { $0.id == repoID }?.name
            }
            tree = try? await FolderTreeCache.shared.tree(scope: Scope(repoID: repoID, kind: .default), list: list)
        }
    }

    /// The folder that holds the document ("" at the top level).
    public var folder: String? { documentPath.map(FolderPath.parent(of:)) }

    /// The document before (-1) or after (+1) this one in its folder.
    public func neighbour(_ offset: Int) -> FolderDocument? {
        guard let documentPath else { return nil }
        return tree?.neighbour(of: documentPath, offset: offset)
    }
}

/// The reader's jump bar: Xcode's jump bar crossed with Finder's path bar. Each folder segment opens its folder page;
/// the small chevron after a segment opens a menu of that level's siblings (folders as submenus, documents by title,
/// the current one checked; typing selects, as in every NSMenu). Calm: a hairline under it, secondary text, the
/// document in primary; the middle segments truncate first.
public struct ReaderJumpBar: View {
    let model: JumpBarModel
    /// `select` is the place the person came from (the folder or document inside it), shown chosen on the folder page.
    let openFolder: @MainActor (_ repoID: String, _ path: String, _ select: String?) -> Void
    let openDocument: @MainActor (FolderDocument) -> Void

    public init(
        model: JumpBarModel,
        openFolder: @escaping @MainActor (_ repoID: String, _ path: String, _ select: String?) -> Void,
        openDocument: @escaping @MainActor (FolderDocument) -> Void
    ) {
        self.model = model
        self.openFolder = openFolder
        self.openDocument = openDocument
    }

    public var body: some View {
        if let repoID = model.repoID, let path = model.documentPath {
            VStack(spacing: 0) {
                HStack(spacing: 2) {
                    repositorySegment(repoID: repoID, path: path)
                    ForEach(FolderPath.ancestry(of: FolderPath.parent(of: path)), id: \.self) { folder in
                        separator
                        folderSegment(repoID: repoID, folder: folder, path: path)
                    }
                    separator
                    documentSegment(repoID: repoID, path: path)
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, DS.Space.m)
                .frame(height: 26)
                Divider()
            }
            .background(Color.ds.bgContent)
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(FolderText.string("jump.label")))
        }
    }

    private var separator: some View {
        Image(systemName: "chevron.compact.right")
            .font(.ds.caption)
            .foregroundStyle(Color.ds.labelTertiary)
            .accessibilityHidden(true)
    }

    // MARK: Segments

    private func repositorySegment(repoID: String, path: String) -> some View {
        let name = model.repoName ?? FolderText.text("folder.root.fallback")
        return HStack(spacing: 0) {
            Button { openFolder(repoID, "", FolderPath.child(of: "", holding: path)) } label: {
                Label { Text(verbatim: name).lineLimit(1).truncationMode(.middle) } icon: { Image(systemName: "shippingbox") }
                    .labelStyle(JumpLabelStyle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Color.ds.labelSecondary)
            .help(Text(FolderText.string("jump.repository.help \(name)")))
            .accessibilityLabel(Text(FolderText.string("jump.repository.a11y \(name)")))
            .accessibilityHint(Text(FolderText.string("jump.folder.hint")))
            JumpMenuButton(accessibilityLabel: FolderText.text("jump.repository.menu.a11y \(name)"), help: FolderText.text("jump.repository.menu.help")) {
                repositoryMenu(current: repoID)
            }
        }
        .layoutPriority(2)
    }

    private func folderSegment(repoID: String, folder: String, path: String) -> some View {
        let name = FolderPath.name(of: folder)
        return HStack(spacing: 0) {
            Button { openFolder(repoID, folder, FolderPath.child(of: folder, holding: path)) } label: {
                Label { Text(verbatim: name).lineLimit(1).truncationMode(.middle) } icon: { Image(systemName: "folder") }
                    .labelStyle(JumpLabelStyle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Color.ds.labelSecondary)
            .help(Text(FolderText.string("jump.folder.help \(name)")))
            .accessibilityLabel(Text(FolderText.string("jump.folder.a11y \(name)")))
            .accessibilityHint(Text(FolderText.string("jump.folder.hint")))
            JumpMenuButton(accessibilityLabel: FolderText.text("jump.folder.menu.a11y \(name)"), help: FolderText.text("jump.menu.help")) {
                levelMenu(repoID: repoID, level: FolderPath.parent(of: folder), current: folder)
            }
        }
        .frame(minWidth: 44, alignment: .leading)
        .layoutPriority(1)
    }

    private func documentSegment(repoID: String, path: String) -> some View {
        let title = model.documentTitle ?? FolderPath.name(of: path)
        return HStack(spacing: 0) {
            Label { Text(verbatim: title).lineLimit(1).truncationMode(.middle) } icon: { Image(systemName: "doc.text") }
                .labelStyle(JumpLabelStyle())
                .foregroundStyle(Color.ds.labelPrimary)
                .help(Text(verbatim: path))
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Text(FolderText.string("jump.document.a11y \(title)")))
            JumpMenuButton(accessibilityLabel: FolderText.text("jump.document.menu.a11y \(title)"), help: FolderText.text("jump.menu.help")) {
                levelMenu(repoID: repoID, level: FolderPath.parent(of: path), current: path)
            }
        }
        .layoutPriority(3)
    }

    // MARK: Menus

    private func repositoryMenu(current: String) -> [JumpMenuEntry] {
        let repos = model.repositories.isEmpty ? [JumpBarRepository(id: current, name: model.repoName ?? current)] : model.repositories
        return repos.map { repo in
            .action(title: repo.name, symbol: "shippingbox", isCurrent: repo.id == current, toolTip: nil) { openFolder(repo.id, "", nil) }
        }
    }

    /// The contents of `level` (a folder path), with `current` checked. Folders open as submenus that list their own
    /// contents when they open, so even a deep tree costs one level at a time.
    private func levelMenu(repoID: String, level: String, current: String) -> [JumpMenuEntry] {
        guard let tree = model.tree else {
            return [.note(FolderText.text("jump.menu.loading"))]
        }
        return Self.entries(tree: tree, folder: level, current: current, repoID: repoID, openFolder: { openFolder($0, $1, nil) }, openDocument: openDocument)
    }

    static func entries(
        tree: FolderTree, folder: String, current: String?, repoID: String,
        openFolder: @escaping @MainActor (String, String) -> Void, openDocument: @escaping @MainActor (FolderDocument) -> Void
    ) -> [JumpMenuEntry] {
        guard let node = tree.node(folder), !node.isEmpty else { return [.note(FolderText.text("folder.contents.empty"))] }
        var result: [JumpMenuEntry] = node.folders.map { path in
            let name = FolderPath.name(of: path)
            return .folder(title: name, isCurrent: path == current || (current.map { FolderPath.contains(path, $0) } ?? false)) {
                [
                    .action(title: FolderText.text("jump.menu.openFolder \(name)"), symbol: nil, isCurrent: false, toolTip: nil) { openFolder(repoID, path) },
                    .separator,
                ] + entries(tree: tree, folder: path, current: current, repoID: repoID, openFolder: openFolder, openDocument: openDocument)
            }
        }
        if !node.folders.isEmpty, !node.documents.isEmpty { result.append(.separator) }
        result += node.documents.map { document in
            let title = document.title.isEmpty ? document.fileName : document.title
            return .action(title: title, symbol: "doc.text", isCurrent: document.path == current, toolTip: document.fileName) { openDocument(document) }
        }
        return result
    }
}

/// Icon and title, small and tight, as Xcode's jump bar.
private struct JumpLabelStyle: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(spacing: 4) {
            configuration.icon.font(.ds.caption).imageScale(.small)
            configuration.title.font(.ds.callout)
        }
        .contentShape(Rectangle())
    }
}

/// One item of a jump bar menu.
enum JumpMenuEntry {
    case action(title: String, symbol: String?, isCurrent: Bool, toolTip: String?, perform: @MainActor () -> Void)
    /// A folder: its contents are built when the submenu opens.
    case folder(title: String, isCurrent: Bool, contents: @MainActor () -> [JumpMenuEntry])
    case note(String)
    case separator
}

/// The small chevron that opens a segment's menu: a real NSMenu, so it has type-to-select, keyboard navigation and
/// VoiceOver for free, and its folder submenus fill only when they open.
struct JumpMenuButton: NSViewRepresentable {
    let accessibilityLabel: String
    let help: String
    let entries: @MainActor () -> [JumpMenuEntry]

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> NSButton {
        let image = NSImage(systemSymbolName: "chevron.compact.down", accessibilityDescription: nil)?
            .withSymbolConfiguration(.init(pointSize: 9, weight: .semibold))
        let button = NSButton(image: image ?? NSImage(), target: context.coordinator, action: #selector(Coordinator.show(_:)))
        button.isBordered = false
        button.bezelStyle = .accessoryBarAction
        button.contentTintColor = .tertiaryLabelColor
        button.setButtonType(.momentaryChange)
        button.refusesFirstResponder = false
        button.setContentHuggingPriority(.required, for: .horizontal)
        button.setContentCompressionResistancePriority(.required, for: .horizontal)
        update(button, context: context)
        return button
    }

    func updateNSView(_ button: NSButton, context: Context) {
        update(button, context: context)
    }

    private func update(_ button: NSButton, context: Context) {
        context.coordinator.entries = entries
        button.toolTip = help
        button.setAccessibilityLabel(accessibilityLabel)
        button.setAccessibilityRole(.menuButton)
    }

    func sizeThatFits(_: ProposedViewSize, nsView _: NSButton, context _: Context) -> CGSize? {
        CGSize(width: 16, height: 22)
    }

    @MainActor
    final class Coordinator: NSObject, NSMenuDelegate {
        var entries: (@MainActor () -> [JumpMenuEntry])?
        private var actions: [ObjectIdentifier: @MainActor () -> Void] = [:]
        private var pending: [ObjectIdentifier: @MainActor () -> [JumpMenuEntry]] = [:]

        @objc func show(_ sender: NSButton) {
            actions = [:]
            pending = [:]
            let menu = NSMenu()
            menu.autoenablesItems = false
            fill(menu, with: entries?() ?? [])
            let point = NSPoint(x: 0, y: sender.isFlipped ? sender.bounds.maxY + 4 : -4)
            menu.popUp(positioning: nil, at: point, in: sender)
        }

        private func fill(_ menu: NSMenu, with entries: [JumpMenuEntry]) {
            for entry in entries {
                switch entry {
                case let .action(title, symbol, isCurrent, toolTip, run):
                    let item = NSMenuItem(title: title, action: #selector(Coordinator.choose(_:)), keyEquivalent: "")
                    item.target = self
                    item.state = isCurrent ? NSControl.StateValue.on : NSControl.StateValue.off
                    item.toolTip = toolTip
                    item.image = symbol.flatMap { NSImage(systemSymbolName: $0, accessibilityDescription: nil) }
                    actions[ObjectIdentifier(item)] = run
                    menu.addItem(item)
                case let .folder(title, isCurrent, contents):
                    let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
                    item.state = isCurrent ? NSControl.StateValue.on : NSControl.StateValue.off
                    item.image = NSImage(systemSymbolName: "folder", accessibilityDescription: nil)
                    let submenu = NSMenu(title: title)
                    submenu.autoenablesItems = false
                    submenu.delegate = self
                    // A placeholder so AppKit draws the submenu arrow; replaced when the submenu opens.
                    submenu.addItem(NSMenuItem(title: FolderText.text("jump.menu.loading"), action: nil, keyEquivalent: ""))
                    pending[ObjectIdentifier(submenu)] = contents
                    item.submenu = submenu
                    menu.addItem(item)
                case let .note(text):
                    let item = NSMenuItem(title: text, action: nil, keyEquivalent: "")
                    item.isEnabled = false
                    menu.addItem(item)
                case .separator:
                    menu.addItem(.separator())
                }
            }
        }

        func menuNeedsUpdate(_ menu: NSMenu) {
            guard let contents = pending.removeValue(forKey: ObjectIdentifier(menu)) else { return }
            menu.removeAllItems()
            fill(menu, with: contents())
        }

        @objc func choose(_ sender: NSMenuItem) {
            let action = actions[ObjectIdentifier(sender)]
            // After the menu has closed, so a new window or page does not open under a tracking menu.
            DispatchQueue.main.async { action?() }
        }
    }
}
