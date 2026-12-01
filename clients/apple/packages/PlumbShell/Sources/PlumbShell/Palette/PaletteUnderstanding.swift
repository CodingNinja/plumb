import Foundation
import PlumbClient

// What the palette does with `knowledge.understand` (decisions/pp-09-readback.md): the filters that sit in the field,
// the one line that says how the question was read, and the answer row. All words are `Palette.xcstrings` entries.

/// One word of the question that the palette read as a filter and shows as a capsule in the field. It keeps the words
/// the person typed, so removing it gives them back as plain text.
public struct PaletteToken: Identifiable, Hashable, Sendable {
    public var kind: KnowledgeUnderstandTokenKind
    public var value: String
    /// The words as the daemon labelled them (a system's title).
    public var label: String
    /// The words as typed (without the small words next to them).
    public var words: String

    public var id: String { "\(kind.rawValue):\(value)" }

    init(_ token: KnowledgeUnderstandToken) {
        kind = token.kind
        value = token.value
        label = token.label
        words = token.words
    }

    /// The words on the capsule.
    public var title: String {
        switch kind {
        case .kind: PaletteWords.kindName(value) ?? label
        case .state: PaletteWords.stateName(value) ?? label
        case .question: String(localized: ShellText.palette("palette.token.question.why"))
        default: label
        }
    }

    /// The tooltip: what the capsule does, and how to take it off.
    public var help: String {
        switch kind {
        case .kind: String(localized: ShellText.palette("palette.token.help.kind \(title.lowercased())"))
        case .system: String(localized: ShellText.palette("palette.token.help.system \(title)"))
        case .state: String(localized: ShellText.palette("palette.token.help.state \(title.lowercased())"))
        default: String(localized: ShellText.palette("palette.token.help.question"))
        }
    }

    /// What VoiceOver says: "Ideas, filter".
    public var spoken: String { String(localized: ShellText.palette("palette.token.a11y.label \(title)")) }

    /// Words that must stay plain text once the token is removed (so they are not read again).
    var plainWords: [String] {
        let whole = words.lowercased()
        return [whole] + whole.split(whereSeparator: { !$0.isLetter && !$0.isNumber }).map(String.init)
    }
}

/// The filled-in answer row of a decision or idea: only fields the repository stores.
public struct PaletteAnswer: Codable, Hashable, Sendable {
    /// The one-line statement; nil when it only repeats the title.
    public var statement: String?
    /// The status in words, with whether a decision still stands: "Accepted · still in force".
    public var status: String
    /// The quoted reason, or "No reason is written down for this."; nil when there is nothing to say.
    public var reason: String?
    /// Where it was written down and when: "decisions/m0-storage.md · 12 Nov 2026".
    public var source: String?

    /// The whole answer in one spoken sentence run.
    var spoken: String { [statement, status, reason, source].compactMap { $0 }.joined(separator: ". ") }
}

enum PaletteWords {
    static func kindName(_ value: String) -> String? {
        switch value {
        case "ideas": PageNames.current(.ideas)
        case "decisions": PageNames.current(.decisions)
        case "findings": PageNames.current(.findings(nil))
        case "docs": String(localized: ShellText.palette("palette.token.kind.docs"))
        default: nil
        }
    }

    static func stateName(_ value: String) -> String? {
        switch value {
        case "open": String(localized: ShellText.palette("palette.token.state.open"))
        case "parked": String(localized: ShellText.palette("palette.token.state.parked"))
        case "accepted": String(localized: ShellText.palette("palette.token.state.accepted"))
        case "rejected": String(localized: ShellText.palette("palette.token.state.rejected"))
        case "dropped": String(localized: ShellText.palette("palette.token.state.dropped"))
        case "implemented": String(localized: ShellText.palette("palette.token.state.implemented"))
        case "superseded": String(localized: ShellText.palette("palette.token.state.superseded"))
        case "reverted": String(localized: ShellText.palette("palette.token.state.reverted"))
        case "stale": String(localized: ShellText.palette("palette.token.state.stale"))
        default: nil
        }
    }

    /// "3 open", "1 parked": the count of one state.
    static func count(_ n: Int, state: String) -> String {
        switch state {
        case "open": String(localized: ShellText.palette("palette.count.open \(n)"))
        case "parked": String(localized: ShellText.palette("palette.count.parked \(n)"))
        case "accepted": String(localized: ShellText.palette("palette.count.accepted \(n)"))
        case "rejected": String(localized: ShellText.palette("palette.count.rejected \(n)"))
        case "dropped": String(localized: ShellText.palette("palette.count.dropped \(n)"))
        case "implemented": String(localized: ShellText.palette("palette.count.implemented \(n)"))
        case "superseded": String(localized: ShellText.palette("palette.count.superseded \(n)"))
        case "reverted": String(localized: ShellText.palette("palette.count.reverted \(n)"))
        case "stale": String(localized: ShellText.palette("palette.count.stale \(n)"))
        default: "\(n)"
        }
    }

    static func list(_ items: [String]) -> String {
        ListFormatter.localizedString(byJoining: items)
    }
}

/// The line under the field that says how the question was read ("Ideas · in Helm · 2 open, 1 parked").
enum PaletteReadBack {
    /// The pieces of the line, in order; empty when the question was not understood.
    static func parts(_ u: KnowledgeUnderstandResult) -> [String] {
        guard u.understood else { return [] }
        let kinds = u.tokens.filter { $0.kind == .kind }.map(\.value)
        let states = u.tokens.filter { $0.kind == .state }.map(\.value)
        let systems = u.tokens.filter { $0.kind == .system }.map(\.label)
        let isWhy = u.operator == .why
        let stored = isWhy || kinds.isEmpty ? isWhy : kinds.contains { $0 == "ideas" || $0 == "decisions" }
        var out: [String] = []
        if isWhy {
            out.append(String(localized: ShellText.palette("palette.readback.why \(u.leftover)")))
        } else {
            let names = (kinds.isEmpty ? ["docs"] : kinds).compactMap(PaletteWords.kindName)
            out.append(PaletteWords.list(names))
            if !states.isEmpty { out.append(PaletteWords.list(states.compactMap(PaletteWords.stateName).map { $0.lowercased() })) }
        }
        if !systems.isEmpty { out.append(String(localized: ShellText.palette("palette.readback.in \(PaletteWords.list(systems))"))) }
        if u.operator == .find, !u.leftover.isEmpty { out.append(String(localized: ShellText.palette("palette.readback.about \(u.leftover)"))) }
        if !isWhy { out.append(count(u, states: states, stored: stored, kinds: kinds)) }
        if u.partial, stored { out.append(String(localized: ShellText.palette("palette.readback.partial"))) }
        return out
    }

    private static func count(_ u: KnowledgeUnderstandResult, states: [String], stored: Bool, kinds: [String]) -> String {
        let matched = Int(u.matched)
        if !stored {
            if u.partial { return String(localized: ShellText.palette("palette.readback.notCounted")) }
            if kinds.first == "findings" { return String(localized: PageNames.currentRegister == .plain ? ShellText.palette("palette.plain.readback.findings \(matched)") : ShellText.palette("palette.readback.findings \(matched)")) }
            if states.contains("stale") { return String(localized: ShellText.palette("palette.readback.stale \(matched) \(Int(u.of))")) }
            return String(localized: ShellText.palette("palette.readback.docs \(matched)"))
        }
        if !u.breakdown.isEmpty {
            return u.breakdown.map { PaletteWords.count(Int($0.count), state: $0.state) }.joined(separator: ", ")
        }
        if matched == 0 { return String(localized: ShellText.palette("palette.readback.none")) }
        if u.operator == .list, states.count == 1 { return PaletteWords.count(matched, state: states[0]) }
        return String(localized: ShellText.palette("palette.readback.matches \(matched)"))
    }

    /// The line, nil when the question was not understood.
    static func line(_ u: KnowledgeUnderstandResult) -> String? {
        let parts = parts(u)
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// What VoiceOver reads.
    static func spoken(_ u: KnowledgeUnderstandResult) -> String? {
        let parts = parts(u)
        return parts.isEmpty ? nil : String(localized: ShellText.palette("palette.a11y.understood \(parts.joined(separator: ", "))"))
    }
}

/// The rows an understood question gives, as palette items.
struct PaletteUnderstood {
    var answer: PaletteItem?
    var rows: [PaletteItem]
    /// The subject of a "why" question the repository has no recorded reason for.
    var gap: String?

    init(_ u: KnowledgeUnderstandResult) {
        let hasSystem = u.tokens.contains { $0.kind == .system }
        var items = u.rows.map { Self.item($0, showSystem: !hasSystem) }
        if items.isEmpty {
            // Documents and findings are counted, not listed: the systems asked about open their page.
            items = u.tokens.filter { $0.kind == .system }.map {
                PaletteItem(
                    id: "system:\($0.value)", kind: .system, title: $0.label, matched: [], target: .system(key: $0.value),
                    pick: PalettePick(id: $0.value, kind: KnowledgeResultKind.system.rawValue)
                )
            }
        }
        rows = items
        if let a = u.answer, var first = items.first(where: { $0.id == Self.id(a.kind, a.id) }) {
            first.answer = Self.answer(a, why: u.operator == .why)
            answer = first
        }
        gap = u.operator == .why && u.answer == nil ? u.noReasonFor : nil
    }

    private static func id(_ kind: KnowledgeResultKind, _ key: String) -> String {
        "\(kind == .decision ? "decision" : kind == .idea ? "idea" : "system"):\(key)"
    }

    private static func item(_ row: KnowledgeUnderstandRow, showSystem: Bool) -> PaletteItem {
        let kind: PaletteKind
        let target: PaletteTarget
        var detail: [String] = []
        switch row.kind {
        case .decision:
            (kind, target) = (.decision, .decision(key: row.id))
            if let s = row.status { detail.append(KnowledgeText.decisionStatus(s)) }
        case .idea:
            (kind, target) = (.idea, .idea(key: row.id))
            if let s = row.status { detail.append(KnowledgeText.ideaStatus(s)) }
        default:
            (kind, target) = (.system, .system(key: row.id))
        }
        if showSystem, let system = row.system, !system.isEmpty { detail.append(system) }
        return PaletteItem(
            id: id(row.kind, row.id), kind: kind, title: row.title, detail: detail.isEmpty ? nil : detail.joined(separator: " · "),
            matched: [], target: target, pick: PalettePick(id: row.id, kind: row.kind.rawValue)
        )
    }

    /// The answer's words: what it says, where it stands, and why (for a decision, the recorded reason).
    static func answer(_ a: KnowledgeUnderstandAnswer, why: Bool) -> PaletteAnswer {
        let isDecision = a.kind == .decision
        var status = isDecision ? KnowledgeText.decisionStatus(a.status) : KnowledgeText.ideaStatus(a.status)
        if isDecision, let holds = a.holds {
            switch holds {
            case .inForce: status += " · " + String(localized: ShellText.palette("palette.answer.holds.inForce"))
            case .replaced:
                status += " · " + (a.replacedByTitle.map { String(localized: ShellText.palette("palette.answer.holds.replacedBy \($0)")) }
                    ?? String(localized: ShellText.palette("palette.answer.holds.replaced")))
            case .assumptionChanged: status += " · " + String(localized: ShellText.palette("palette.answer.holds.assumptionChanged"))
            default: break
            }
        }
        var reason: String?
        if let r = a.rationale, !r.isEmpty {
            reason = isDecision ? String(localized: ShellText.palette("palette.answer.reason \(r)")) : String(localized: ShellText.palette("palette.answer.whyNot \(r)"))
        } else if let revisit = a.revisitWhen, !revisit.isEmpty {
            reason = String(localized: ShellText.palette("palette.answer.revisit \(revisit)"))
        } else if isDecision, why {
            reason = String(localized: ShellText.palette("palette.answer.noReason"))
        }
        var source: [String] = []
        if let p = a.sourcePath, !p.isEmpty { source.append(p) }
        if let d = a.decidedAt { source.append(d.formatted(date: .abbreviated, time: .omitted)) }
        return PaletteAnswer(
            statement: a.statement == a.title || a.statement.isEmpty ? nil : a.statement, status: status, reason: reason,
            source: source.isEmpty ? nil : source.joined(separator: " · ")
        )
    }
}
