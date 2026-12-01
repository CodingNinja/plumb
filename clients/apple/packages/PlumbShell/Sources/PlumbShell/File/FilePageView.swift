import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI

/// What the file page asks of its window: open a folder page, a document, Findings; open or reveal the file itself.
/// The file actions are nil when the window cannot do them (no local copy of the repository).
struct FileNavigation {
    let openFolder: @MainActor (String) -> Void
    let openDocument: @MainActor (String, String) -> Void
    let showFindings: @MainActor () -> Void
    let openInEditor: (@MainActor () -> Void)?
    let revealInFinder: (@MainActor () -> Void)?
}

/// Hands the window's inspector the file page on screen.
@MainActor
@Observable
final class FileInspectorFeed {
    var model: FilePageModel?
}

/// Owns the page's model: a new file or scope gets a new one (`.id` at the call site).
struct FileHost: View {
    @State private var model: FilePageModel
    let navigation: FileNavigation
    let feed: FileInspectorFeed

    init(scope: Scope, path: String, environment: ShellEnvironment, navigation: FileNavigation, feed: FileInspectorFeed) {
        _model = State(initialValue: FilePageModel(scope: scope, path: path, backend: environment.backend))
        self.navigation = navigation
        self.feed = feed
    }

    var body: some View {
        FilePageView(model: model, navigation: navigation)
            .task {
                feed.model = model
                model.start()
            }
            .onDisappear {
                if feed.model === model { feed.model = nil }
                model.stop()
            }
    }
}

/// The file page (design/ideas.file-page.md): "what does our knowledge say about this file?". Documents about it,
/// decisions and ideas that name it, its system, what needs attention, then the code, read-only, below.
struct FilePageView: View {
    let model: FilePageModel
    let navigation: FileNavigation
    @SceneStorage("file.code") private var choice: ProfileChoice<FileCodeView> = .profileDefault
    /// Read so a profile change in Settings redraws the page at once.
    @AppStorage(ProfileDefaults.key) private var profileRaw = ""
    private var register: WordRegister { PageNames.register(profile: profileRaw) }

    private var shown: FileCodeView {
        _ = profileRaw
        return ProfileDefaults.value(of: FilePage.codeSetting, choice: choice)
    }

    var body: some View {
        content
            .navigationTitle(model.name)
            .onChange(of: profileRaw) { model.rewordCards() }
            .toolbar {
                ToolbarItem(placement: .automatic) {
                    Picker(selection: Binding(get: { shown }, set: { choice = .chosen($0) })) {
                        ForEach(FileCodeView.allCases, id: \.self) { view in
                            Text(view.title).tag(view)
                        }
                    } label: {
                        Text(FileText.string("file.code.picker"))
                    }
                    .pickerStyle(.segmented)
                    .help(Text(FileText.string("file.code.picker.help")))
                    .profileSeal(choice: $choice, setting: FilePage.codeSetting)
                }
            }
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .loading:
            StateView.loading(FileText.string("file.loading"))
        case let .failed(error):
            StateView.failure(error, title: FileText.string("file.failed")) { model.reload() }
        case .loaded:
            List {
                Section { FileHeader(model: model, navigation: navigation).fileBlockRow() }
                mentionsSection
                decisionsSection
                systemSection
                attentionSection
                codeSection
            }
            .listStyle(.inset)
            .scrollContentBackground(.hidden)
            .background(Color.ds.bgContent)
        }
    }

    // MARK: Sections

    @ViewBuilder private var mentionsSection: some View {
        Section {
            let rows = model.documentsAbout
            if rows.isEmpty {
                FileEmpty(key: model.decisionsAndIdeas.isEmpty ? "file.documents.empty" : "file.documents.emptyOther", model: model)
            } else {
                ForEach(rows) { MentionRow(mention: $0, navigation: navigation) }
            }
            if model.hasMoreMentions {
                Text(FileText.string("file.documents.more")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary).fileBlockRow()
            }
        } header: {
            Text(FileText.string("file.section.documents")).font(.ds.sectionLabel)
        }
    }

    @ViewBuilder private var decisionsSection: some View {
        Section {
            let rows = model.decisionsAndIdeas
            if rows.isEmpty {
                FileEmpty(key: "file.decisions.empty", model: model)
            } else {
                ForEach(rows) { MentionRow(mention: $0, navigation: navigation) }
            }
        } header: {
            Text(FileText.string("file.section.decisions")).font(.ds.sectionLabel)
        }
    }

    @ViewBuilder private var systemSection: some View {
        Section {
            let systems = model.containingSystems
            if systems.isEmpty {
                FileEmpty(key: register == .plain ? "file.plain.system.empty" : "file.system.empty", model: model)
            } else {
                LazyVGrid(columns: SystemCardLink.columns, alignment: .leading, spacing: DS.Space.l) {
                    ForEach(systems, id: \.key) { system in
                        if let card = model.systemCards[system.key] {
                            SystemCardLink(card: card, open: system.rootPaths.first.map { root in { navigation.openFolder(root) } })
                        }
                    }
                }
                .fileBlockRow()
            }
        } header: {
            Text(systemsSectionTitle).font(.ds.sectionLabel)
        }
    }

    /// "Systems" or "System"; a reader's "Project areas" is the Systems page's name from `PageNames`.
    private var systemsSectionTitle: LocalizedStringResource {
        let many = model.containingSystems.count > 1
        if register == .plain {
            return many ? PageNames.title(of: .systems, register: register) : FileText.string("file.plain.section.system")
        }
        return FileText.string(many ? "file.section.systems" : "file.section.system")
    }

    /// The tooltip of a finding row: where to go to see it and decide.
    private var attentionHelp: LocalizedStringResource {
        register == .plain
            ? FileText.string("file.plain.attention.help \(PageNames.string(of: .findings(nil), register: register))")
            : FileText.string("file.attention.help")
    }

    @ViewBuilder private var attentionSection: some View {
        Section {
            if model.findings.isEmpty {
                FileEmpty(key: "file.attention.empty", model: model)
            } else {
                ForEach(model.findings, id: \.findingID) { row in
                    Button { navigation.showFindings() } label: { FindingRowView(row: row) }
                        .buttonStyle(.plain)
                        .help(Text(attentionHelp))
                        .fileBlockRow()
                }
            }
        } header: {
            Text(FileText.string("file.section.attention")).font(.ds.sectionLabel)
        }
    }

    @ViewBuilder private var codeSection: some View {
        Section {
            FileCodeBlock(code: model.code, expanded: shown == .expanded, name: model.name, navigation: navigation).fileBlockRow()
        } header: {
            Text(FileText.string("file.section.code")).font(.ds.sectionLabel)
        }
    }
}

extension View {
    /// A content block inside the page's list: not selectable, no separator, the page's own background.
    func fileBlockRow() -> some View {
        selectionDisabled()
            .listRowSeparator(.hidden)
            .listRowBackground(Color.clear)
            .padding(.vertical, DS.Space.xs)
    }

    func fileCard() -> some View {
        frame(maxWidth: .infinity, alignment: .leading)
            .padding(DS.Space.m)
            .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.ds.separator))
            .contentShape(RoundedRectangle(cornerRadius: 10))
    }
}

/// An empty section says so in a sentence, and, while Plumb is still reading the repository, that it may fill in.
struct FileEmpty: View {
    let key: String.LocalizationValue
    let model: FilePageModel

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            Text(FileText.string(key)).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            if model.stillReading {
                Text(FileText.string("file.stillReading")).font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .fileBlockRow()
    }
}

/// One document that names the file: its title, whether it links or only mentions, and the sentence that does it.
struct MentionRow: View {
    let mention: FileMention
    let navigation: FileNavigation

    private var isLink: Bool { mention.entry.kind == .link }

    var body: some View {
        Button { navigation.openDocument(mention.entry.doc.docUID, mention.entry.doc.path) } label: {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Text(verbatim: mention.title).font(.ds.headline).lineLimit(2)
                    KnowledgeStatusPill(
                        title: FileText.text(isLink ? "file.mention.link" : "file.mention.mention"),
                        help: FileText.text(isLink ? "file.mention.link.help" : "file.mention.mention.help"),
                        tint: Color.ds.labelSecondary
                    )
                    Spacer(minLength: 0)
                }
                if let sentence = mention.entry.sentence, !sentence.isEmpty {
                    Text(verbatim: sentence).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(3)
                }
                Text(verbatim: mention.entry.doc.path).font(.ds.captionMono).foregroundStyle(Color.ds.labelTertiary)
                    .lineLimit(1).truncationMode(.middle)
            }
            .fileCard()
        }
        .buttonStyle(.plain)
        .help(Text(FileText.string("file.mention.open.help \(mention.title)")))
        .accessibilityHint(Text(FileText.string("file.mention.open.help \(mention.title)")))
        .fileBlockRow()
    }
}

/// The page's title, where the file lives, what it is, and the actions on the file itself.
struct FileHeader: View {
    /// Read so the page re-words the moment the profile changes.
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue
    private var register: WordRegister { PageNames.register(profile: profileRaw) }
    let model: FilePageModel
    let navigation: FileNavigation

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: "doc.text").foregroundStyle(Color.ds.accent).accessibilityHidden(true)
                Text(verbatim: model.name).font(.ds.pageTitle).lineLimit(2).accessibilityAddTraits(.isHeader)
                Spacer(minLength: DS.Space.m)
                if let system = model.system, let root = system.rootPaths.first {
                    Button { navigation.openFolder(root) } label: { Text(FileText.string("file.partOf \(system.title)")) }
                        .buttonStyle(.link)
                        .help(Text(FileText.string(register == .plain ? "file.plain.system.help \(system.title)" : "file.system.help \(system.title)")))
                }
            }
            HStack(spacing: DS.Space.xs) {
                Button { navigation.openFolder(model.folder) } label: {
                    Text(verbatim: model.folder.isEmpty ? model.path : model.folder).font(.ds.captionMono)
                }
                .buttonStyle(.link)
                .help(Text(FileText.string("file.folder.help")))
                Text(verbatim: "·").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
                Text(verbatim: kindWords).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            if model.page?.known == false {
                Text(FileText.string("file.notIndexed")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            HStack(spacing: DS.Space.s) {
                Button { navigation.openInEditor?() } label: { Label { Text(FileText.string("file.action.editor")) } icon: { Image(systemName: "square.and.pencil") } }
                    .disabled(navigation.openInEditor == nil)
                    .help(Text(FileText.string(navigation.openInEditor == nil ? "file.action.unavailable" : "file.action.editor.help")))
                Button { navigation.revealInFinder?() } label: { Label { Text(FileText.string("file.action.reveal")) } icon: { Image(systemName: "folder") } }
                    .disabled(navigation.revealInFinder == nil)
                    .help(Text(FileText.string(navigation.revealInFinder == nil ? "file.action.unavailable" : "file.action.reveal.help")))
                Button { copyToPasteboard(model.path) } label: { Label { Text(FileText.string("file.action.copy")) } icon: { Image(systemName: "doc.on.doc") } }
                    .help(Text(FileText.string("file.action.copy.help")))
                if model.page?.isDocument == true, let document = model.ownDocument {
                    Button { navigation.openDocument(document.docUID, document.path) } label: { Text(FileText.string("file.action.reader")) }
                        .help(Text(FileText.string("file.action.reader.help")))
                }
            }
            .controlSize(.regular)
        }
    }

    /// "Swift file", "Python file", or just "File" when Plumb has no name for the language.
    private var kindWords: String {
        guard let language = model.language else { return FileText.text("file.kind.plain") }
        return FileText.text("file.kind.language \(language.capitalized)")
    }
}

/// The code, read-only and monospaced: a short preview, or all of it. Coloured by kind of word (FileSyntax).
struct FileCodeBlock: View {
    let code: FilePageModel.Code
    let expanded: Bool
    let name: String
    let navigation: FileNavigation

    var body: some View {
        switch code {
        case .loading:
            ProgressView { Text(FileText.string("file.code.loading")) }.controlSize(.small)
        case .notIndexed:
            Text(FileText.string("file.code.notIndexed")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        case let .unavailable(message):
            Text(message).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        case let .lines(start, lines, language):
            if lines.isEmpty {
                Text(FileText.string("file.code.empty")).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            } else {
                block(start: start, lines: lines, language: language)
            }
        }
    }

    private func block(start: Int, lines: [String], language: String?) -> some View {
        let limit = expanded ? lines.count : min(lines.count, FilePage.previewLines)
        let shown = Array(lines.prefix(limit))
        let capped = expanded && lines.count >= FilePage.maxLines
        return VStack(alignment: .leading, spacing: DS.Space.s) {
            ScrollView(.horizontal) {
                HStack(alignment: .top, spacing: DS.Space.m) {
                    Text(verbatim: shown.indices.map { String(start + $0) }.joined(separator: "\n"))
                        .multilineTextAlignment(.trailing)
                        .foregroundStyle(Color.ds.labelTertiary)
                        .accessibilityHidden(true)
                    Text(FileSyntax.highlight(shown, language: language))
                        .textSelection(.enabled)
                        .accessibilityHint(Text(FileText.string("file.code.a11y \(name)")))
                }
                .font(.system(.callout, design: .monospaced))
                .fixedSize()
                .padding(DS.Space.m)
            }
            .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.ds.separator))
            if !expanded, lines.count > limit {
                Text(FileText.string("file.code.previewNote \(limit)")).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            } else if capped {
                Text(FileText.string("file.code.cappedNote \(FilePage.maxLines)")).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
    }
}

/// The inspector beside a file page: facts about the file.
struct FileInspector: View {
    /// Read so the page re-words the moment the profile changes.
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue
    private var register: WordRegister { PageNames.register(profile: profileRaw) }
    let feed: FileInspectorFeed

    var body: some View {
        if let model = feed.model, model.phase == .loaded {
            Form {
                Section {
                    LabeledContent { Text(verbatim: model.folder.isEmpty ? FileText.text("file.inspector.root") : model.folder) } label: { Text(FileText.string("file.inspector.folder")) }
                    LabeledContent { Text(verbatim: model.language?.capitalized ?? FileText.text("file.inspector.unknown")) } label: { Text(FileText.string("file.inspector.language")) }
                    if case let .lines(_, lines, _) = model.code {
                        LabeledContent {
                            Text(lines.count >= FilePage.maxLines ? FileText.text("file.inspector.linesAtLeast \(lines.count)") : FileText.text("file.inspector.lines \(lines.count)"))
                        } label: { Text(FileText.string("file.inspector.size")) }
                    }
                    if let change = model.page?.lastChanged {
                        let who = change.actor.isYou == true ? FileText.text("file.inspector.changed.you") : change.actor.name
                        LabeledContent {
                            VStack(alignment: .trailing, spacing: DS.Space.xxs) {
                                Text(FileText.text("file.inspector.changed.value \(change.at.formatted(date: .abbreviated, time: .omitted)) \(who) \(change.short)"))
                                Text(verbatim: change.subject).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
                            }
                            .multilineTextAlignment(.trailing)
                        } label: { Text(FileText.string("file.inspector.changed")) }
                            .help(Text(FileText.string("file.inspector.changed.help")))
                    } else {
                        LabeledContent { Text(FileText.string("file.inspector.changed.notYet")) } label: { Text(FileText.string("file.inspector.changed")) }
                            .help(Text(FileText.string("file.inspector.changed.help")))
                    }
                } header: {
                    Text(FileText.string("file.inspector.thisFile"))
                }
                Section {
                    LabeledContent { Text(Int(model.page?.docsAbout ?? Int64(model.mentions.count)), format: .number) } label: { Text(FileText.string("file.inspector.documents")) }
                        .help(Text(FileText.string("file.inspector.documents.help")))
                    LabeledContent { Text(model.findings.count, format: .number) } label: { Text(FileText.string("file.inspector.attention")) }
                } header: {
                    Text(FileText.string("file.inspector.knowledge"))
                }
                if let system = model.system {
                    Section {
                        LabeledContent { Text(verbatim: system.title) } label: { Text(FileText.string(register == .plain ? "file.plain.inspector.system" : "file.inspector.system")) }
                        LabeledContent { Text(verbatim: KnowledgeText.coverage(system.coverage)) } label: { Text(FileText.string("file.inspector.coverage")) }
                            .help(KnowledgeText.coverageHelp(system.coverage))
                    } header: {
                        Text(FileText.string("file.inspector.partOf"))
                    }
                }
            }
            .formStyle(.grouped)
        } else {
            Text(FileText.string("file.inspector.empty"))
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}
