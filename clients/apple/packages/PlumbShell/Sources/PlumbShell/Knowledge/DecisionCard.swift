import PlumbClient
import PlumbDesign
import SwiftUI

/// What one decision's card says, worked out once when the rows arrive so that drawing a row does no work (pp-05). The
/// card follows the shared card anatomy (Systems and Documents): the title is the decision itself, then the status in
/// words with the system and "Decided in March", then one health line with a mark, words and a tooltip.
/// decisions/pp-05-decisions.md records the choices.
struct DecisionCardContent: Hashable, Sendable {
    /// The decision itself, as its record words it ("Poll at 10 Hz, not events").
    let title: String
    /// The fixed symbol of the decision's status, shown beside its status word (never alone).
    let symbol: String
    /// The first sentence of what was decided, when it says more than the title.
    let summary: String?
    let status: String
    let statusTitle: String
    let statusHelp: String
    /// "Engine Trim · Decided in March": absent parts are left out, never replaced by a made-up value.
    let facts: String
    /// The developer register adds where it was found ("Decision record · docs/adr/0007.md:12").
    let source: String?
    let basis: DSBasis
    let health: DecisionHealthLine
    /// The whole card as one sentence, for VoiceOver.
    let spoken: String

    static func make(_ row: DecisionRow, register: WordRegister, now: Date = .now) -> DecisionCardContent {
        let title = DecisionWords.headline(row)
        let statusTitle = DecisionWords.status(row.status, register: register)
        let statusHelp = KnowledgeText.decisionStatusHelp(row.status)
        let health = DecisionHealthLine.make(row)
        var facts: [String] = []
        if let system = DecisionWords.systemTitle(row) { facts.append(system) }
        if let decided = DecisionWords.decidedIn(row.decidedAt, now: now) { facts.append(decided) }
        var source: String?
        if register == .technical {
            let place = KnowledgeText.place(path: row.sourcePath, line: row.sourceLine)
            let kind = KnowledgeText.decisionSource(row.sourceKind)
            source = place.isEmpty ? kind : "\(kind) · \(place)"
        }
        let summary = DecisionWords.summary(row, title: title)
        var spoken = [title, statusTitle]
        spoken += facts
        spoken += [health.text] + (health.detail.map { [$0] } ?? []) + [health.help]
        if let source { spoken.append(source) }
        if row.basis == .hypothesis { spoken.append(KnowledgeText.w("decision.spoken.guessed", "Suggested by on-device AI")) }
        return DecisionCardContent(
            title: title, symbol: DecisionWords.symbol(of: row.status), summary: summary, status: row.status, statusTitle: statusTitle, statusHelp: statusHelp,
            facts: facts.joined(separator: " · "), source: source, basis: DSBasis(row.basis), health: health,
            spoken: spoken.joined(separator: ". "))
    }
}

/// The health line of a decision: whether it still holds, in the words of design/product-pages.md section 5, never
/// claiming more than Plumb checked. Every case has a mark (a different shape each, so colour is never the only
/// signal), words beside it and a tooltip that says what it means and what to do.
struct DecisionHealthLine: Hashable, Sendable {
    enum Tone: Sendable { case ok, watch, quiet }
    enum Kind: Sendable { case replaced, changed, holds, notChecked, notInUse, notConfirmed }

    let kind: Kind
    let text: String
    let symbol: String
    let tone: Tone
    let help: String
    /// A second, quieter phrase after the text: "Watching 3 things" on a decision that still holds (dw-02).
    var detail: String?

    /// What a person reads, from what Plumb knows about the row.
    static func make(_ row: DecisionRow) -> DecisionHealthLine {
        let w = KnowledgeText.w
        if row.status == "superseded" || !(row.supersededBy ?? "").isEmpty {
            let text = row.supersededByTitle.map { String(format: w("decision.health.replacedBy", "Replaced by %@"), $0) }
                ?? w("decision.health.replacedLater", "Replaced by a later decision")
            return DecisionHealthLine(
                kind: .replaced, text: text, symbol: "arrow.triangle.swap", tone: .quiet,
                help: w("decision.health.replaced.help", "A later decision took its place, so this one no longer applies. Open it to see what replaced it and why."))
        }
        if row.basis == .hypothesis {
            return DecisionHealthLine(
                kind: .notConfirmed, text: w("decision.health.notConfirmed", "Not confirmed"), symbol: "questionmark.circle", tone: .quiet,
                help: w("decision.health.notConfirmed.help", "On-device AI thinks this text is a decision. Nobody has confirmed that, so check the source before relying on it."))
        }
        switch row.status {
        case "proposed":
            return notInUse(w("decision.health.proposed", "Not agreed yet"),
                            w("decision.health.proposed.help", "This is a suggestion. It becomes a decision when the people involved agree."))
        case "rejected":
            return notInUse(w("decision.health.rejected", "Not in use"),
                            w("decision.health.rejected.help", "This was considered and turned down, so the project does not follow it."))
        case "deferred":
            return notInUse(w("decision.health.deferred", "Not in use yet"),
                            w("decision.health.deferred.help", "This was put off for later, so the project does not follow it yet."))
        case "reverted":
            return notInUse(w("decision.health.reverted", "Undone"),
                            w("decision.health.reverted.help", "This was made and then undone. The project does not follow it any more."))
        case "accepted": break
        default:
            return DecisionHealthLine(
                kind: .notChecked, text: w("decision.health.notChecked", "Not checked yet"), symbol: "circle.dashed", tone: .quiet,
                help: w("decision.health.unknown.help", "The source does not say whether this was agreed, so Plumb cannot tell whether it still holds."))
        }
        if (row.tripwireHits ?? 0) > 0 || (row.assumptionsChanged ?? 0) > 0 {
            return DecisionHealthLine(
                kind: .changed, text: w("decision.health.changed", "Something it depends on changed"), symbol: "exclamationmark.circle", tone: .watch,
                help: w("decision.health.changed.help", "Something this decision relies on has changed: a tripwire matched, or an assumption may no longer be true. Open the decision to see which, and where."))
        }
        if (row.tripwiresSet ?? 0) > 0 || (row.assumptionsHeld ?? 0) > 0 {
            return DecisionHealthLine(
                kind: .holds, text: w("decision.health.holds", "Still holds"), symbol: "checkmark.circle", tone: .ok,
                help: w("decision.health.holds.help", "Plumb checked what this decision rests on and found no change. It checks the project's documents, its code (which packages and files it uses) and the assumptions written down for it."),
                detail: watchingWords(row.tripwiresSet ?? 0))
        }
        return DecisionHealthLine(
            kind: .notChecked, text: w("decision.health.notChecked", "Not checked yet"), symbol: "circle.dashed", tone: .quiet,
            help: w("decision.health.unwatched.help", "Plumb has nothing to check this decision against yet (no assumption it can test and no tripwire), so it cannot say whether it still holds."))
    }

    /// "Watching 3 things": how many watches are on, said only when there are some (a plural of the Knowledge catalog).
    private static func watchingWords(_ count: Int64) -> String? {
        guard count > 0 else { return nil }
        return String(localized: ShellText.knowledge("decision.health.watching \(count)"))
    }

    private static func notInUse(_ text: String, _ help: String) -> DecisionHealthLine {
        DecisionHealthLine(kind: .notInUse, text: text, symbol: "minus.circle", tone: .quiet, help: help)
    }

    /// The short word the narrow column shows beside the name ("Still holds", "Something changed", "Replaced"). The card and
    /// the page keep the longer line; both say the same thing, and the tooltip says what it means.
    var rowWord: String {
        let w = KnowledgeText.w
        switch kind {
        case .replaced: return w("decision.row.replaced", "Replaced")
        case .changed: return w("decision.row.changed", "Something changed")
        case .holds, .notChecked, .notInUse, .notConfirmed: return text
        }
    }

    var color: Color {
        switch tone {
        case .ok: Color.ds.signalOk
        case .watch: Color.ds.signalWatch
        case .quiet: Color.ds.labelSecondary
        }
    }
}

/// The words of the Decisions page that more than one view needs.
enum DecisionWords {
    /// The decision itself: the record's title, else the first sentence of what was decided.
    static func headline(_ row: DecisionRow) -> String {
        let title = row.title.trimmingCharacters(in: .whitespacesAndNewlines)
        if !title.isEmpty { return title }
        return firstSentence(row.decision ?? row.question ?? "") ?? row.key
    }

    /// The status in words. The developer register keeps the record's word ("Proposed"); the plain one says what it means.
    static func status(_ raw: String, register: WordRegister) -> String {
        if raw == "proposed", register == .plain { return KnowledgeText.w("lens.decisions.underDiscussion", "Under discussion") }
        return KnowledgeText.decisionStatus(raw)
    }

    /// A symbol for each status, a different shape each. Fixed, never chosen (design/ideas.drill-in-navigation.md section 7).
    static func symbol(of status: String) -> String {
        switch status {
        case "accepted": "checkmark.seal"
        case "proposed": "bubble.left.and.bubble.right"
        case "deferred": "clock"
        case "rejected": "xmark.octagon"
        case "superseded": "arrow.triangle.swap"
        case "reverted": "arrow.uturn.backward"
        default: "signpost.right"
        }
    }

    static func systemTitle(_ row: DecisionRow) -> String? {
        let title = row.subsystemTitle ?? row.subsystem
        return (title?.isEmpty ?? true) ? nil : title
    }

    /// "Decided in March" (this year) or "Decided in March 2025". Nil when the source gives no date: the page says so, a
    /// card leaves it out.
    static func decidedIn(_ date: Date?, now: Date = .now) -> String? {
        guard let date else { return nil }
        let calendar = Calendar.current
        let sameYear = calendar.component(.year, from: date) == calendar.component(.year, from: now)
        let when = date.formatted(sameYear ? .dateTime.month(.wide) : .dateTime.month(.wide).year())
        return String(format: KnowledgeText.w("decision.decidedIn", "Decided in %@"), when)
    }

    /// The first sentence of what was decided, when it adds to the title.
    static func summary(_ row: DecisionRow, title: String) -> String? {
        guard let text = row.decision, let sentence = firstSentence(text), sentence.caseInsensitiveCompare(title) != .orderedSame,
              !title.localizedCaseInsensitiveContains(sentence), !sentence.localizedCaseInsensitiveContains(title) else { return nil }
        return sentence
    }

    /// The first sentence of `text`, at most 160 characters.
    static func firstSentence(_ text: String) -> String? {
        let paragraph = text.split(whereSeparator: \.isNewline).first.map(String.init)?.trimmingCharacters(in: .whitespaces) ?? ""
        guard !paragraph.isEmpty else { return nil }
        var sentence = paragraph
        if let end = paragraph.range(of: ". ") { sentence = String(paragraph[..<end.lowerBound]) + "." }
        if sentence.count > 160 { sentence = String(sentence.prefix(157)).trimmingCharacters(in: .whitespaces) + "…" }
        return sentence
    }
}

/// One decision in the list: the shared card anatomy as a row, so selection, arrow keys, the context menu and
/// type-to-find stay the list's own. All its text is in `card`.
struct DecisionRowCard: View {
    let card: DecisionCardContent
    let register: WordRegister

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: card.title)
                .font(Font.ds.cardTitleSerif).foregroundStyle(Color.ds.labelPrimary)
                .lineLimit(2).fixedSize(horizontal: false, vertical: true)
            if let summary = card.summary {
                Text(verbatim: summary)
                    .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: DS.Space.s) {
                KnowledgeStatusPill(title: card.statusTitle, help: card.statusHelp, tint: KnowledgeTint.decision(card.status))
                DSBasisMark(card.basis, showsLabel: register == .technical)
                if !card.facts.isEmpty {
                    Text(verbatim: card.facts).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
                }
            }
            DecisionHealthLabel(line: card.health)
            if let source = card.source {
                Text(verbatim: source).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1)
            }
        }
        .padding(.vertical, DS.Space.xs)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: card.spoken))
    }
}

/// The health line: a mark, the words beside it, and a tooltip (the same words are the VoiceOver label).
struct DecisionHealthLabel: View {
    let line: DecisionHealthLine
    var font: Font = Font.ds.caption

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
            Image(systemName: line.symbol).foregroundStyle(line.color).accessibilityHidden(true)
            Text(verbatim: line.text).foregroundStyle(Color.ds.labelPrimary).lineLimit(2)
            if let detail = line.detail {
                Text(verbatim: "·").foregroundStyle(Color.ds.labelTertiary).accessibilityHidden(true)
                Text(verbatim: detail).foregroundStyle(Color.ds.labelSecondary).lineLimit(1)
            }
        }
        .font(font)
        .help(line.help)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: [line.text, line.detail].compactMap { $0 }.joined(separator: ". ")))
        .accessibilityHint(Text(verbatim: line.help))
    }
}

/// What the narrow column needs of one decision: the status symbol, the decision as its name, and how it stands in a
/// short word ("Still holds", "Something changed", "Replaced") with the tooltip of the card's own health line. Built once
/// from the card's content when the list changes, so scrolling and switching do no work.
struct DecisionRowContent: DrillRowContent, Hashable {
    let key: String
    let symbol: String
    let title: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
    var id: String { key }

    /// `behind`: how many replaced decisions are stacked behind this one in the column (stk-02). The row then says so
    /// beside its health word ("Still holds · 2 replaced"), and its tooltip says why the others are not listed.
    init(key: String, card: DecisionCardContent, behind: Int = 0) {
        self.key = key
        symbol = card.symbol
        title = card.title
        healthText = behind > 0 ? "\(card.health.rowWord) · \(DecisionStackWords.row(behind))" : card.health.rowWord
        healthHelp = behind > 0 ? "\(card.health.help) \(DecisionStackWords.rowHelp)" : card.health.help
        tone = switch card.health.tone {
        case .ok: .good
        case .watch: .watch
        case .quiet: .quiet
        }
    }
}
