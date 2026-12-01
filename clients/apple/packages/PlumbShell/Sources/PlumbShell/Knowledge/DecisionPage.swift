import AppKit
import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// One decision's page, written as a short article (design/product-pages.md section 5): the decision in one large
/// sentence, why, what else was considered, what it assumes, whether it is still true, where it applies and its
/// history. The list row holds most of it; `decisions.get` adds the options, assumptions, tripwires and what replaced
/// what, and the page says so while it reads them. Open Source, Show System and Copy for an AI Agent sit under the
/// opening facts. A part the record does not have is left out, or says in one calm line that the source is silent: it
/// is never filled in.
struct DecisionPage: View {
    let row: DecisionRow
    let model: KnowledgeDetailModel<DecisionsGetResult>
    let reloads: Int
    let actions: KnowledgeActions
    let select: (String) -> Void
    /// Writes the watches (dw-02); nil where the page has no backend (previews), which leaves the switches off.
    var watchModel: DecisionWatchModel?
    /// The key the sections should be read for, while the page sits in the drill-in's detail: it follows the open decision
    /// 150 ms after the last pick, so holding the down arrow never reads a page per row. The header shows at once. Nil
    /// reads at once (the list view, renders).
    var loadKey: String?
    @State private var copied = false
    @Environment(\.motionPolicy) private var motionPolicy
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback

    private struct Request: Hashable {
        let key: String
        let reloads: Int
        let waiting: Bool
    }

    private var result: DecisionsGetResult? {
        if case let .ready(key, result) = model.phase, key == row.key { return result }
        return nil
    }

    private var register: WordRegister { profile.wordRegister }
    private var health: DecisionHealthLine { DecisionHealthLine.make(row) }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: DS.Space.xxl) {
                    header
                    verdictSection(proxy)
                    whySection
                    meansSection
                    detailSections
                    footer
                    KnowledgeUnbuiltNote(text: ShellText.knowledge("knowledge.decisions.unbuilt"))
                }
                .frame(maxWidth: DS.Reader.measure + 80, alignment: .leading)
                .frame(maxWidth: .infinity)
                .padding(.horizontal, DS.Space.xl)
                .padding(.vertical, DS.Space.xxl)
                .textSelection(.enabled)
            }
            .background(Color.ds.bgContent)
        }
        .task(id: Request(key: row.key, reloads: reloads, waiting: loadKey != nil && loadKey != row.key)) {
            if loadKey == nil || loadKey == row.key { await model.show(row.key) }
        }
        .focusedSceneValue(\.systemCommandTarget, KnowledgeBriefCommands { copyBrief() })
    }

    // MARK: Header: label, title, the decision, one meta line

    private var header: some View {
        let title = DecisionWords.headline(row)
        let text = row.decision?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: KnowledgeText.w("decision.page.label", "Decision")).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                .textCase(.uppercase)
            Text(verbatim: title).font(Font.ds.pageTitle).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true).accessibilityAddTraits(.isHeader)
                .drillPageTitle()
            if !text.isEmpty, text.caseInsensitiveCompare(title) != .orderedSame {
                Text(verbatim: text).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary.opacity(0.85))
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let question = row.question, !question.isEmpty {
                Text("\(Text(ShellText.knowledge("decision.question")).foregroundStyle(Color.ds.labelTertiary)) \(Text(verbatim: question).foregroundStyle(Color.ds.labelSecondary))")
                    .font(Font.ds.callout)
            }
            metaLine
        }
    }

    /// `Accepted · Decided in March · Decision 0007 · Open in Reader`: the source is said once, here.
    private var metaLine: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
            Text(verbatim: DecisionWords.status(row.status, register: register)).foregroundStyle(KnowledgeTint.decision(row.status))
                .help(KnowledgeText.decisionStatusHelp(row.status))
            dot
            Text(verbatim: DecisionWords.decidedIn(row.decidedAt) ?? KnowledgeText.w("decision.dateMissing", "Decision date not recorded"))
            if canOpenSource {
                dot
                Button { actions.openSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine) } label: {
                    Text(verbatim: recordLinkTitle)
                }
                .buttonStyle(.link)
                .help(Text(ShellText.knowledge("decision.action.openSource.help")))
                .accessibilityLabel(Text(verbatim: recordLinkTitle))
            }
            dot
            Button { copyBrief() } label: {
                Text(verbatim: copied ? String(localized: ShellText.knowledge("knowledge.brief.copied")) : CommandText.copyForAI(register: register))
            }
            .buttonStyle(.link)
            .help(Text(ShellText.knowledge(register == .plain ? "knowledge.plain.decisions.brief.help" : "knowledge.decisions.brief.help")))
        }
        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
        .accessibilityElement(children: .contain)
    }

    private var dot: some View { Text(verbatim: "\u{00B7}").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true) }

    /// `Decision 0007 · Open in Reader` when the record is a document, `Open the source` for code.
    private var recordLinkTitle: String {
        let number = row.key.split(separator: ":").last.map(String.init) ?? ""
        let reader = row.sourceDocUID == nil ? KnowledgeText.w("decision.page.openCode", "Open in Editor") : KnowledgeText.w("decision.page.openReader", "Open in Reader")
        let isNumber = !number.isEmpty && number.allSatisfy(\.isNumber)
        return isNumber ? String(format: KnowledgeText.w("decision.page.record", "Decision %@ \u{00B7} %@"), number, reader) : reader
    }

    private var canOpenSource: Bool { actions.canOpenSource(docUID: row.sourceDocUID, path: row.sourcePath, line: row.sourceLine) }
    private var canShowSystem: Bool { actions.navigation != nil && !(row.subsystem ?? "").isEmpty }

    private func copyBrief() {
        actions.copyWithAnnouncement(KnowledgeBrief.decision(row, detail: result))
        copied = true
        Task {
            try? await Task.sleep(for: .seconds(1.5))
            copied = false
        }
    }

    // MARK: Is it still true?

    private func verdictSection(_ proxy: ScrollViewProxy) -> some View {
        let verdict = DecisionVerdict.make(row: row, result: result, watches: watchModel?.watches(for: row.key, from: result))
        return VStack(alignment: .leading, spacing: DS.Space.s) {
            SectionLabel(title: KnowledgeText.w("decision.section.stillTrue", "Is it still true?"))
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: verdict.symbol).foregroundStyle(verdict.tint).accessibilityHidden(true)
                Text(verbatim: verdict.sentence).font(Font.ds.body).fixedSize(horizontal: false, vertical: true)
            }
            .help(verdict.help)
            .accessibilityElement(children: .combine)
            .accessibilityHint(Text(verbatim: verdict.help))
            if !verdict.links.isEmpty {
                HStack(spacing: DS.Space.m) {
                    ForEach(verdict.links, id: \.title) { link in
                        Button { withAnimation(motionPolicy.reduces ? nil : .easeOut(duration: 0.2)) { proxy.scrollTo(link.anchor, anchor: .top) } } label: {
                            Text(verbatim: link.title).monospacedDigit()
                        }
                        .buttonStyle(.link)
                        .help(link.help)
                    }
                }
                .font(Font.ds.caption)
            }
        }
        .padding(.top, DS.Space.xs)
        .overlay(alignment: .top) { Rectangle().fill(Color.ds.separator).frame(height: 0.5).offset(y: -DS.Space.l) }
        .onChange(of: result) { _, new in if new != nil { watchModel?.adopt(reloads: reloads) } }
    }

    // MARK: Why, and what it means (Markdown)

    private var whySection: some View {
        let quote = row.rationale ?? ""
        let context = row.context ?? ""
        return PageSection(title: KnowledgeText.w("decision.section.why", "Why")) {
            if !quote.isEmpty {
                Text(verbatim: "\u{201C}\(quote)\u{201D}").font(Font.ds.body).italic().foregroundStyle(Color.ds.labelPrimary)
                    .padding(.leading, DS.Space.m)
                    .overlay(alignment: .leading) { Rectangle().fill(Color.ds.separator).frame(width: 3) }
            }
            if !context.isEmpty {
                prose(context)
            } else if quote.isEmpty {
                Text(ShellText.knowledge("decision.why.none")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
        }
    }

    @ViewBuilder private var meansSection: some View {
        PageSection(title: KnowledgeText.w("decision.section.means", "What it means")) {
            if let text = row.consequences, !text.isEmpty {
                prose(text)
            } else {
                Text(verbatim: KnowledgeText.w("decision.means.none", "The record doesn\u{2019}t say what follows from this.")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
        }
    }

    private func prose(_ text: String) -> some View {
        ReadmeView(lines: text.components(separatedBy: "\n"), limit: 400, article: true) { url in open(url) }
    }

    /// A web link opens the browser; a link to a document in the repository opens it in Plumb.
    private func open(_ url: URL) {
        if let scheme = url.scheme, !scheme.isEmpty {
            NSWorkspace.shared.open(url)
            return
        }
        let raw = url.absoluteString.components(separatedBy: "#")[0].removingPercentEncoding ?? ""
        guard !raw.isEmpty else { return }
        let base = ((row.sourcePath ?? "") as NSString).deletingLastPathComponent
        let joined = raw.hasPrefix("/") ? String(raw.dropFirst()) : (base.isEmpty ? raw : base + "/" + raw)
        let path = (joined as NSString).standardizingPath
        Task {
            if let uid = await watchModel?.documentUID(forPath: path), let opening = actions.documentOpening {
                opening(DocumentOpening.Request(repoID: actions.repoID, docUID: uid, path: path))
            } else if actions.canOpenSource(docUID: nil, path: path, line: nil) {
                actions.openSource(docUID: nil, path: path, line: nil)
            }
        }
    }

    // MARK: What the decision weighed, rests on, leaves open and watches (decisions.get)

    @ViewBuilder private var detailSections: some View {
        switch model.phase {
        case .idle, .loading:
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                Text(ShellText.knowledge("knowledge.decisions.loading")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            .frame(maxWidth: .infinity, minHeight: 240, alignment: .topLeading)
            .accessibilityElement(children: .combine)
        case let .failed(key, error):
            if key == row.key {
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    Text(error.copy).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    Button { Task { await model.show(row.key) } } label: { Text(ShellText.knowledge("knowledge.retry")) }
                }
            }
        case let .ready(key, result):
            if key == row.key {
                VStack(alignment: .leading, spacing: DS.Space.xxl) {
                    consideredSection(result.options)
                    restsSection(result.assumptions.filter { $0.kind != "open_question" })
                    openSection(result.assumptions.filter { $0.kind == "open_question" })
                    watchesSection(result)
                }
                .transition(motionPolicy.reduces ? .identity : .opacity)
            }
        }
    }

    private func consideredSection(_ options: [DecisionOptionRow]) -> some View {
        let ordered = options.filter { $0.outcome == "chosen" } + options.filter { $0.outcome != "chosen" }
        return PageSection(title: KnowledgeText.w("decision.section.considered", "What else was considered")) {
            if ordered.isEmpty {
                Text(verbatim: KnowledgeText.w("decision.considered.none", "The record doesn\u{2019}t list other options.")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
            ForEach(Array(ordered.enumerated()), id: \.offset) { _, option in OptionRow(option: option) }
        }
    }

    private func restsSection(_ items: [DecisionAssumption]) -> some View {
        PageSection(title: KnowledgeText.w("decision.section.rests", "What it rests on"), anchor: DecisionAnchor.rests) {
            if items.isEmpty {
                Text(verbatim: KnowledgeText.w("decision.rests.none", "The record doesn\u{2019}t say what it rests on.")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
            ForEach(Array(items.enumerated()), id: \.offset) { _, item in CheckRow(item: item, open: false) }
        }
    }

    private func openSection(_ items: [DecisionAssumption]) -> some View {
        PageSection(title: KnowledgeText.w("decision.section.open", "Still open"), anchor: DecisionAnchor.open) {
            if items.isEmpty {
                Text(verbatim: KnowledgeText.w("decision.open.none", "Nothing is left open.")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            }
            ForEach(Array(items.enumerated()), id: \.offset) { _, item in CheckRow(item: item, open: true) }
        }
    }

    private func watchesSection(_ result: DecisionsGetResult) -> some View {
        PageSection(title: KnowledgeText.w("decision.section.watches", "What Plumb watches"), anchor: DecisionAnchor.watches) {
            DecisionWatchesView(row: row, result: result, reloads: reloads, model: watchModel, actions: actions)
        }
    }

    // MARK: Footer: project area, replaces / replaced by

    @ViewBuilder private var footer: some View {
        let supersedes = result?.supersedes ?? []
        let replacedBy = result?.replacedBy ?? []
        let system = DecisionWords.systemTitle(row)
        if system != nil || !supersedes.isEmpty || !replacedBy.isEmpty {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                Rectangle().fill(Color.ds.separator).frame(height: 0.5)
                if let system {
                    HStack(spacing: DS.Space.s) {
                        Text(ShellText.knowledge(register == .plain ? "decision.plain.applies.system" : "decision.applies.system")).foregroundStyle(Color.ds.labelTertiary)
                        KnowledgeLinkButton(title: system, hint: ShellText.knowledge(register == .plain ? "knowledge.plain.link.system.hint" : "knowledge.link.system.hint"), enabled: canShowSystem) {
                            actions.showSystem(row.subsystem)
                        }
                    }
                }
                refs(ShellText.knowledge("knowledge.decisions.replaces"), supersedes)
                refs(ShellText.knowledge("knowledge.decisions.replacedBy"), replacedBy)
            }
            .font(Font.ds.caption)
        }
    }

    @ViewBuilder private func refs(_ label: LocalizedStringResource, _ refs: [KnowledgeRef]) -> some View {
        if !refs.isEmpty {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Text(label).foregroundStyle(Color.ds.labelTertiary)
                ForEach(refs, id: \.key) { ref in
                    Button { select(ref.key) } label: { Text(verbatim: ref.title) }
                        .buttonStyle(.link)
                        .help(Text(ShellText.knowledge("decision.ref.help")))
                }
            }
        }
    }
}

// MARK: - Parts

enum DecisionAnchor: String { case rests, open, watches }

/// A section label (small, secondary, a heading for VoiceOver) and what it says, with no box around the prose.
private struct PageSection<Content: View>: View {
    let title: String
    var anchor: DecisionAnchor?
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            SectionLabel(title: title)
            content()
        }
        .id(anchor?.rawValue ?? title)
    }
}

private struct SectionLabel: View {
    let title: String
    var body: some View {
        Text(verbatim: title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            .accessibilityAddTraits(.isHeader)
    }
}

/// One option: the chosen one carries a slim accent bar and its reason; the others sit a step quieter with theirs.
private struct OptionRow: View {
    let option: DecisionOptionRow
    private var chosen: Bool { option.outcome == "chosen" }

    var body: some View {
        HStack(alignment: .top, spacing: DS.Space.m) {
            Rectangle().fill(chosen ? Color.accentColor : Color.clear).frame(width: 3)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                    Text(verbatim: option.title).font(Font.ds.body.weight(chosen ? .semibold : .regular))
                        .foregroundStyle(chosen ? Color.ds.labelPrimary : Color.ds.labelSecondary)
                    Text(verbatim: KnowledgeText.optionOutcome(option.outcome)).font(Font.ds.caption)
                        .foregroundStyle(chosen ? Color.accentColor : Color.ds.labelTertiary)
                }
                if let reason = option.reason, !reason.isEmpty { inline(reason) }
                if let pros = option.pros, !pros.isEmpty { inline(pros, label: KnowledgeText.w("knowledge.option.pros", "In its favour")) }
                if let cons = option.cons, !cons.isEmpty { inline(cons, label: KnowledgeText.w("knowledge.option.cons", "Against it")) }
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityLabel(Text(verbatim: "\(option.title). \(KnowledgeText.optionOutcome(option.outcome))"))
    }

    private func inline(_ text: String, label: String? = nil) -> some View {
        var attributed = ReadmeBlocks.inline(text)
        if let label { attributed = AttributedString(label + ": ") + attributed }
        return Text(attributed).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
    }
}

/// One assumption or open question, as in Reminders: a state symbol, the sentence, its state in words, a tooltip that
/// says what to do. An open question says where it is tracked when its text names that.
private struct CheckRow: View {
    let item: DecisionAssumption
    let open: Bool

    private var state: (symbol: String, tint: Color, words: String, help: String) {
        if open {
            return ("questionmark.circle", Color.ds.signalWatch, KnowledgeText.w("decision.open.state", "Not answered yet"),
                    KnowledgeText.w("decision.open.help", "Nobody has answered this yet. When it is answered, update the decision."))
        }
        switch item.state {
        case "holds":
            return ("checkmark.circle", Color.ds.signalOk, KnowledgeText.w("decision.rests.holds", "Checked: still true"),
                    KnowledgeText.w("word.assumption.holds.help", "Plumb checked the evidence behind this and found no change."))
        case "changed":
            return ("exclamationmark.circle", Color.ds.signalWatch, KnowledgeText.w("decision.rests.changed", "Changed"),
                    KnowledgeText.w("word.assumption.changed.help", "The evidence behind this has changed. Check that the decision still makes sense."))
        default:
            return ("circle.dashed", Color.ds.labelTertiary, KnowledgeText.w("decision.rests.person", "Only a person can check this"),
                    KnowledgeText.w("decision.rests.unknown.help", "Plumb can\u{2019}t check this. If it stops being true, update the decision."))
        }
    }

    /// `#12`, `PROJ-34` or `issue 12` in the text: where the question is followed.
    private var tracked: String? {
        guard open, let regex = try? NSRegularExpression(pattern: #"(#\d+|\b[A-Z][A-Z0-9]+-\d+\b|\b[Ii]ssue \d+\b)"#) else { return nil }
        let text = item.text
        guard let m = regex.firstMatch(in: text, range: NSRange(text.startIndex..., in: text)), let r = Range(m.range, in: text) else { return nil }
        return String(format: KnowledgeText.w("decision.open.trackedIn", "Tracked in %@"), String(text[r]))
    }

    var body: some View {
        let s = state
        let tracked = tracked
        let words = tracked.map { "\(s.words) \u{00B7} \($0)" } ?? s.words
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
            Image(systemName: s.symbol).foregroundStyle(s.tint).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(verbatim: item.text).font(Font.ds.body).fixedSize(horizontal: false, vertical: true)
                ForEach(item.points ?? [], id: \.self) { point in
                    Text(verbatim: "\u{2013} \(point)").font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Text(verbatim: words).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .help(s.help)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(item.text). \(words)"))
        .accessibilityHint(Text(verbatim: s.help))
    }
}

extension DecisionWords {
    /// What a tripwire watches for, as a sentence a reader understands: `Plumb watches for the package “ioredis”.`
    static func tripwireSentence(_ wire: DecisionTripwire) -> String {
        let w = KnowledgeText.w
        let what: String
        switch wire.kind {
        case "package": what = String(format: w("word.tripwire.package", "the package “%@”"), wire.pattern)
        case "import": what = String(format: w("word.tripwire.import", "the import “%@”"), wire.pattern)
        case "keyword": what = String(format: w("word.tripwire.keyword", "the word “%@”"), wire.pattern)
        case "path_glob": what = String(format: w("word.tripwire.path", "files matching “%@”"), wire.pattern)
        default: what = "“\(wire.pattern)”"
        }
        return String(format: w("decision.tripwire.watches", "Plumb watches for %@."), what)
    }
}
