import PlumbClient
import PlumbDesign
import SwiftUI

/// The parts of the project area page a count or a link can scroll to.
enum SystemAnchor: String { case documents, questions, decisions, ideas, code, recent }

private func w(_ key: String, _ english: String) -> String { KnowledgeText.w(key, english) }
private func plural(_ n: Int, _ one: String, _ many: String) -> String { "\(n.formatted()) \(n == 1 ? one : many)" }

// MARK: - Words

enum SystemDocTitle {
    /// A readable title from a file name: `docs/decisions/0048-stored-outputs.md` is "Stored outputs". The path stays in the
    /// tooltip (`systems.get` carries no document titles yet).
    static func title(path: String?, fallback: String) -> String {
        guard let path, !path.isEmpty else { return fallback }
        let file = (path as NSString).lastPathComponent
        let stem = (file as NSString).deletingPathExtension
        if ["readme", "index"].contains(stem.lowercased()) {
            let dir = ((path as NSString).deletingLastPathComponent as NSString).lastPathComponent
            return dir.isEmpty ? stem : "\(stem) (\(dir))"
        }
        var chars = Substring(stem)
        let digits = chars.prefix { $0.isNumber }
        if !digits.isEmpty {
            let rest = chars.dropFirst(digits.count)
            let trimmed = rest.drop { "-_. ".contains($0) }
            if !trimmed.isEmpty, trimmed.count < rest.count { chars = trimmed }
        }
        let spaced = String(chars).replacingOccurrences(of: "-", with: " ").replacingOccurrences(of: "_", with: " ")
        return spaced.prefix(1).uppercased() + spaced.dropFirst()
    }
}

/// The one line that says whether the documents can be trusted: a symbol, a sentence, a way to look.
struct SystemTrust {
    let symbol: String
    let tint: Color
    let sentence: String
    let help: String
    let canReview: Bool

    private static let retired: Set<String> = ["superseded", "archived", "historical", "completed"]

    static func isCurrent(_ doc: SystemDocument) -> Bool {
        !retired.contains(doc.lifecycle ?? "") && doc.freshness != "exempt"
    }

    static func isOutdated(_ doc: SystemDocument) -> Bool { doc.freshness == "drifting" || doc.freshness == "stale" }

    static func make(_ result: SystemsGetResult) -> SystemTrust {
        let docs = result.documents.filter(isCurrent)
        let outdated = docs.filter(isOutdated).count
        let fresh = docs.filter { $0.freshness == "fresh" }.count
        let claims = result.claimsAtRisk?.count ?? 0
        let help = w("system.trust.help", "Plumb compares each document with the code it describes. \u{201C}May be out of date\u{201D} means the code changed since the document was written or last checked.")

        var parts: [String] = []
        if docs.isEmpty {
            parts.append(w("system.trust.noDocs", "No documents describe this part yet."))
        } else if outdated == 0 && fresh == docs.count {
            parts.append(docs.count == 1 ? w("system.trust.allOne", "The document is up to date.") : w("system.trust.all", "All documents are up to date."))
        } else if fresh * 2 >= docs.count && fresh > 0 {
            parts.append(w("system.trust.most", "Most documents are up to date."))
        } else if fresh > 0 {
            parts.append(w("system.trust.some", "Only some documents are up to date."))
        } else if outdated == 0 {
            parts.append(w("system.trust.unchecked", "Plumb can\u{2019}t check these documents against the code yet."))
        }
        if outdated > 0 {
            parts.append(String(format: outdated == 1
                ? w("system.trust.outdatedOne", "%lld may be out of date because the code moved since it was written.")
                : w("system.trust.outdated", "%lld may be out of date because the code moved since they were written."), outdated))
        }
        if claims > 0 {
            parts.append(claims == 1 ? w("system.trust.claimOne", "One statement no longer matches the code.") : String(format: w("system.trust.claims", "%lld statements no longer match the code."), claims))
        }
        if let src = result.sourceOfTruth, let path = src.path {
            parts.append(String(format: w("system.trust.source", "Start with \u{201C}%@\u{201D}, the one to trust."), SystemDocTitle.title(path: path, fallback: path)))
        } else if let competing = result.competing, competing.count > 1 {
            parts.append(String(format: w("system.trust.competing", "%lld documents compete to be the one to trust."), competing.count))
        } else if !docs.isEmpty {
            parts.append(w("system.trust.notSure", "Not sure which document to trust."))
            if let note = result.sourceOfTruthNote?.trimmingCharacters(in: .whitespacesAndNewlines), !note.isEmpty { parts.append(note) }
        }

        let symbol: String
        let tint: Color
        if outdated > 0 || claims > 0 { (symbol, tint) = ("exclamationmark.circle", Color.ds.signalWatch) }
        else if !docs.isEmpty && fresh == docs.count && result.sourceOfTruth != nil { (symbol, tint) = ("checkmark.circle", Color.ds.signalOk) }
        else { (symbol, tint) = ("questionmark.circle", Color.ds.labelSecondary) }
        return SystemTrust(symbol: symbol, tint: tint, sentence: parts.joined(separator: " "), help: help, canReview: outdated > 0)
    }
}

// MARK: - Meta line

/// `7 documents · 45 code files · 1 decision · 10 open questions` (each a link to its part) and `Why Plumb groups these`.
struct SystemMetaLine: View {
    let row: SystemRow
    let result: SystemsGetResult?
    let go: (SystemAnchor) -> Void
    @Binding var showsWhy: Bool

    private struct Item { let title: String; let help: String; let anchor: SystemAnchor? }

    private var items: [Item] {
        var out: [Item] = []
        let docs = result.map { Int64($0.documents.count) } ?? row.documents
        if let docs, docs > 0 { out.append(Item(title: plural(Int(docs), "document", "documents"), help: w("system.meta.documents.help", "Go to the documents."), anchor: .documents)) }
        if row.sourceFiles > 0 {
            out.append(Item(title: plural(Int(row.sourceFiles), "code file", "code files"), help: w("system.meta.code.help", "Go to the code this part covers."), anchor: (result?.code ?? []).isEmpty ? nil : .code))
        }
        let decisions = result?.decisions.count ?? Int(row.decisionCount ?? 0)
        if decisions > 0 { out.append(Item(title: plural(decisions, "decision", "decisions"), help: w("system.meta.decisions.help", "Go to the decisions."), anchor: .decisions)) }
        if let result {
            let questions = result.ideas.filter { $0.status == "open_question" }.count
            if questions > 0 { out.append(Item(title: plural(questions, "open question", "open questions"), help: w("system.meta.questions.help", "Go to the questions still open."), anchor: .questions)) }
        }
        if row.status != "implemented" {
            out.append(Item(title: KnowledgeText.systemStatus(row.status), help: KnowledgeText.systemStatusHelp(row.status), anchor: nil))
        }
        return out
    }

    var body: some View {
        SystemFlow(spacing: DS.Space.s, lineSpacing: DS.Space.xxs) {
            ForEach(Array(items.enumerated()), id: \.offset) { _, item in
                HStack(spacing: DS.Space.s) {
                    if let anchor = item.anchor {
                        Button { go(anchor) } label: { Text(verbatim: item.title).monospacedDigit() }
                            .buttonStyle(.link).help(item.help)
                    } else {
                        Text(verbatim: item.title).monospacedDigit().help(item.help)
                    }
                    Text(verbatim: "\u{00B7}").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
                }
            }
            Button { showsWhy.toggle() } label: { Text(verbatim: w("system.meta.why", "Why Plumb groups these")) }
                .buttonStyle(.link)
                .help(w("system.meta.why.help", "How Plumb decided these folders and documents belong together."))
        }
        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
        .accessibilityElement(children: .contain)
    }
}

/// Lines that wrap like text: each item stays whole.
struct SystemFlow: Layout {
    var spacing: CGFloat = 6
    var lineSpacing: CGFloat = 4

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let maxWidth = proposal.width ?? .infinity
        var x: CGFloat = 0, y: CGFloat = 0, rowHeight: CGFloat = 0, width: CGFloat = 0
        for sub in subviews {
            let size = sub.sizeThatFits(.unspecified)
            if x > 0, x + size.width > maxWidth { y += rowHeight + lineSpacing; x = 0; rowHeight = 0 }
            x += size.width + spacing
            rowHeight = max(rowHeight, size.height)
            width = max(width, x - spacing)
        }
        return CGSize(width: width, height: y + rowHeight)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var x = bounds.minX, y = bounds.minY, rowHeight: CGFloat = 0
        for sub in subviews {
            let size = sub.sizeThatFits(.unspecified)
            if x > bounds.minX, x + size.width > bounds.maxX { y += rowHeight + lineSpacing; x = bounds.minX; rowHeight = 0 }
            sub.place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(size))
            x += size.width + spacing
            rowHeight = max(rowHeight, size.height)
        }
    }
}

// MARK: - The body

struct SystemReadingBody: View {
    let row: SystemRow
    let result: SystemsGetResult
    let open: SystemOpen?
    let openCode: ((String, Int64?) -> Void)?
    let copyCapsule: () -> Void
    let go: (SystemAnchor) -> Void

    @Environment(\.knowledgeNavigation) private var navigation
    @Environment(\.drillPlace) private var drillPlace
    @Environment(\.nestedDecisionModel) private var decisionModel
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback
    @State private var showAllDocs = false
    @State private var showAllQuestions = false
    @State private var aiOpen: Bool?
    @State private var showsCapsule = false

    private var questions: [KnowledgeRef] { result.ideas.filter { $0.status == "open_question" } }
    private var ideas: [KnowledgeRef] { result.ideas.filter { $0.status != "open_question" } }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xxl) {
            verdict
            documents
            stillOpen
            refs(w("system.section.decisions", "Decisions"), .decisions, result.decisions, to: .decisions, word: KnowledgeText.decisionStatus, tint: KnowledgeTint.decision)
            refs(w("system.section.ideas", "Ideas"), .ideas, ideas, to: .ideas, word: KnowledgeText.ideaStatus, tint: KnowledgeTint.idea)
            claims
            nonFacts
            code
            recent
            forAI
            if result.documentsTruncated == true || result.knowledgeTruncated == true {
                Text(ShellText.knowledge("knowledge.systems.more")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
    }

    // MARK: Verdict

    private var verdict: some View {
        let trust = SystemTrust.make(result)
        return VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: trust.symbol).foregroundStyle(trust.tint).accessibilityHidden(true)
                Text(verbatim: trust.sentence).font(Font.ds.body).fixedSize(horizontal: false, vertical: true)
            }
            .help(trust.help)
            .accessibilityElement(children: .combine)
            .accessibilityHint(Text(verbatim: trust.help))
            if trust.canReview {
                Button { go(.documents) } label: { Text(verbatim: w("system.trust.review", "Review")) }
                    .buttonStyle(.link).font(Font.ds.caption)
                    .help(w("system.trust.review.help", "Go to the documents that may be out of date."))
            }
        }
        .padding(.top, DS.Space.xs)
        .overlay(alignment: .top) { Rectangle().fill(Color.ds.separator).frame(width: nil, height: 0.5).offset(y: -DS.Space.l) }
    }

    // MARK: Documents

    private struct Block: Identifiable {
        let id: String
        let header: String?
        let docs: [SystemDocument]
    }

    /// The source of truth and out-of-date documents first, then groups with more than one document, then the rest.
    private var blocks: [Block] {
        let sourceUID = result.sourceOfTruth?.docUID
        let lead = result.documents.filter { $0.docUID == sourceUID || (SystemTrust.isCurrent($0) && SystemTrust.isOutdated($0)) }
            .sorted { rank($0, sourceUID) < rank($1, sourceUID) }
        let leadIDs = Set(lead.map(\.docUID))
        let rest = result.documents.filter { !leadIDs.contains($0.docUID) }
        let byFamily = Dictionary(grouping: rest) { SystemDocumentGroups.family($0.intent) }
        var out: [Block] = []
        if !lead.isEmpty { out.append(Block(id: "lead", header: nil, docs: lead)) }
        var singles: [SystemDocument] = []
        for key in SystemDocumentGroups.order {
            guard let docs = byFamily[key], !docs.isEmpty else { continue }
            if docs.count > 1 {
                out.append(Block(id: key, header: "\(KnowledgeText.intentFamily(key)) \u{00B7} \(docs.count.formatted())", docs: docs))
            } else { singles += docs }
        }
        if !singles.isEmpty { out.append(Block(id: "singles", header: nil, docs: singles)) }
        return out
    }

    private func rank(_ doc: SystemDocument, _ sourceUID: String?) -> Int {
        if doc.docUID == sourceUID { return 0 }
        return doc.freshness == "stale" ? 1 : 2
    }

    private static let firstDocs = 12

    @ViewBuilder private var documents: some View {
        SystemPart(title: w("system.section.documents", "Documents"), count: result.documents.count, anchor: .documents) {
            if result.documents.isEmpty {
                Text(ShellText.knowledge("knowledge.plain.systems.noDocuments")).font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
            } else {
                let shown = visible(blocks)
                LazyVStack(alignment: .leading, spacing: DS.Space.m) {
                    ForEach(shown) { block in
                        VStack(alignment: .leading, spacing: 0) {
                            if let header = block.header {
                                Text(verbatim: header).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).padding(.bottom, DS.Space.xxs)
                            }
                            ForEach(block.docs, id: \.docUID) { doc in
                                SystemDocumentRow(doc: doc, isSource: doc.docUID == result.sourceOfTruth?.docUID, open: open)
                            }
                        }
                    }
                }
                if result.documents.count > Self.firstDocs {
                    Button { showAllDocs.toggle() } label: {
                        Text(verbatim: showAllDocs ? w("system.showFewer", "Show fewer") : String(format: w("system.showAll", "Show all %lld"), result.documents.count))
                    }
                    .buttonStyle(.link).font(Font.ds.caption)
                }
            }
        }
    }

    private func visible(_ all: [Block]) -> [Block] {
        guard !showAllDocs else { return all }
        var left = Self.firstDocs
        var out: [Block] = []
        for block in all where left > 0 {
            out.append(Block(id: block.id, header: block.header, docs: Array(block.docs.prefix(left))))
            left -= block.docs.count
        }
        return out
    }

    // MARK: Still open

    @ViewBuilder private var stillOpen: some View {
        if !questions.isEmpty {
            let shown = showAllQuestions ? questions : Array(questions.prefix(5))
            SystemPart(title: w("system.section.open", "Still open"), count: questions.count, anchor: .questions) {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(shown, id: \.key) { q in
                        SystemQuietRow(title: q.title, secondary: nil, tint: nil, help: w("system.question.help", "A question the documents leave open."), enabled: navigation != nil) {
                            navigation?(.ideas, q.key)
                        }
                    }
                }
                if questions.count > 5 {
                    Button { showAllQuestions.toggle() } label: {
                        Text(verbatim: showAllQuestions ? w("system.showFewer", "Show fewer") : String(format: w("system.showAll", "Show all %lld"), questions.count))
                    }
                    .buttonStyle(.link).font(Font.ds.caption)
                }
            }
        }
    }

    // MARK: Decisions and ideas

    @ViewBuilder private func refs(
        _ title: String, _ anchor: SystemAnchor, _ refs: [KnowledgeRef], to destination: SidebarDestination,
        word: @escaping (String) -> String, tint: @escaping (String) -> Color
    ) -> some View {
        if !refs.isEmpty {
            SystemPart(title: title, count: refs.count, anchor: anchor) {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(refs, id: \.key) { ref in
                        let known = !ref.status.isEmpty && ref.status != "unknown"
                        SystemQuietRow(
                            title: ref.title, secondary: known ? word(ref.status) : w("system.status.none", "No status in the record"),
                            tint: known ? tint(ref.status) : nil,
                            help: destination == .decisions ? w("system.decision.help", "Open this decision.") : w("system.idea.help", "Open this idea."),
                            enabled: navigation != nil
                        ) {
                            // A decision opens one level deeper in the right column (Systems › Engine Trim › the decision).
                            if destination == .decisions, drillPlace?.openDecisionDeeper(ref.key, reading: decisionModel) == true { return }
                            navigation?(destination, ref.key)
                        }
                    }
                }
            }
        }
    }

    // MARK: Claims and non-facts

    @ViewBuilder private var claims: some View {
        if let claims = result.claimsAtRisk, !claims.isEmpty {
            SystemPart(title: w("system.section.claims", "Worth checking"), count: claims.count, anchor: nil) {
                ForEach(Array(claims.prefix(5).enumerated()), id: \.offset) { _, c in
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        Text(verbatim: "\u{201C}\(c.text)\u{201D}").font(Font.ds.body).fixedSize(horizontal: false, vertical: true)
                        HStack(spacing: DS.Space.xs) {
                            Text(verbatim: KnowledgeText.claimState(c.state))
                            if let path = c.path {
                                Text(verbatim: "\u{00B7}")
                                if let open {
                                    Button { open(c.docUID, path, anchor: c.anchor, line: c.line) } label: { Text(verbatim: SystemDocTitle.title(path: path, fallback: path)) }
                                        .buttonStyle(.link).help(path)
                                } else {
                                    Text(verbatim: SystemDocTitle.title(path: path, fallback: path)).help(path)
                                }
                            }
                        }
                        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    @ViewBuilder private var nonFacts: some View {
        if let facts = result.nonFacts, !facts.isEmpty {
            SystemPart(title: w("system.section.nonFacts", "Ruled out"), count: facts.count, anchor: nil) {
                ForEach(Array(facts.enumerated()), id: \.offset) { _, fact in
                    VStack(alignment: .leading, spacing: DS.Space.xxs) {
                        Text(verbatim: fact.statement).font(Font.ds.body).italic().foregroundStyle(Color.ds.labelSecondary)
                        if let correct = fact.correct, !correct.isEmpty {
                            Text(verbatim: correct).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                        }
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    // MARK: Code and recent changes

    private func referred(_ n: Int64) -> String {
        switch n {
        case ..<1: w("system.code.none", "not referred to elsewhere")
        case 1: w("system.code.once", "referred to once")
        default: String(format: w("system.code.times", "referred to %lld times"), n)
        }
    }

    @ViewBuilder private var code: some View {
        if let code = result.code, !code.isEmpty {
            SystemPart(title: w("system.section.code", "Code this covers"), count: nil, anchor: .code) {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(Array(code.enumerated()), id: \.offset) { _, c in
                        SystemQuietRow(
                            title: c.symbol, secondary: "\((c.path as NSString).lastPathComponent) \u{00B7} \(referred(c.inbound))", tint: nil,
                            help: c.path, enabled: openCode != nil
                        ) { openCode?(c.path, c.line) }
                        .contextMenu { Button { copyToPasteboard(c.path) } label: { Text(ShellText.knowledge("knowledge.system.copyPath")) } }
                    }
                }
            }
        }
    }

    private struct Change: Identifiable {
        let id: String
        let docUID: String
        let path: String?
        let times: Int
        let latest: Date
    }

    private var changes: [Change] {
        var order: [String] = []
        var merged: [String: Change] = [:]
        for c in result.recent ?? [] {
            let key = c.path ?? c.docUID
            if let old = merged[key] {
                merged[key] = Change(id: key, docUID: old.docUID, path: old.path, times: old.times + 1, latest: max(old.latest, c.at))
            } else {
                order.append(key)
                merged[key] = Change(id: key, docUID: c.docUID, path: c.path, times: 1, latest: c.at)
            }
        }
        return order.compactMap { merged[$0] }
    }

    @ViewBuilder private var recent: some View {
        let list = Array(changes.prefix(5))
        if !list.isEmpty {
            SystemPart(title: w("system.section.recent", "Changed recently"), count: nil, anchor: .recent) {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(list) { change in
                        let when = change.latest.formatted(.relative(presentation: .named))
                        let how = change.times == 1 ? w("system.recent.once", "changed") : change.times == 2 ? w("system.recent.twice", "changed twice") : String(format: w("system.recent.times", "changed %lld times"), change.times)
                        SystemQuietRow(
                            title: SystemDocTitle.title(path: change.path, fallback: change.docUID), secondary: "\(how) \u{00B7} \(w("system.recent.last", "last")) \(when)", tint: nil,
                            help: change.path ?? "", enabled: open != nil && change.path != nil
                        ) { if let path = change.path { open?(change.docUID, path) } }
                    }
                }
            }
        }
    }

    // MARK: For AI assistants

    @ViewBuilder private var forAI: some View {
        let files = result.instructions ?? []
        if !files.isEmpty || result.capsule != nil {
            let expanded = Binding(get: { aiOpen ?? (profile == .developer) }, set: { aiOpen = $0 })
            DisclosureGroup(isExpanded: expanded) {
                VStack(alignment: .leading, spacing: DS.Space.m) {
                    Text(verbatim: String(format: w("system.ai.intro", "What an AI assistant is told about %@."), row.title))
                        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                    ForEach(files, id: \.docUID) { f in
                        HStack(spacing: DS.Space.s) {
                            if let open {
                                Button { open(f.docUID, f.path) } label: { Text(verbatim: (f.path as NSString).lastPathComponent) }
                                    .buttonStyle(.link).help(f.path)
                            } else { Text(verbatim: (f.path as NSString).lastPathComponent).help(f.path) }
                            Text(verbatim: plural(Int(f.rules), "rule", "rules")).foregroundStyle(Color.ds.labelSecondary)
                            if f.conflicts { Text(verbatim: w("system.ai.conflict", "Some of its rules disagree.")).foregroundStyle(Color.ds.signalWatch) }
                        }
                        .font(Font.ds.body)
                        .accessibilityElement(children: .combine)
                    }
                    if let capsule = result.capsule {
                        HStack(spacing: DS.Space.s) {
                            Text(verbatim: String(format: w("system.ai.brief", "The brief an AI assistant gets is about %@ tokens long (a token is a short piece of a word)."), capsule.tokenEstimate.formatted()))
                                .foregroundStyle(Color.ds.labelSecondary)
                            Button { showsCapsule.toggle() } label: { Text(ShellText.knowledge("knowledge.system.capsule.preview")) }
                                .buttonStyle(.link)
                                .popover(isPresented: $showsCapsule, arrowEdge: .leading) { CapsulePreview(markdown: capsule.markdown, copy: copyCapsule) }
                        }
                        .font(Font.ds.caption)
                    }
                }
                .padding(.top, DS.Space.s)
            } label: {
                Text(verbatim: w("system.section.ai", "For AI assistants")).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                    .accessibilityAddTraits(.isHeader)
            }
        }
    }
}

// MARK: - Parts

/// A section label (small, secondary, a heading for VoiceOver) over what it holds, no box.
struct SystemPart<Content: View>: View {
    let title: String
    let count: Int?
    let anchor: SystemAnchor?
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            HStack(spacing: DS.Space.xs) {
                Text(verbatim: title)
                if let count { Text(count, format: .number).foregroundStyle(Color.ds.labelTertiary).monospacedDigit() }
            }
            .font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
            content()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .id(anchor?.rawValue ?? title)
    }
}

/// A Finder-like row: hover highlight, Return opens. A small dot or tint carries meaning only beside words.
struct SystemQuietRow: View {
    let title: String
    let secondary: String?
    let tint: Color?
    let help: String
    let enabled: Bool
    let action: () -> Void
    @State private var hovering = false

    var body: some View {
        Button(action: action) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                if let tint { Circle().fill(tint).frame(width: 6, height: 6).accessibilityHidden(true) }
                Text(verbatim: title).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary).lineLimit(2).multilineTextAlignment(.leading)
                Spacer(minLength: DS.Space.s)
                if let secondary { Text(verbatim: secondary).font(Font.ds.caption).foregroundStyle(tint ?? Color.ds.labelSecondary).lineLimit(1) }
            }
            .padding(.vertical, DS.Space.xs).padding(.horizontal, DS.Space.s)
            .background(RoundedRectangle(cornerRadius: 6).fill(hovering && enabled ? Color.ds.separator.opacity(0.5) : .clear))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .onHover { hovering = $0 }
        .help(help)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: [title, secondary].compactMap { $0 }.joined(separator: ", ")))
        .accessibilityHint(Text(verbatim: help))
        .accessibilityAddTraits(enabled ? .isButton : [])
    }
}

/// A document: its title, its freshness in words on hover and for VoiceOver, its path as secondary text on hover.
struct SystemDocumentRow: View {
    let doc: SystemDocument
    let isSource: Bool
    let open: SystemOpen?
    @State private var hovering = false

    private var title: String { SystemDocTitle.title(path: doc.path, fallback: doc.docUID) }
    private var freshness: String { doc.freshness.map(KnowledgeText.freshness) ?? "" }
    private var role: String? {
        if isSource { return w("system.doc.source", "Source of truth") }
        if doc.lifecycle == "superseded" { return w("system.doc.replaced", "Replaced") }
        return nil
    }

    var body: some View {
        let enabled = open != nil && doc.path != nil
        Button { if let path = doc.path { open?(doc.docUID, path) } } label: {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                if let band = doc.freshness.flatMap(DSFreshnessBand.init(rawValue:)) {
                    FreshnessDot(band, reason: freshness)
                }
                Text(verbatim: title).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary).lineLimit(1)
                if let role { Text(verbatim: role).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary) }
                Spacer(minLength: DS.Space.s)
                if hovering, let path = doc.path {
                    Text(verbatim: path).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1).truncationMode(.middle)
                }
            }
            .padding(.vertical, DS.Space.xs).padding(.horizontal, DS.Space.s)
            .background(RoundedRectangle(cornerRadius: 6).fill(hovering && enabled ? Color.ds.separator.opacity(0.5) : .clear))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .onHover { hovering = $0 }
        .help([doc.path, freshness.isEmpty ? nil : freshness, doc.reason.map(KnowledgeText.memberReason)].compactMap { $0 }.joined(separator: "\n"))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: [title, role, freshness.isEmpty ? nil : freshness].compactMap { $0 }.joined(separator: ", ")))
        .accessibilityHint(Text(ShellText.knowledge("knowledge.system.openHint")))
        .accessibilityAddTraits(enabled ? .isButton : [])
        .contextMenu {
            if let path = doc.path {
                if let open { Button { open(doc.docUID, path) } label: { Text(ShellText.knowledge("knowledge.system.open")) } }
                Button { copyToPasteboard(path) } label: { Text(ShellText.knowledge("knowledge.system.copyPath")) }
            }
        }
    }
}

/// The documents grouped by what they are (architecture, specifications, plans ...), in a fixed reading order.
enum SystemDocumentGroups {
    static let order = ["architecture", "specification", "guide", "decision", "plan", "investigation", "agent", "other"]

    static func family(_ intent: String?) -> String {
        switch intent {
        case "architecture", "design": "architecture"
        case "specification", "api_reference", "reference": "specification"
        case "guide_setup", "readme", "runbook", "tutorial": "guide"
        case "decision": "decision"
        case "plan", "design_proposal", "proposal", "roadmap": "plan"
        case "investigation", "session_notes", "meeting_notes": "investigation"
        case "agent_instructions": "agent"
        default: "other"
        }
    }
}
