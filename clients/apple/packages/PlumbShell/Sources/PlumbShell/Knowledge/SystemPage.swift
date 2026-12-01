import AppKit
import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI
import UniformTypeIdentifiers

/// One project area's page (sp-01): one calm reading column like the decision page. The hero says what the area is, one
/// verdict line says whether its documents can be trusted, then the documents, what is still open, decisions, ideas, the
/// code it covers and recent changes, and last a quiet group for AI assistants (decisions/sp-01-layout.md).
struct SystemPage: View {
    @Environment(\.wordRegister) private var register
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    let row: SystemRow
    let model: KnowledgeDetailModel<SystemsGetResult>
    let reloads: Int
    let repoID: String
    let documentOpening: DocumentOpening?
    let editorOpening: EditorOpening?
    /// The system's icon beside its name, with the way to change it (nil: no icon, as in renders).
    var icon: SystemPageIcon?
    /// The key whose sections to load, when it trails the row (the narrow column loads a page 150 ms after the last pick,
    /// so holding ↓ never loads one per row). Nil loads the row's own.
    var loadKey: String?

    @State private var showsWhy = false
    @State private var showsConnections = false
    @State private var copied = false

    private struct Request: Hashable {
        let key: String
        let reloads: Int
    }

    /// The answer for this row, nil while it loads or when it failed.
    private var result: SystemsGetResult? {
        if case let .ready(key, value) = model.phase, key == row.key { value } else { nil }
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: DS.Space.xxl) {
                    hero { go($0, proxy) }
                    content { go($0, proxy) }
                }
                .frame(maxWidth: DS.Reader.measure + 80, alignment: .leading)
                .frame(maxWidth: .infinity)
                .padding(.horizontal, DS.Space.xl)
                .padding(.vertical, DS.Space.xxl)
                .textSelection(.enabled)
            }
            .background(Color.ds.bgContent)
        }
        .task(id: Request(key: loadKey ?? row.key, reloads: reloads)) { await model.show(loadKey ?? row.key) }
        .focusedSceneValue(\.systemCommandTarget, commands)
        .sheet(isPresented: $showsConnections) {
            if let result { SystemConnectionsSheet(result: result, open: open) }
        }
    }

    private func go(_ anchor: SystemAnchor, _ proxy: ScrollViewProxy) {
        withAnimation(reduceMotion ? nil : .easeOut(duration: 0.2)) { proxy.scrollTo(anchor.rawValue, anchor: .top) }
    }

    // MARK: Hero

    private func hero(_ go: @escaping (SystemAnchor) -> Void) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                if let icon { SystemPageIconButton(icon: icon, title: row.title) }
                Text(verbatim: row.title)
                    .font(Font.ds.pageTitle)
                    .foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                    .drillPageTitle()
                    .draggableCapsule(result?.capsule, key: row.key)
            }
            lede
            SystemMetaLine(row: row, result: result, go: go, showsWhy: $showsWhy)
            actions
        }
    }

    /// The description in the Reader's lede voice; when Plumb has no trustworthy one, one quiet line with the next step.
    @ViewBuilder private var lede: some View {
        let text = (result?.summary?.text ?? row.summary)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !text.isEmpty {
            Text(verbatim: text).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary.opacity(0.85))
                .fixedSize(horizontal: false, vertical: true)
                .help(result?.summary?.path.map { String(format: KnowledgeText.w("system.lede.from", "From %@"), $0) } ?? "")
        } else if let result {
            let folder = row.rootPaths.first ?? row.title
            let next = String(format: KnowledgeText.w("system.lede.none", "No description yet. Add a README to %@, or pick the document that describes %@."), folder, row.title)
            let notSure = KnowledgeText.w("system.lede.notSure", "Not sure what this part is.")
            let note = result.summaryNote?.trimmingCharacters(in: .whitespacesAndNewlines)
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(verbatim: [notSure, note, next].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " "))
                    .font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                Text(verbatim: KnowledgeText.w("system.lede.askAI.unbuilt", "Asking AI to check this isn\u{2019}t built yet (ticket ac-08)."))
                    .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        } else {
            Color.clear.frame(height: 20)
        }
    }

    private var actions: some View {
        HStack(spacing: DS.Space.s) {
            if commands.canCopyForAI {
                Button { commands.copyForAI() } label: {
                    Label {
                        Text(verbatim: copied ? String(localized: ShellText.knowledge("knowledge.system.copied")) : CommandText.copyForAI(register: register))
                    } icon: { Image(systemName: copied ? "checkmark" : "doc.on.doc") }
                }
                .buttonStyle(.borderedProminent)
                .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.system.copyForAI.help" : "knowledge.system.copyForAI.help")))
            }
            if result != nil {
                Button { showsConnections = true } label: {
                    Label { Text(ShellText.knowledge("knowledge.system.connections")) } icon: { Image(systemName: "point.3.connected.trianglepath.dotted") }
                }
            }
            if commands.canShowImplementation {
                Button { commands.showImplementation() } label: {
                    Label { Text(ShellText.knowledge("knowledge.system.showImplementation")) } icon: { Image(systemName: "chevron.left.forwardslash.chevron.right") }
                }
                .help(Text(ShellText.knowledge("knowledge.system.showImplementation.help")))
            }
        }
        .controlSize(.regular)
        .labelStyle(.titleAndIcon)
        .popover(isPresented: $showsWhy, arrowEdge: .bottom) { SystemWhyPopover(row: row) }
    }

    // MARK: Content

    @ViewBuilder private func content(_ go: @escaping (SystemAnchor) -> Void) -> some View {
        switch model.phase {
        case let .ready(key, result) where key == row.key:
            SystemReadingBody(row: row, result: result, open: open, openCode: openCode, copyCapsule: copyCapsule, go: go)
        case let .failed(key, error) where key == row.key:
            SystemPageFailure(error: error, title: row.title) { Task { await model.show(row.key) } }
        default:
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                Text(ShellText.knowledge(register == .plain ? "knowledge.plain.system.loading" : "knowledge.system.loading")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityElement(children: .combine)
        }
    }

    // MARK: Actions

    private var commands: SystemCommands {
        let source = result?.sourceOfTruth
        let capsule = result?.capsule
        let opening = documentOpening
        let repoID = repoID
        return SystemCommands(
            canShowImplementation: source?.path != nil && opening != nil,
            showImplementation: {
                guard let source, let path = source.path, let opening else { return }
                opening(DocumentOpening.Request(repoID: repoID, docUID: source.docUID, path: path, intent: .showImplementation))
            },
            canCopyForAI: capsule != nil,
            copyForAI: { copyCapsule() }
        )
    }

    private func copyCapsule() {
        guard let markdown = result?.capsule?.markdown else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(markdown, forType: .string)
        AccessibilityNotification.Announcement(String(localized: ShellText.knowledge("knowledge.system.copied"))).post()
        copied = true
        Task {
            try? await Task.sleep(for: .seconds(1.5))
            copied = false
        }
    }

    /// Opens a document in the reader, at a heading or line when known; nil when the host has no reader.
    private var open: SystemOpen? {
        guard let documentOpening else { return nil }
        let repoID = repoID
        return SystemOpen { docUID, path, anchor, line in
            documentOpening(DocumentOpening.Request(
                repoID: repoID, docUID: docUID, path: path, anchor: anchor, evidence: line.map { EvidenceTarget(lineStart: Int($0)) }
            ))
        }
    }

    private var openCode: ((String, Int64?) -> Void)? {
        guard let editorOpening else { return nil }
        let repoID = repoID
        return { path, line in editorOpening(EditorOpening.Request(repoID: repoID, path: path, line: line.map(Int.init))) }
    }
}

/// Opens a document: (doc uid, path, heading anchor, line).
struct SystemOpen {
    let action: @MainActor (String, String, String?, Int64?) -> Void

    @MainActor func callAsFunction(_ docUID: String, _ path: String, anchor: String? = nil, line: Int64? = nil) {
        action(docUID, path, anchor, line)
    }
}

/// The menu bar's System commands (Edit > Copy for an AI Assistant or Agent ⇧⌘C, Document > Show Implementation ⌃⌘J) for the page on
/// screen.
struct SystemCommands: SystemCommandTarget {
    let canShowImplementation: Bool
    let showImplementation: @MainActor () -> Void
    let canCopyForAI: Bool
    let copyForAI: @MainActor () -> Void

    func performShowImplementation() { showImplementation() }
    func performCopyForAI() { copyForAI() }
}

/// "Why is this a system?": the rule, the folders and the name's source, in words. Renaming, merging and splitting
/// need an op the daemon does not have yet, so the popover explains and offers nothing it cannot do.
struct SystemWhyPopover: View {
    @Environment(\.wordRegister) private var register
    let row: SystemRow

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(ShellText.knowledge(register == .plain ? "knowledge.plain.systems.why" : "knowledge.systems.why")).font(Font.ds.headline)
            Text(ShellText.knowledge("knowledge.systems.nameFrom \(KnowledgeText.titleBasis(row.titleBasis))")).font(Font.ds.body)
            ForEach(row.derivationReasons ?? [], id: \.self) { reason in
                Label { Text(verbatim: reason) } icon: { Image(systemName: "checkmark.circle") }
                    .font(Font.ds.body)
            }
            if !row.rootPaths.isEmpty {
                Text(ShellText.knowledge("knowledge.system.why.folders \(row.rootPaths.joined(separator: ", "))"))
                    .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .padding(DS.Space.l)
        .frame(width: 360, alignment: .leading)
        .textSelection(.enabled)
    }
}

/// The page when `systems.get` failed: a system that vanished says so; anything else says what happened and offers a
/// retry.
struct SystemPageFailure: View {
    let error: ShellError
    let title: String
    let retry: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            if error.plumbCode == .notFound {
                Text(ShellText.knowledge("knowledge.system.gone \(title)")).font(Font.ds.body)
                Text(ShellText.knowledge("knowledge.system.gone.detail")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            } else {
                Text(error.copy).font(Font.ds.body)
                Button(action: retry) { Text(ShellText.knowledge("knowledge.system.retry")) }
            }
        }
    }
}

// MARK: - Dragging the capsule out

/// The capsule as a file: dragging the system's name out gives `engine-trim.capsule.md`.
struct CapsuleFile: Transferable {
    let markdown: String
    let fileName: String

    static var transferRepresentation: some TransferRepresentation {
        DataRepresentation(exportedContentType: UTType(filenameExtension: "md") ?? .plainText) { file in
            Data(file.markdown.utf8)
        }
        .suggestedFileName { $0.fileName }
    }
}

private extension View {
    @ViewBuilder func draggableCapsule(_ capsule: SystemCapsule?, key: String) -> some View {
        if let capsule {
            draggable(CapsuleFile(markdown: capsule.markdown, fileName: "\(key).capsule.md")) {
                Label {
                    Text(ShellText.knowledge("knowledge.system.capsule.tokens \(capsule.tokenEstimate)"))
                } icon: { Image(systemName: "doc.text") }
                .padding(DS.Space.s)
            }
        } else {
            self
        }
    }
}


/// The icon beside a System page's name: a button, because the way to change it is where the person looks (Reminders'
/// list icon). Its tooltip says what it is and what a click does; VoiceOver says the same.
struct SystemPageIcon {
    let symbol: String
    /// Opens Change Icon… for this system.
    let change: @MainActor () -> Void
    /// A hidden view behind the icon for the popover to point at.
    let anchor: AnyView
}

struct SystemPageIconButton: View {
    let icon: SystemPageIcon
    let title: String

    var body: some View {
        Button { icon.change() } label: {
            Image(systemName: icon.symbol).symbolRenderingMode(.monochrome).font(Font.ds.title1).foregroundStyle(.secondary)
        }
        .buttonStyle(.plain)
        .background { icon.anchor }
        .help(Text(SystemsGalleryText.resource("systems.icon.help \(title)")))
        .accessibilityLabel(Text(SystemsGalleryText.resource("systems.icon.a11y \(title)")))
    }
}
