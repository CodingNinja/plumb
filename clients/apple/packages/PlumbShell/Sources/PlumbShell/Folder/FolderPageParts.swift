import PlumbClient
import PlumbDesign
import SwiftUI

/// The page's title, its counts in words, and "Part of <system>" when the folder sits inside a system.
struct FolderHeader: View {
    let model: FolderPageModel
    let node: FolderTree.Node
    let title: String
    let navigation: FolderNavigation

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(alignment: .firstTextBaseline) {
                Text(verbatim: title)
                    .font(.ds.pageTitle)
                    .lineLimit(2)
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: DS.Space.m)
                if let system = model.enclosingSystem, let root = system.rootPaths.first {
                    Button { navigation.openFolder(root) } label: {
                        Text(FolderText.string("folder.partOf \(system.title)"))
                    }
                    .buttonStyle(.link)
                    .help(Text(FolderText.string("folder.partOf.help \(system.title)")))
                }
            }
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
                Text(FolderCounts.sentence(model, node))
                    .font(.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                MarkKeyBar()
            }
        }
    }
}

@MainActor enum FolderCounts {
    /// What the folder holds in words: "3 files, 2 folders · 5 documents in all" when the daemon lists the folder,
    /// else the documents-only sentence. An empty folder says so.
    static func sentence(_ model: FolderPageModel, _ node: FolderTree.Node) -> LocalizedStringResource {
        guard let files = model.fileCount, let folders = model.folderCount else {
            return sentence(node, partial: model.tree.isPartial)
        }
        if files + folders == 0 { return FolderText.string("folder.counts.empty") }
        var pieces: [String] = []
        if files > 0 { pieces.append(FolderText.text("folder.count.files \(files)")) }
        if folders > 0 { pieces.append(FolderText.text("folder.count.folders \(folders)")) }
        let here = pieces.joined(separator: ", ")
        if node.totalDocuments == 0 { return FolderText.string("folder.counts.noDocuments \(here)") }
        return FolderText.string("folder.counts.withDocuments \(here) \(FolderText.text("folder.counts.inAll \(node.totalDocuments)"))")
    }

    /// "3 files and 2 folders".
    static func holds(files: Int, folders: Int) -> String {
        [files > 0 ? FolderText.text("folder.count.files \(files)") : nil, folders > 0 ? FolderText.text("folder.count.folders \(folders)") : nil]
            .compactMap { $0 }.joined(separator: " \u{2022} ")
    }

    /// "12 documents in 3 folders" / "4 documents" / "No documents yet"; "At least …" when the list was capped.
    static func sentence(_ node: FolderTree.Node, partial: Bool) -> LocalizedStringResource {
        let documents = node.totalDocuments
        let folders = node.folders.count
        if documents == 0 { return FolderText.string("folder.counts.none") }
        if partial { return FolderText.string("folder.counts.partial \(documents)") }
        return folders == 0
            ? FolderText.string("folder.counts.documents \(documents)")
            : FolderText.string("folder.counts.inFolders \(FolderText.text("folder.counts.documents \(documents)")) \(FolderText.text("folder.count.folders \(folders)"))")
    }
}

/// What this folder is, in plain words: the README's first paragraph (quoted, with where it came from), else the
/// system's own description, else a sentence Plumb writes from the counts. Never empty. Plus what may need a look.
struct FolderSummary: View {
    let model: FolderPageModel
    let node: FolderTree.Node
    let navigation: FolderNavigation

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            if let quote = readmeQuote, let readme = model.readmeDocument {
                Text(verbatim: "\u{201C}\(quote)\u{201D}")
                    .font(.ds.body)
                    .fixedSize(horizontal: false, vertical: true)
                Text(FolderText.string("folder.summary.from \(readme.fileName)"))
                    .font(.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            } else if model.readme == .loading {
                ProgressView().controlSize(.small)
                    .accessibilityLabel(Text(FolderText.string("folder.readme.loading")))
            } else {
                Text(generated)
                    .font(.ds.body)
                    .fixedSize(horizontal: false, vertical: true)
                Text(FolderText.string("folder.summary.generated"))
                    .font(.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            if model.openFindings > 0 {
                HStack(spacing: DS.Space.s) {
                    Label {
                        Text(FolderText.string("folder.summary.outOfDate \(model.openFindings)"))
                    } icon: {
                        Image(systemName: "exclamationmark.circle").foregroundStyle(Color.ds.signalWatch)
                    }
                    .font(.ds.callout)
                    Button { navigation.showFindings() } label: { Text(FolderText.string("folder.summary.showFindings")) }
                        .buttonStyle(.link)
                }
                .padding(.top, DS.Space.xs)
            }
        }
        .frame(maxWidth: 680, alignment: .leading)
    }

    private var readmeQuote: String? {
        if case let .lines(lines) = model.readme, let first = ReadmeBlocks.firstParagraph(lines), !first.isEmpty {
            return first
        }
        return model.readmeDocument?.summary.flatMap { $0.isEmpty ? nil : $0 }
    }

    /// Plumb's own sentence, from what it counted (not AI).
    private var generated: LocalizedStringResource {
        let areas = model.areas.count
        let documents = node.totalDocuments
        if documents == 0 {
            if let files = model.fileCount, let folders = model.folderCount, files + folders > 0 {
                return FolderText.string("folder.summary.noDocuments \(FolderCounts.holds(files: files, folders: folders))")
            }
            return FolderText.string("folder.summary.empty")
        }
        let counted = FolderText.text("folder.counts.documents \(documents)")
        if areas > 0 { return FolderText.string("folder.summary.areas \(counted) \(FolderText.text("folder.count.areas \(areas)"))") }
        if node.folders.isEmpty { return FolderText.string("folder.summary.only \(counted)") }
        return FolderText.string("folder.summary.plain \(counted) \(FolderText.text("folder.count.folders \(node.folders.count)"))")
    }
}

/// The main areas as cards: the systems in this folder, or (when none was found) its subfolders. A card opens the
/// area's folder page.
struct FolderAreaGrid: View {
    let model: FolderPageModel
    let node: FolderTree.Node
    let navigation: FolderNavigation

    var body: some View {
        LazyVGrid(columns: SystemCardLink.columns, alignment: .leading, spacing: DS.Space.l) {
            let areas = model.areas
            if areas.isEmpty {
                ForEach(model.subfolders.prefix(24), id: \.self) { folder in
                    let count = model.tree.node(folder)?.totalDocuments ?? 0
                    FolderCard(
                        title: FolderPath.name(of: folder),
                        detail: count == 0 ? FolderText.string("folder.counts.none") : FolderText.string("folder.card.documents \(count)"),
                        pill: nil, help: FolderText.string("folder.card.folder.help \(FolderPath.name(of: folder))")
                    ) { navigation.openFolder(folder) }
                }
            } else {
                ForEach(areas.prefix(24), id: \.key) { area in
                    SystemOfFolder(model: model, system: area, navigation: navigation)
                }
            }
        }
        // A named group, so VoiceOver says what the cards are before reading them (the section header is a list row).
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(FolderText.string(model.areas.isEmpty ? "folder.section.folders" : "folder.section.areas")))
    }
}

/// One system as its card, opening the system's folder page.
struct SystemOfFolder: View {
    let model: FolderPageModel
    let system: SystemRow
    let navigation: FolderNavigation

    var body: some View {
        if let card = model.systemCards[system.key] {
            SystemCardLink(card: card, open: system.rootPaths.first.map { root in { navigation.openFolder(root) } })
        }
    }
}

struct FolderCard: View {
    let title: String
    let detail: LocalizedStringResource
    let pill: (String, String, Color)?
    let help: LocalizedStringResource
    let open: () -> Void

    var body: some View {
        Button(action: open) {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Label { Text(verbatim: title).font(.ds.headline).lineLimit(2) } icon: {
                    Image(systemName: "folder").foregroundStyle(Color.ds.accent)
                }
                Text(detail).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                if let pill {
                    KnowledgeStatusPill(title: pill.0, help: pill.1, tint: pill.2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(DS.Space.m)
            .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.ds.separator))
            .contentShape(RoundedRectangle(cornerRadius: 10))
        }
        .buttonStyle(.plain)
        .help(Text(help))
        .accessibilityElement(children: .combine)
        .accessibilityHint(Text(help))
    }
}

/// The README, shown as the folder's voice, with Open in Reader.
struct FolderReadmeBlock: View {
    let model: FolderPageModel
    let document: FolderDocument
    let navigation: FolderNavigation

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            switch model.readme {
            case let .lines(lines):
                ReadmeView(lines: lines)
            case .loading, .none:
                ProgressView { Text(FolderText.string("folder.readme.loading")) }.controlSize(.small)
            case .unavailable:
                Text(FolderText.string("folder.readme.unavailable"))
                    .font(.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
            }
            Button { navigation.openDocument(document) } label: {
                Text(FolderText.string("folder.readme.open \(document.fileName)"))
            }
            .help(Text(FolderText.string("folder.readme.open.help")))
        }
        .frame(maxWidth: 760, alignment: .leading)
        .padding(DS.Space.m)
        .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.ds.separator))
        // A named group, in the section header's words: VoiceOver says what this text is before reading it.
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(FolderText.string(model.path.isEmpty ? "folder.section.aboutProject" : "folder.section.aboutFolder")))
    }
}

/// One row of the contents outline. Its id is what the list selects: "f:<path>" for folders, "d:<path>" for
/// documents and "c:<path>" for any other file (code, assets, settings).
struct FolderItem: Identifiable, Hashable {
    enum Kind: Hashable {
        case folder(String)
        case document(String)
        case file(String)
        /// A line under an opened subfolder that says what is happening there (reading, empty, failed, cut short).
        case status(Status, folder: String)

        var path: String {
            switch self {
            case let .folder(path), let .document(path), let .file(path): path
            case let .status(state, folder): "\u{1}status:\(state.rawValue):\(folder)"
            }
        }
    }

    enum Status: String, Hashable {
        case reading, empty, failed, partial
    }

    let kind: Kind
    let name: String
    let detail: String
    let document: FolderDocument?
    let childrenSource: (() -> [FolderItem])?
    /// The symbol that says what sort of file it is (also named in the row's tooltip and VoiceOver label).
    var symbol = "doc"
    var kindWords = ""

    var id: String {
        switch kind {
        case let .folder(path): "f:\(path)"
        case let .document(path): "d:\(path)"
        case let .file(path): "c:\(path)"
        case let .status(state, folder): "s:\(state.rawValue):\(folder)"
        }
    }

    /// The line shown under a subfolder that is being read, is empty, could not be read or was cut short.
    static func status(_ state: Status, in folder: String) -> FolderItem {
        FolderItem(kind: .status(state, folder: folder), name: "", detail: "", document: nil, childrenSource: nil, symbol: "info.circle")
    }

    static func parse(_ id: String) -> Kind? {
        if id.hasPrefix("f:") { return .folder(String(id.dropFirst(2))) }
        if id.hasPrefix("d:") { return .document(String(id.dropFirst(2))) }
        if id.hasPrefix("c:") { return .file(String(id.dropFirst(2))) }
        if id.hasPrefix("s:") {
            let parts = id.dropFirst(2).split(separator: ":", maxSplits: 1, omittingEmptySubsequences: false)
            if parts.count == 2, let state = Status(rawValue: String(parts[0])) { return .status(state, folder: String(parts[1])) }
        }
        return nil
    }

    /// The id the list selects for `path`, whichever kind it is, among `items`.
    static func id(ofPath path: String, in items: [FolderItem]) -> String? {
        items.first { $0.kind.path == path }?.id
    }

    var children: [FolderItem]? { childrenSource?() }

    static func == (lhs: FolderItem, rhs: FolderItem) -> Bool { lhs.id == rhs.id }
    func hash(into hasher: inout Hasher) { hasher.combine(id) }

    /// The contents of `folder` from the documents tree alone (a daemon without the folder listing): subfolders
    /// first, then documents, each in Finder's name order.
    static func contents(of folder: String, in tree: FolderTree) -> [FolderItem] {
        guard let node = tree.node(folder) else { return [] }
        let folders = node.folders.map { path in
            let count = tree.node(path)?.totalDocuments ?? 0
            return FolderItem(
                kind: .folder(path), name: FolderPath.name(of: path),
                detail: FolderText.text("folder.row.documents \(count)"), document: nil,
                childrenSource: { contents(of: path, in: tree) }, symbol: "folder"
            )
        }
        let documents = node.documents.map { document in
            FolderItem(
                kind: .document(document.path), name: document.fileName, detail: document.title, document: document,
                childrenSource: nil, symbol: "doc.text", kindWords: FolderText.text("folder.kind.document")
            )
        }
        return folders + documents
    }

    /// The contents from the daemon's folder listing: every subfolder and every file, folders first, each group in
    /// Finder's name order. A subfolder has a disclosure triangle when `children` can say what is in it (it reads the
    /// folder when the triangle opens); without it a subfolder opens its page only.
    static func contents(entries: [FolderEntry], children: ((String) -> [FolderItem])? = nil) -> [FolderItem] {
        let items = entries.map { entry -> FolderItem in
            if entry.isFolder {
                return FolderItem(
                    kind: .folder(entry.path), name: entry.name, detail: FolderText.text("folder.kind.folder"), document: nil,
                    childrenSource: children.map { load in { load(entry.path) } }, symbol: "folder"
                )
            }
            if entry.isDocument, let uid = entry.docUID {
                let title = entry.title ?? entry.name
                return FolderItem(
                    kind: .document(entry.path), name: entry.name, detail: title,
                    document: FolderDocument(docUID: uid, path: entry.path, title: title),
                    childrenSource: nil, symbol: "doc.text", kindWords: FolderText.text("folder.kind.document")
                )
            }
            let words = FolderFileKind.words(entry.kind)
            let size = entry.sizeBytes.map { ByteCountFormatter.string(fromByteCount: $0, countStyle: .file) }
            return FolderItem(
                kind: .file(entry.path), name: entry.name, detail: [words, size].compactMap { $0 }.joined(separator: " \u{00B7} "),
                document: nil, childrenSource: nil, symbol: FolderFileKind.symbol(entry.kind), kindWords: words
            )
        }
        func rank(_ item: FolderItem) -> Int {
            if case .folder = item.kind { return 0 }
            return 1
        }
        return items.sorted {
            rank($0) != rank($1) ? rank($0) < rank($1) : FolderPath.precedes($0.name, $1.name)
        }
    }
}

/// What a file's role is called to a person, and its symbol (the listing's `kind` is an open string).
enum FolderFileKind {
    static func words(_ kind: String) -> String {
        switch kind {
        case "source": FolderText.text("folder.kind.source")
        case "test": FolderText.text("folder.kind.test")
        case "config": FolderText.text("folder.kind.config")
        case "manifest": FolderText.text("folder.kind.manifest")
        case "asset": FolderText.text("folder.kind.asset")
        case "knowledge": FolderText.text("folder.kind.document")
        default: FolderText.text("folder.kind.other")
        }
    }

    static func symbol(_ kind: String) -> String {
        switch kind {
        case "source", "test": "chevron.left.forwardslash.chevron.right"
        case "config", "manifest": "gearshape"
        case "asset": "photo"
        default: "doc"
        }
    }
}

/// The folder's contents as a native outline (Finder's list view): ↩ or a double-click opens; a folder opens its
/// page, a document the reader, any other file its file page.
struct FolderOutline: View {
    let items: [FolderItem]
    let model: FolderPageModel

    var body: some View {
        if items.isEmpty {
            Text(FolderText.string("folder.contents.empty"))
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .selectionDisabled()
        } else {
            OutlineGroup(items, children: \.children) { item in
                if case let .status(state, folder) = item.kind {
                    FolderStatusRow(state: state, folder: folder, model: model).tag(item.id).selectionDisabled()
                } else {
                    FolderRow(item: item).tag(item.id)
                }
            }
        }
    }
}

/// The line inside an opened subfolder that says what is going on there, with the next step where there is one.
struct FolderStatusRow: View {
    let state: FolderItem.Status
    let folder: String
    let model: FolderPageModel

    var body: some View {
        switch state {
        case .reading:
            // Reading starts when the triangle opens, and only then.
            ProgressView { Text(FolderText.string("folder.child.reading")) }
                .controlSize(.small)
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .task { model.loadChildren(of: folder) }
        case .empty:
            line("folder.child.empty")
        case .partial:
            line("folder.child.partial")
        case .failed:
            HStack(spacing: DS.Space.s) {
                Text(FolderText.string("folder.child.failed")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                Button { model.loadChildren(of: folder, retry: true) } label: { Text(FolderText.string("folder.child.retry")) }
                    .buttonStyle(.link)
                    .help(Text(FolderText.string("folder.child.retry.help")))
            }
        }
    }

    private func line(_ key: String.LocalizationValue) -> some View {
        Text(FolderText.string(key)).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
    }
}

struct FolderRow: View {
    let item: FolderItem

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Label {
                Text(verbatim: item.name).lineLimit(1).truncationMode(.middle)
            } icon: {
                Image(systemName: item.symbol)
                    .foregroundStyle(isFolder ? Color.ds.accent : Color.ds.labelSecondary)
            }
            Spacer(minLength: DS.Space.m)
            Text(verbatim: item.detail)
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .lineLimit(1)
                .truncationMode(.tail)
        }
        .help(Text(help))
        .accessibilityElement(children: .combine)
        .accessibilityLabel(Text(label))
    }

    private var isFolder: Bool {
        if case .folder = item.kind { return true }
        return false
    }

    private var help: LocalizedStringResource {
        switch item.kind {
        case .folder: FolderText.string("folder.row.folder.help")
        case .document: FolderText.string("folder.row.document.help")
        case .file: FolderText.string("folder.row.file.help \(item.kindWords)")
        case .status: FolderText.string("folder.row.folder.help")
        }
    }

    private var label: LocalizedStringResource {
        switch item.kind {
        case .folder: FolderText.string("folder.row.folder.a11y.plain \(item.name)")
        case .document: FolderText.string("folder.row.document.a11y \(item.detail) \(item.name)")
        case .file: FolderText.string("folder.row.file.a11y \(item.kindWords) \(item.name) \(item.detail)")
        case .status: FolderText.string("folder.child.reading")
        }
    }
}

/// The inspector beside a folder page: the facts about the folder and the areas in it (the Files view's home for
/// the briefing facts, §6.1).
struct FolderInspector: View {
    let feed: FolderInspectorFeed

    var body: some View {
        if let model = feed.model, model.phase == .loaded, let node = model.node {
            Form {
                Section {
                    LabeledContent { Text(node.totalDocuments, format: .number) } label: { Text(FolderText.string("folder.inspector.documents")) }
                    LabeledContent { Text(model.folderCount ?? node.folders.count, format: .number) } label: { Text(FolderText.string("folder.inspector.folders")) }
                    if let date = node.lastChangedAt {
                        LabeledContent { Text(date, format: .relative(presentation: .named)) } label: { Text(FolderText.string("folder.inspector.lastChange")) }
                    }
                    LabeledContent {
                        Text(verbatim: model.readmeDocument?.fileName ?? FolderText.text("folder.inspector.readme.none"))
                    } label: { Text(FolderText.string("folder.inspector.readme")) }
                } header: {
                    Text(FolderText.string("folder.inspector.thisFolder"))
                }
                if let system = model.ownSystem ?? model.enclosingSystem {
                    Section {
                        LabeledContent { Text(verbatim: system.title) } label: { Text(FolderText.string("folder.inspector.system")) }
                        LabeledContent { Text(verbatim: KnowledgeText.coverage(system.coverage)) } label: { Text(FolderText.string("folder.inspector.coverage")) }
                            .help(KnowledgeText.coverageHelp(system.coverage))
                        if let open = system.openFindings, open > 0 {
                            LabeledContent { Text(open, format: .number) } label: { Text(FolderText.string("folder.inspector.outOfDate")) }
                                .help(Text(FolderText.string("folder.inspector.outOfDate.help")))
                        }
                    } header: {
                        Text(FolderText.string("folder.inspector.partOf"))
                    }
                }
                let areas = model.areas
                if !areas.isEmpty {
                    Section {
                        ForEach(areas.prefix(12), id: \.key) { area in
                            LabeledContent { Text(verbatim: KnowledgeText.coverage(area.coverage)) } label: { Text(verbatim: area.title) }
                                .help(KnowledgeText.coverageHelp(area.coverage))
                        }
                    } header: {
                        Text(FolderText.string("folder.inspector.areas"))
                    }
                }
            }
            .formStyle(.grouped)
        } else {
            Text(FolderText.string("folder.inspector.empty"))
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}
