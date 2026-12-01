import Foundation
import PlumbDesign
import PlumbClient

/// Everything one system card says, as plain values, worked out once when the list changes (never in `body`, so
/// scrolling stays smooth). `SystemCard` draws it, so the folder Overview and the file page can show the same card from
/// their own values. `init(entry:)` builds it from the facts `systems.list` already sends.
struct SystemCardContent: Identifiable, Hashable, Sendable {
    typealias Tone = SystemHealthLine.Tone

    let id: Int
    let key: String
    let title: String
    /// One plain line on what the system is, from the list's facts.
    let summary: String
    let healthText: String
    let healthHelp: String
    let healthSymbol: String
    let tone: Tone
    /// The shared health phrase when the line is one (drawn with `HealthLabel`: same words, symbol and tooltip as every
    /// other page); nil for the lines that are not health claims (removed, planned, few documents).
    let phrase: HealthPhrase?
    let documentsText: String
    /// Nil when the daemon has not counted decisions for this system yet (systems.list decision_count).
    let decisionsText: String?
    /// The folders it covers, for the tooltip of the card.
    let foldersHelp: String
    /// The whole card in the words VoiceOver reads (the same words as the card shows).
    let spoken: String

    init(
        id: Int, key: String, title: String, summary: String, health: SystemHealthLine, documentsText: String, decisionsText: String? = nil,
        foldersHelp: String = ""
    ) {
        self.id = id
        self.key = key
        self.title = title
        self.summary = summary
        healthText = health.text
        healthHelp = health.help
        healthSymbol = health.symbol
        tone = health.tone
        phrase = health.phrase
        self.documentsText = documentsText
        self.decisionsText = decisionsText
        self.foldersHelp = foldersHelp
        spoken = [title, summary, health.text, documentsText, decisionsText]
            .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ". ")
    }

    init(entry: ListEntry<SystemRow>, decisions: Int64? = nil) {
        let row = entry.row
        self.init(
            id: entry.id, key: row.key, title: row.title, summary: Self.summary(row), health: SystemHealthWords.line(for: row),
            documentsText: Self.documents(row.documentCount), decisionsText: (decisions ?? row.decisionCount).map(Self.decisions),
            foldersHelp: row.rootPaths.joined(separator: "\n"))
    }

    // MARK: Words

    private static func summary(_ row: SystemRow) -> String {
        if let text = row.summary?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty { return text }
        if row.status == "planned" { return SystemsGalleryText.string("systems.card.summary.planned") }
        guard let first = row.rootPaths.first else { return SystemsGalleryText.string("systems.card.summary.fromDocuments") }
        let folder = first.isEmpty || first == "." ? KnowledgeText.folder(first) : first
        if row.rootPaths.count > 1 { return SystemsGalleryText.string("systems.card.summary.codeMany \(folder)") }
        return SystemsGalleryText.string("systems.card.summary.code \(folder)")
    }

    private static func documents(_ count: Int64) -> String {
        count == 0 ? SystemsGalleryText.string("systems.card.documents.none") : SystemsGalleryText.string("systems.card.documents \(count)")
    }

    private static func decisions(_ count: Int64) -> String {
        count == 0 ? SystemsGalleryText.string("systems.card.decisions.none") : SystemsGalleryText.string("systems.card.decisions \(count)")
    }
}

/// A system's health in one line: words, a mark and a tooltip that says what it means and what to do.
struct SystemHealthLine: Hashable, Sendable {
    /// How the line reads: calm green for fine, amber for something to look at, and grey for what is not known yet.
    /// Colour never carries the meaning alone: the words and the symbol do.
    enum Tone: Hashable, Sendable { case good, watch, quiet }

    let text: String
    let help: String
    let symbol: String
    let tone: Tone
    /// Set when the line is one of the shared health phrases (decisions/pp-01-health-words.md).
    var phrase: HealthPhrase?

    /// A line that is exactly a health phrase: its words, its shape and its tooltip, as everywhere else.
    init(phrase: HealthPhrase) {
        self.phrase = phrase
        text = String(localized: phrase.title)
        help = String(localized: phrase.tooltip)
        symbol = phrase.symbol
        tone = switch phrase {
        case .upToDate: .good
        case .mayBeOutOfDate, .needsALook: .watch
        case .notCheckedYet, .checking, .keptAsRecord: .quiet
        }
    }

    init(text: String, help: String, symbol: String, tone: Tone, phrase: HealthPhrase? = nil) {
        self.text = text
        self.help = help
        self.symbol = symbol
        self.tone = tone
        self.phrase = phrase
    }
}

/// The one place a system's health line is worded. The health claims use the shared phrases (`HealthWords`); what is
/// not a health claim (removed, planned, few documents) keeps its own words.
enum SystemHealthWords {
    /// The first of these that is true, worst first. "Up to date" is only said when the system was actually checked
    /// and nothing else is wrong (never "all fine" for work that is not finished).
    static func line(for row: SystemRow, register: WordRegister = PageNames.currentRegister) -> SystemHealthLine {
        let s = SystemsGalleryText.string
        func line(_ text: String, _ help: String, _ symbol: String, _ tone: SystemHealthLine.Tone) -> SystemHealthLine {
            SystemHealthLine(text: text, help: help, symbol: symbol, tone: tone)
        }
        if row.status == "removed" {
            return line(s("systems.health.removed"), s("systems.health.removed.help"), "minus.circle", .quiet)
        }
        if row.status == "planned" {
            return line(s("systems.health.planned"), s("systems.health.planned.help"), "circle.dashed", .quiet)
        }
        let band = row.freshness.flatMap { DSFreshnessBand(rawValue: $0) } ?? .unknown
        let phrase = HealthWords.phrase(freshness: band)
        if row.openCount > 0 {
            // The count says why, so it stands in for the phrase ("3 things need a look"), with the phrase's own shape.
            return SystemHealthLine(
                text: s("systems.health.open \(row.openCount)"), help: s(register == .plain ? "systems.plain.health.open.help \(row.openCount)" : "systems.health.open.help \(row.openCount)"),
                symbol: HealthPhrase.needsALook.symbol, tone: .watch, phrase: nil)
        }
        if row.competingCount > 0 {
            return SystemHealthLine(
                text: String(localized: HealthWords.title(.needsALook, kind: SystemsGalleryText.resource("systems.health.competing"))),
                help: s(register == .plain ? "systems.plain.health.competing.help" : "systems.health.competing.help"), symbol: HealthPhrase.needsALook.symbol, tone: .watch)
        }
        if phrase == .needsALook || phrase == .mayBeOutOfDate { return SystemHealthLine(phrase: phrase) }
        switch row.coverage {
        case "missing": return line(s("systems.health.noDocs"), s(register == .plain ? "systems.plain.health.noDocs.help" : "systems.health.noDocs.help"), "doc.badge.plus", .watch)
        case "thin": return line(s("systems.health.thin"), s(register == .plain ? "systems.plain.health.thin.help" : "systems.health.thin.help"), "doc", .watch)
        default: break
        }
        return SystemHealthLine(phrase: phrase)
    }
}

/// One system as a row of the narrow column: its icon, its name and its health word. Built once from the card's content
/// and the icon store whenever the list or an icon changes, so drawing and switching do no work.
struct SystemRowContent: DrillRowContent {
    var id: String { key }
    let key: String
    let symbol: String
    let title: String
    let healthText: String
    let healthHelp: String
    let tone: DrillTone
    let healthSymbol: String

    init(card: SystemCardContent, symbol: String) {
        key = card.key
        self.symbol = symbol
        title = card.title
        healthText = card.healthText
        healthHelp = card.healthHelp
        healthSymbol = card.healthSymbol
        tone = switch card.tone {
        case .good: .good
        case .watch: .watch
        case .quiet: .quiet
        }
    }
}
