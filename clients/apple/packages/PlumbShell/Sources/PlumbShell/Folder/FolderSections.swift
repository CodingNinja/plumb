import PlumbClient
import PlumbDesign
import SwiftUI

/// "Documents in this folder": the documents that sit directly in it, each opening in the reader. The Overview's list;
/// the Files view lists them in its contents.
struct FolderDocumentsSection: View {
    let documents: [FolderDocument]
    let navigation: FolderNavigation
    /// The folder's repository, for each document's AI one-liner (m89-15). Nil: no one-liners.
    var repoID: String?
    static let shown = 8

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            ForEach(documents.prefix(Self.shown)) { document in
                Button { navigation.openDocument(document) } label: {
                    HStack(spacing: DS.Space.s) {
                        Image(systemName: "doc.text").foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
                        Text(verbatim: document.title).font(.ds.body).lineLimit(1)
                        Spacer(minLength: DS.Space.m)
                        Text(verbatim: document.fileName)
                            .font(.ds.captionMono).foregroundStyle(Color.ds.labelSecondary).lineLimit(1).truncationMode(.middle)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(Text(FolderText.string("folder.documents.open.help \(document.title)")))
                .accessibilityLabel(Text(FolderText.string("folder.documents.open.a11y \(document.title) \(document.fileName)")))
                // Under the title, only once written (a hypothesis, tagged, with Why?).
                AIDocSummarySlot(repoID: repoID, docUID: document.docUID).padding(.leading, DS.Space.xl)
            }
            if documents.count > Self.shown {
                Text(FolderText.string("folder.documents.more \(documents.count - Self.shown)"))
                    .font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .frame(maxWidth: 680, alignment: .leading)
    }
}

/// "Decisions and ideas": the ones recorded in this folder's documents; a row opens the Decisions or Ideas screen at it.
struct FolderConcernsSection: View {
    let concerns: [FolderConcern]
    let navigation: FolderNavigation
    static let shown = 6

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            ForEach(concerns.prefix(Self.shown)) { concern in
                Button { navigation.openConcern(concern) } label: {
                    HStack(spacing: DS.Space.s) {
                        Text(verbatim: kind(concern)).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                            .frame(minWidth: 52, alignment: .leading)
                        Text(verbatim: concern.title).font(.ds.body).lineLimit(2)
                        Spacer(minLength: DS.Space.m)
                        Text(verbatim: concern.status.capitalized).font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(Text(FolderText.string("folder.concern.help \(kind(concern)) \(FolderPath.name(of: concern.sourcePath))")))
                .accessibilityLabel(Text(FolderText.string("folder.concern.a11y \(kind(concern)) \(concern.title) \(concern.status)")))
            }
            if concerns.count > Self.shown {
                Text(FolderText.string("folder.concern.more \(concerns.count - Self.shown)"))
                    .font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .frame(maxWidth: 680, alignment: .leading)
    }

    private func kind(_ concern: FolderConcern) -> String {
        FolderText.text(concern.kind == .decision ? "folder.concern.decision" : "folder.concern.idea")
    }
}

/// "What needs attention": findings about anything in this folder, each opening Findings. Says what it is doing while
/// it checks and says so when nothing needs a look (only once the answer is in).
struct FolderAttentionSection: View {
    /// Read so the page re-words the moment the profile changes.
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue
    private var register: WordRegister { PageNames.register(profile: profileRaw) }
    let model: FolderPageModel
    let navigation: FolderNavigation

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxs) {
            if !model.attentionLoaded {
                ProgressView { Text(FolderText.string("folder.attention.loading")) }.controlSize(.small)
            } else if model.attention.isEmpty {
                Text(FolderText.string("folder.attention.none"))
                    .font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                if model.stillReading {
                    Text(FolderText.string("folder.attention.stillReading"))
                        .font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                }
            } else {
                ForEach(model.attention, id: \.findingID) { row in
                    Button { navigation.showFindings() } label: { FindingRowView(row: row) }
                        .buttonStyle(.plain)
                        .help(Text(FolderText.string(register == .plain
                            ? "folder.plain.attention.help \(PageNames.string(of: .findings(nil), register: register))"
                            : "folder.attention.help")))
                }
                if model.attentionTotal > model.attention.count {
                    Button { navigation.showFindings() } label: {
                        let more = model.attentionTotal - model.attention.count
                        Text(register == .plain
                            ? FolderText.string("folder.plain.attention.more \(more) \(PageNames.string(of: .findings(nil), register: register))")
                            : FolderText.string("folder.attention.more \(more)"))
                    }
                    .buttonStyle(.link)
                }
            }
        }
        .frame(maxWidth: 760, alignment: .leading)
    }
}

/// "Documents that name this folder": the ones that link to it or mention it by its path, each with the sentence that
/// does. It says what it covers (a document that names a file inside the folder is on that file's page) and what it
/// found, including "none" and "could not check".
struct FolderMentionsSection: View {
    let model: FolderPageModel
    let navigation: FolderNavigation
    static let shown = 8

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            switch model.mentionsState {
            case .loading:
                ProgressView { Text(FolderText.string("folder.mentions.loading")) }.controlSize(.small)
            case .unavailable:
                note("folder.mentions.unavailable")
            case .loaded:
                if model.mentions.isEmpty {
                    note("folder.mentions.empty")
                } else {
                    ForEach(model.mentions.prefix(Self.shown)) { row in
                        mention(row)
                    }
                    if model.mentions.count > Self.shown || model.mentionsMore {
                        note("folder.mentions.more")
                    }
                }
                Text(FolderText.string("folder.mentions.scope")).font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .frame(maxWidth: 680, alignment: .leading)
    }

    private func note(_ key: String.LocalizationValue) -> some View {
        Text(FolderText.string(key)).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary)
    }

    private func mention(_ row: FileMention) -> some View {
        let isLink = row.entry.kind == .link
        let document = row.document ?? FolderDocument(docUID: row.entry.doc.docUID, path: row.entry.doc.path, title: row.title)
        return Button { navigation.openDocument(document) } label: {
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                HStack(spacing: DS.Space.s) {
                    Image(systemName: "doc.text").foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
                    Text(verbatim: row.title).font(.ds.body).lineLimit(1)
                    Spacer(minLength: DS.Space.m)
                    Text(FolderText.string(isLink ? "folder.mentions.link" : "folder.mentions.mention"))
                        .font(.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                }
                if let sentence = row.entry.sentence, !sentence.isEmpty {
                    Text(verbatim: sentence).font(.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(2)
                        .padding(.leading, DS.Space.l)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(Text(FolderText.string("folder.documents.open.help \(row.title)")))
        .accessibilityLabel(Text(FolderText.string("folder.mentions.a11y \(row.title) \(isLink ? FolderText.text("folder.mentions.link") : FolderText.text("folder.mentions.mention"))")))
    }
}
