import PlumbClient
import PlumbDesign
import SwiftUI

/// What one idea's card says, worked out once when the rows arrive so that drawing a row does no work (pp-06). The card
/// follows the same anatomy as the Decisions card (DecisionCard.swift): the idea itself as the title, one line of the
/// reasoning, then "Revisit when ..." given weight, because that is the reason to keep an idea, then the status in
/// words with the system. A part the record does not have is left out, never filled in.
/// decisions/pp-06-ideas.md records the choices.
struct IdeaCardContent: Hashable, Sendable {
    /// The idea itself, as its source words it.
    let title: String
    /// One line of why it is interesting, or why it was not taken, when the record has either.
    let reasoning: String?
    /// "Revisit when the API stabilises"; absent when the source gives no condition.
    let revisit: IdeaRevisit?
    let status: String
    let statusTitle: String
    let statusHelp: String
    /// The system the idea belongs to; absent when it has none.
    let system: String?
    /// The developer register adds where it was found ("TODO comment in code · src/ble.go:88").
    let source: String?
    let basis: DSBasis
    /// "Written down in March"; absent when the idea has no date.
    var dated: String?
    var datedHelp = ""
    /// The whole card as one sentence, for VoiceOver.
    let spoken: String
    /// The status as a fixed symbol (never a chosen icon), shown beside the idea's name on the card and in the narrow
    /// column, always with the status word next to it.
    var symbol = "lightbulb"
    var tone = DrillTone.quiet

    static func make(_ row: IdeaRow, register: WordRegister) -> IdeaCardContent {
        let title = IdeaWords.headline(row)
        let statusTitle = IdeaWords.status(row.status, register: register)
        let revisit = IdeaRevisit.make(row.revisitWhen)
        let reasoning = IdeaWords.reasoningLine(row, title: title)
        let system = IdeaWords.systemTitle(row)
        var source: String?
        if register == .technical {
            let place = KnowledgeText.place(path: row.sourcePath, line: row.sourceLine)
            let kind = KnowledgeText.ideaSource(row.extractor)
            source = place.isEmpty ? kind : "\(kind) · \(place)"
        }
        var spoken = [title, statusTitle]
        if let reasoning { spoken.append(reasoning) }
        if let revisit { spoken += [revisit.sentence, revisit.help] }
        if let system { spoken.append(system) }
        let dated = IdeaWords.dated(row)
        if let dated { spoken.append(dated) }
        if let source { spoken.append(source) }
        if row.basis == .hypothesis { spoken.append(KnowledgeText.w("idea.spoken.guessed", "Suggested by on-device AI")) }
        var card = IdeaCardContent(
            title: title, reasoning: reasoning, revisit: revisit, status: row.status, statusTitle: statusTitle,
            statusHelp: KnowledgeText.ideaStatusHelp(row.status), system: system, source: source, basis: DSBasis(row.basis),
            dated: dated, datedHelp: IdeaWords.datedHelp(row), spoken: spoken.joined(separator: ". "))
        card.symbol = IdeaStatusLook.symbol(row.status)
        card.tone = IdeaStatusLook.tone(row.status)
        return card
    }
}

/// How a status looks in the narrow column: a fixed symbol per status and a tone (settled calm, still open amber, set
/// aside quiet). The word always sits beside it, and the glyph's shape differs by tone, so colour is never alone.
enum IdeaStatusLook {
    static func symbol(_ status: String) -> String {
        switch status {
        case "proposed": "lightbulb"
        case "exploring": "magnifyingglass"
        case "open_question": "questionmark.circle"
        case "deferred": "clock"
        case "rejected": "xmark.circle"
        case "abandoned": "minus.circle"
        case "implemented": "checkmark.circle"
        default: "lightbulb"
        }
    }

    static func tone(_ status: String) -> DrillTone {
        switch status {
        case "implemented": .good
        case "proposed", "exploring", "deferred", "open_question": .watch
        default: .quiet
        }
    }
}

/// One idea as a row of the narrow column: its symbol, its name and its status word, built once from the card's content
/// when the list changes. "Revisit when" stays on the card, not the row (design/ideas.drill-in-navigation.md section 6).
struct IdeaDrillRow: DrillRowContent {
    let key: String
    let symbol: String
    let title: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
    var id: String { key }

    init(key: String, card: IdeaCardContent) {
        self.key = key
        symbol = card.symbol
        title = card.title
        healthText = card.statusTitle
        healthHelp = card.statusHelp
        tone = card.tone
    }
}

/// "Revisit when ...": the condition for looking at an idea again, in the source's words. Plumb shows it but does not
/// watch for it yet, and the tooltip says so.
struct IdeaRevisit: Hashable, Sendable {
    let label: String
    /// The condition, cut to one line for a card.
    let short: String
    /// The whole condition, for the page.
    let full: String
    let help: String

    var sentence: String { "\(label) \(short)" }

    static func make(_ raw: String?) -> IdeaRevisit? {
        var text = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        // The source sometimes keeps the verb ("Revisit when ..."); the label already says it.
        for prefix in ["revisit when ", "revisit if ", "revisit once ", "when "] where text.lowercased().hasPrefix(prefix) {
            text = String(text.dropFirst(prefix.count))
            break
        }
        text = text.trimmingCharacters(in: CharacterSet(charactersIn: " .\u{201C}\u{201D}\""))
        guard !text.isEmpty else { return nil }
        let short = DecisionWords.firstSentence(text)?.trimmingCharacters(in: CharacterSet(charactersIn: ".")) ?? text
        return IdeaRevisit(
            label: KnowledgeText.w("idea.revisit.label", "Revisit when"), short: short, full: text,
            help: KnowledgeText.w("idea.revisit.help", "This is when the note says to look at the idea again. Plumb shows it but does not watch for it yet, so check it yourself."))
    }
}

/// The words of the Ideas page that more than one view needs.
enum IdeaWords {
    /// The idea itself: its title, else the first sentence of what it is.
    static func headline(_ row: IdeaRow) -> String {
        let title = row.title.trimmingCharacters(in: .whitespacesAndNewlines)
        if !title.isEmpty { return title }
        return DecisionWords.firstSentence(row.summary ?? "") ?? row.key
    }

    /// The status in words. The developer register keeps the record's word; the plain one says what it means.
    static func status(_ raw: String, register: WordRegister) -> String {
        guard register == .plain else { return KnowledgeText.ideaStatus(raw) }
        switch raw {
        case "proposed": return KnowledgeText.w("idea.status.plain.proposed", "Suggested")
        case "implemented": return KnowledgeText.w("idea.status.plain.implemented", "Done")
        case "abandoned": return KnowledgeText.w("idea.status.plain.abandoned", "Left alone")
        default: return KnowledgeText.ideaStatus(raw)
        }
    }

    static func systemTitle(_ row: IdeaRow) -> String? {
        let title = row.subsystemTitle ?? row.subsystem
        return (title?.isEmpty ?? true) ? nil : title
    }

    /// True for an idea that was turned down or put off, where "why not" is the reason that matters most.
    static func isSetAside(_ status: String) -> Bool { ["deferred", "rejected", "abandoned"].contains(status) }

    /// "Why not now" for a deferred idea, "Why not" for one that was turned down or left alone.
    static func whyNotTitle(_ status: String) -> String {
        status == "deferred" || !isSetAside(status)
            ? KnowledgeText.w("idea.section.whyNotNow", "Why not now") : KnowledgeText.w("idea.section.whyNot", "Why not")
    }

    /// "Why it waits" for a deferred idea, "Why it was dropped" for one that was turned down or left alone.
    static func whyWaitsTitle(_ status: String) -> String {
        isSetAside(status) && status != "deferred"
            ? KnowledgeText.w("idea.section.whyDropped", "Why it was dropped") : KnowledgeText.w("idea.section.whyWaits", "Why it waits")
    }

    /// One line of reasoning for the card. A set-aside idea leads with why it was not taken; any other leads with why it
    /// is interesting. Falls back to the summary. Never repeats the title.
    static func reasoningLine(_ row: IdeaRow, title: String) -> String? {
        let why = clean(row.whyNot, title: title)
        let reason = clean(row.reasoning, title: title)
        let summary = clean(row.summary, title: title)
        if isSetAside(row.status), let why {
            let prefix = row.status == "deferred" ? KnowledgeText.w("idea.card.whyNotNow", "Not now: %@") : KnowledgeText.w("idea.card.whyNot", "Not taken: %@")
            return String(format: prefix, why)
        }
        return reason ?? summary ?? why.map { String(format: KnowledgeText.w("idea.card.whyNot", "Not taken: %@"), $0) }
    }

    private static func clean(_ text: String?, title: String) -> String? {
        guard let text, let sentence = DecisionWords.firstSentence(text) else { return nil }
        let plain = sentence.trimmingCharacters(in: CharacterSet(charactersIn: "\u{201C}\u{201D}\""))
        guard !plain.isEmpty, plain.caseInsensitiveCompare(title) != .orderedSame,
              !title.localizedCaseInsensitiveContains(plain) else { return nil }
        return plain
    }
}

/// One idea as a card in the overview: the status (symbol and word), the idea itself, one line of why, "Revisit when ...",
/// then the system and when it was written down. When the card is opened it becomes the idea's page: its surface,
/// symbol and title are what the drill-in flight starts from (`.drillSource` marks). All its text is in `card`, so
/// drawing does no work. Every mark has words beside it, a tooltip and the same words for VoiceOver.
struct IdeaCard: View {
    let key: String
    let card: IdeaCardContent
    let register: WordRegister
    var isSelected = false

    @State private var hovering = false
    @Environment(\.motionPolicy) private var motionPolicy

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous) }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                Image(systemName: card.symbol)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .frame(width: DrillMetrics.iconSize)
                    .accessibilityHidden(true)
                    .drillSourceIcon(key)
                KnowledgeStatusPill(title: card.statusTitle, help: card.statusHelp, tint: KnowledgeTint.idea(card.status))
                DSBasisMark(card.basis, showsLabel: register == .technical)
                Spacer(minLength: 0)
            }
            Text(verbatim: card.title)
                .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary)
                .lineLimit(3).fixedSize(horizontal: false, vertical: true)
                .drillSourceTitle(key)
            if let reasoning = card.reasoning {
                Text(verbatim: reasoning)
                    .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true)
            }
            if let revisit = card.revisit { IdeaRevisitLine(revisit: revisit) }
            Spacer(minLength: 0)
            if card.system != nil || card.dated != nil {
                HStack(spacing: DS.Space.s) {
                    if let system = card.system {
                        Text(verbatim: system).lineLimit(1)
                    }
                    if let dated = card.dated {
                        Text(verbatim: dated).lineLimit(1).help(Text(verbatim: card.datedHelp))
                    }
                    Spacer(minLength: 0)
                }
                .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
            if let source = card.source {
                Text(verbatim: source).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1)
            }
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, minHeight: DS.Metric.cardMinHeight, alignment: .topLeading)
        .fixedSize(horizontal: false, vertical: true)
        .background(Color.ds.bgRaised)
        .clipShape(shape)
        .dsElevation(hovering ? .e1 : .e0, in: shape)
        .overlay {
            if isSelected { shape.strokeBorder(Color.accentColor, lineWidth: 2).allowsHitTesting(false) }
        }
        .drillSource(key)
        .contentShape(shape)
        .onHover { hovering = $0 }
        .animation(motionPolicy.reduces ? nil : .easeOut(duration: 0.12), value: hovering)
        .dsFocusRing(cornerRadius: DS.Radius.l)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: card.spoken))
        .accessibilityHint(Text(verbatim: IdeasText.string("ideas.card.hint", "Opens this idea's page.")))
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("ideas.card")
    }
}

/// The "Revisit when ..." line: a mark, the label in bold and the condition beside it. The tooltip says what it is and
/// that Plumb does not watch for it yet; the same words are the VoiceOver hint.
struct IdeaRevisitLine: View {
    let revisit: IdeaRevisit
    var full = false
    var font: Font = Font.ds.callout

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
            Image(systemName: "clock.arrow.circlepath").foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            Text("\(Text(verbatim: revisit.label).fontWeight(.semibold)) \(Text(verbatim: full ? revisit.full : revisit.short))")
                .foregroundStyle(Color.ds.labelPrimary)
                .lineLimit(full ? nil : 2).fixedSize(horizontal: false, vertical: true)
        }
        .font(font)
        .help(revisit.help)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: revisit.sentence))
        .accessibilityHint(Text(verbatim: revisit.help))
    }
}
