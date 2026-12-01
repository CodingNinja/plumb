import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// The Documents page on the drill-in (nav-09, design/ideas.drill-in-navigation.md): picking a document makes the reader
/// the page on the right, the other documents shrink into the narrow column on the left, and the breadcrumb says
/// "Documents › Title". Return and a double-click go in; ⌘↩ and ⌥↩ still open a tab or a window. The folder stays one
/// command away: the strip above the reader has Show Folder (⌥⌘↑).

/// One document as a row of the narrow column. The key is the document's id.
struct DocumentDrillRow: DrillRowContent {
    var id: String { key }
    let key: String
    let symbol: String
    let title: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
    let healthSymbol: String

    init(_ row: WireDocumentRow) {
        let freshness = row.freshness.map(DSFreshnessBand.init) ?? .unknown
        let validity = row.validity.map(DSValidity.init) ?? .unknown
        let phrase = HealthWords.phrase(freshness: freshness, validity: validity)
        key = row.docUID
        symbol = DocumentIntents.symbol(row.intent).name
        title = row.title
        healthText = String(localized: phrase.title)
        healthHelp = String(localized: phrase.help)
        healthSymbol = phrase.symbol
        tone = switch phrase {
        case .upToDate, .keptAsRecord: .good
        case .mayBeOutOfDate, .needsALook: .watch
        case .notCheckedYet, .checking: .quiet
        }
    }
}

/// The reader on the right of the drilled-in Documents page: the document's own reader screen (the same one the reader
/// window shows), under a strip with its folder and the commands that belong to it.
struct DocumentDrillPage: View {
    let row: WireDocumentRow?
    let scope: Scope
    let client: PlumbClient?
    let documentOpening: DocumentOpening?
    @Environment(\.knowledgeNavigation) private var navigation
    @Environment(\.openURL) private var openURL

    private var folder: String {
        guard let path = row?.path, let slash = path.lastIndex(of: "/") else { return "" }
        return String(path[..<slash])
    }

    var body: some View {
        if let row {
            VStack(spacing: 0) {
                strip(row)
                Divider()
                if let client {
                    DocumentReaderPane(scope: scope, docUID: row.docUID, client: client).id(row.docUID)
                } else {
                    StateView.empty(
                        symbol: "doc.text", title: ShellText.library("library.documents.drill.noReader"),
                        message: ShellText.library("library.documents.drill.noReader.detail"))
                }
            }
            .background(Color.ds.bgContent)
        } else {
            StateView.empty(
                symbol: "doc.text.magnifyingglass", title: ShellText.library("library.documents.drill.gone"),
                message: ShellText.library("library.documents.drill.gone.detail"))
        }
    }

    private func strip(_ row: WireDocumentRow) -> some View {
        HStack(spacing: DS.Space.s) {
            Button {
                // In the window when the host can; else the folder's own link (the app opens it).
                if let navigation {
                    navigation(.folder(path: folder), "")
                } else {
                    openURL(PlumbLink(target: .folder(repoID: scope.repoID, path: folder, select: row.path)).url)
                }
            } label: {
                Label { Text(ShellText.library("library.documents.drill.folder")) } icon: { Image(systemName: "folder") }
            }
            .keyboardShortcut(.upArrow, modifiers: [.command, .option])
            .help(Text(ShellText.library("library.documents.drill.folder.help")))
            Text(verbatim: folder.isEmpty ? row.path : folder)
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(1).truncationMode(.head)
                .frame(maxWidth: .infinity, alignment: .leading)
            if let documentOpening {
                Button {
                    documentOpening.open(
                        DocumentOpening.Request(repoID: scope.repoID, docUID: row.docUID, path: row.path), at: .init(.newWindow))
                } label: {
                    Label { Text(ShellText.library("library.documents.drill.window")) } icon: { Image(systemName: "macwindow.badge.plus") }
                }
                .help(Text(ShellText.library("library.documents.drill.window.help")))
            }
        }
        .buttonStyle(.borderless)
        .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.xs)
    }
}

/// The reader screen for one document, with its own session.
private struct DocumentReaderPane: View {
    let scope: Scope
    let docUID: String
    @State private var session: ReaderSession
    @State private var composition: ReaderComposition

    init(scope: Scope, docUID: String, client: PlumbClient) {
        self.scope = scope
        self.docUID = docUID
        let composition = ReaderComposition()
        _composition = State(initialValue: composition)
        _session = State(
            initialValue: ReaderSession(
                backend: PlumbClientReaderBackend(client: client), renderer: RenderService(), extensions: composition.extensions,
                positions: UserDefaultsReadingPositionStore(), context: ReaderPreferences.context()))
    }

    var body: some View {
        ReaderScreen(session: session, composition: composition)
            .task { await session.open(scope: scope, docUID: docUID) }
    }
}
