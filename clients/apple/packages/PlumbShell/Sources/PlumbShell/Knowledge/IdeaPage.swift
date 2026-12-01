import PlumbClient
import PlumbDesign
import SwiftUI

/// One idea's page, one reading column like the decision and project area pages (decisions/ip-02-layout.md): the idea
/// and what it is, one line of facts in words, where it is written up, why it waits, when to look again, and what it
/// touches. Everything it shows is in the list row, so it needs no read of its own. A part the record does not have is
/// left out or says so in one quiet line: it is never filled in.
struct IdeaPage: View {
    let row: IdeaRow
    let actions: KnowledgeActions
    @State private var copied = false
    @Environment(\.drillPlace) private var drillPlace
    @Environment(\.nestedDecisionModel) private var decisionModel
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback

    private var register: WordRegister { profile.wordRegister }
    private var revisit: IdeaRevisit? { IdeaRevisit.make(row.revisitWhen) }
    private var canOpenSource: Bool { actions.canOpenSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine) }
    private var canShowSystem: Bool { actions.navigation != nil && !(row.subsystem ?? "").isEmpty }
    private var writtenUp: [IdeaRelatedDocument] { (row.relatedDocuments ?? []).filter { $0.role == "written_up_in" } }
    private var related: [IdeaRelatedDocument] { (row.relatedDocuments ?? []).filter { $0.role != "written_up_in" } }

    var body: some View {
        KnowledgeDetailFrame {
            VStack(alignment: .leading, spacing: DS.Space.xxl) {
                hero
                writtenUpSection
                whySection
                revisitSection
                codeSection
                decisionSection
            }
            .frame(maxWidth: 680, alignment: .leading)
        }
        .focusedSceneValue(\.systemCommandTarget, KnowledgeBriefCommands { copyBrief() })
    }

    // MARK: Hero

    private var hero: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: IdeaWords.headline(row))
                .font(Font.ds.pageTitle).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
                .drillPageTitle()
            if let lede {
                Text(verbatim: lede).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary.opacity(0.85))
                    .fixedSize(horizontal: false, vertical: true)
            }
            metaLine
            Button { copyBrief() } label: {
                Label {
                    Text(verbatim: copied ? String(localized: ShellText.knowledge("knowledge.brief.copied")) : CommandText.copyForAI(register: register))
                } icon: { Image(systemName: copied ? "checkmark" : "doc.on.doc") }
            }
            .buttonStyle(.borderedProminent).controlSize(.regular)
            .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.ideas.brief.help" : "knowledge.ideas.brief.help")))
        }
    }

    /// What the idea is, in the source's words. Never the title again.
    private var lede: String? {
        let text = nonEmpty(row.summary) ?? nonEmpty(row.reasoning)
        guard let text, text.caseInsensitiveCompare(IdeaWords.headline(row)) != .orderedSame else { return nil }
        return text
    }

    /// `Waiting · Weather and tides · Written down in March · Backlog list · Open in Reader`: words and links, no pills.
    private var metaLine: some View {
        SystemFlow(spacing: DS.Space.s, lineSpacing: DS.Space.xxs) {
            metaItem {
                Text(verbatim: statusWord).foregroundStyle(statusTint).fontWeight(.medium)
                    .help(KnowledgeText.ideaStatusHelp(row.status))
            }
            if let system = IdeaWords.systemTitle(row) {
                metaItem {
                    if canShowSystem {
                        Button { actions.showSystem(row.subsystem) } label: { Text(verbatim: system) }
                            .buttonStyle(.link)
                            .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.link.system.hint" : "knowledge.link.system.hint")))
                    } else {
                        Text(verbatim: system)
                    }
                }
            }
            if let dated = IdeaWords.dated(row) {
                metaItem { Text(verbatim: dated).help(Text(verbatim: IdeaWords.datedHelp(row))) }
            }
            metaItem(last: true) { sourceItem }
        }
        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
        .accessibilityElement(children: .contain)
    }

    private func metaItem<V: View>(last: Bool = false, @ViewBuilder _ content: () -> V) -> some View {
        HStack(spacing: DS.Space.s) {
            content()
            if !last { Text(verbatim: "\u{00B7}").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true) }
        }
    }

    @ViewBuilder private var sourceItem: some View {
        let kind = nonEmpty(row.sourceLabel).map(Self.shortLabel) ?? KnowledgeText.ideaSource(row.extractor)
        HStack(spacing: DS.Space.xs) {
            Text(verbatim: kind)
            if canOpenSource {
                Text(verbatim: "\u{00B7}").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
                Button { actions.openSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine) } label: {
                    Text(verbatim: row.sourceDocUID == nil ? KnowledgeText.w("idea.openInEditor", "Open in Editor") : KnowledgeText.w("idea.openInReader", "Open in Reader"))
                }
                .buttonStyle(.link)
                .help(Text(ShellText.knowledge("idea.action.openSource.help")))
            }
        }
    }

    /// `Backlog list in docs/plans/backlog.md` reads as `Backlog list`; the path is the tooltip of the link's document.
    private static func shortLabel(_ label: String) -> String {
        label.components(separatedBy: " in ").first.map { $0.isEmpty ? label : $0 } ?? label
    }

    private var statusWord: String {
        switch row.status {
        case "deferred": return KnowledgeText.w("idea.status.waiting", "Waiting")
        case "proposed", "exploring": return KnowledgeText.w("idea.status.proposedWord", "Proposed")
        case "implemented": return KnowledgeText.w("idea.status.takenUp", "Taken up")
        case "rejected", "abandoned": return KnowledgeText.w("idea.status.dropped", "Dropped")
        default: return IdeaWords.status(row.status, register: register)
        }
    }

    private var statusTint: Color {
        switch row.status {
        case "implemented": return Color.ds.signalOk
        case "deferred": return Color.ds.signalWatch
        default: return Color.ds.labelSecondary
        }
    }

    private func copyBrief() {
        actions.copyWithAnnouncement(KnowledgeBrief.idea(row))
        copied = true
        Task {
            try? await Task.sleep(for: .seconds(1.5))
            copied = false
        }
    }

    // MARK: Where it's written up

    @ViewBuilder private var writtenUpSection: some View {
        if !writtenUp.isEmpty || !related.isEmpty {
            KnowledgeArticleSection(title: KnowledgeText.w("idea.section.writtenUp", "Where it\u{2019}s written up")) {
                ForEach(writtenUp, id: \.docUID) { docRow($0, prominent: true) }
                if !related.isEmpty {
                    if !writtenUp.isEmpty {
                        Text(verbatim: KnowledgeText.w("idea.section.relatedDocs", "Related")).font(Font.ds.caption)
                            .foregroundStyle(Color.ds.labelTertiary).accessibilityAddTraits(.isHeader)
                    }
                    ForEach(related, id: \.docUID) { docRow($0, prominent: false) }
                }
            }
        }
    }

    private func docRow(_ doc: IdeaRelatedDocument, prominent: Bool) -> some View {
        let title = nonEmpty(doc.title) ?? SystemDocTitle.title(path: doc.path, fallback: doc.path)
        let folder = (doc.path as NSString).deletingLastPathComponent
        return VStack(alignment: .leading, spacing: DS.Space.xxs) {
            Button { actions.openSource(docUID: doc.docUID, path: doc.path, line: nil) } label: {
                Text(verbatim: title).font(prominent ? Font.ds.title2 : Font.ds.body).multilineTextAlignment(.leading)
            }
            .buttonStyle(.link)
            .help(Text(verbatim: String(format: KnowledgeText.w("idea.doc.open.help", "Open %@ in the Reader."), doc.path)))
            if !folder.isEmpty {
                Text(verbatim: folder).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .accessibilityElement(children: .contain)
    }

    // MARK: Why it waits

    @ViewBuilder private var whySection: some View {
        if row.status != "implemented" {
            KnowledgeArticleSection(title: IdeaWords.whyWaitsTitle(row.status)) {
                if let text = nonEmpty(row.whyNot) {
                    Text(verbatim: text).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary)
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    Text(verbatim: KnowledgeText.w("idea.why.none", "No reason written down."))
                        .font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
                }
            }
        }
    }

    // MARK: When to look again

    @ViewBuilder private var revisitSection: some View {
        if row.status != "implemented" {
            KnowledgeArticleSection(title: KnowledgeText.w("idea.section.lookAgain", "When to look again")) {
                if let revisit {
                    revisitText(revisit)
                    Text(verbatim: KnowledgeText.w("idea.revisit.unwatched", "Plumb shows this, but doesn\u{2019}t remind you yet."))
                        .font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                } else {
                    Text(verbatim: KnowledgeText.w("idea.revisit.none", "The source does not say when to look at this again."))
                        .font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
                }
            }
        }
    }

    @ViewBuilder private func revisitText(_ revisit: IdeaRevisit) -> some View {
        Text(verbatim: revisit.full.prefix(1).uppercased() + revisit.full.dropFirst())
            .font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary).fixedSize(horizontal: false, vertical: true)
        if let milestone = row.revisitMilestone {
            Button { actions.openSource(docUID: milestone.docUID, path: milestone.path, line: nil) } label: {
                Text(verbatim: milestone.name.hasPrefix(milestone.id) ? milestone.name : "\(milestone.id) \u{00B7} \(milestone.name)")
            }
            .buttonStyle(.link).font(Font.ds.body)
            .help(Text(verbatim: String(format: KnowledgeText.w("idea.milestone.help", "Open the plan that describes %@."), milestone.id)))
        }
    }

    // MARK: Code and decision

    @ViewBuilder private var codeSection: some View {
        let paths = row.relatedPaths ?? []
        if !paths.isEmpty {
            KnowledgeArticleSection(title: KnowledgeText.w("idea.related.files", "Code it is about")) {
                VStack(alignment: .leading, spacing: DS.Space.xxs) {
                    ForEach(paths, id: \.self) { path in
                        if actions.editorOpening != nil {
                            Button { actions.openCode(path) } label: { Text(verbatim: path).font(Font.ds.codeUI) }
                                .buttonStyle(.link)
                                .help(Text(ShellText.knowledge("knowledge.tripwire.open.help")))
                        } else {
                            Text(verbatim: path).font(Font.ds.codeUI)
                        }
                    }
                }
            }
        }
    }

    @ViewBuilder private var decisionSection: some View {
        if let decision = nonEmpty(row.relatedDecision) {
            KnowledgeArticleSection(title: KnowledgeText.w("idea.related.decision", "Related decision")) {
                KnowledgeLinkButton(
                    title: row.relatedDecisionTitle ?? decision, hint: ShellText.knowledge("knowledge.link.decision.hint"),
                    enabled: actions.navigation != nil
                ) {
                    if drillPlace?.openDecisionDeeper(decision, reading: decisionModel) != true { actions.showDecision(decision) }
                }
                .font(Font.ds.body)
            }
        }
    }

    private func nonEmpty(_ text: String?) -> String? {
        let trimmed = text?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return trimmed.isEmpty ? nil : trimmed
    }
}
