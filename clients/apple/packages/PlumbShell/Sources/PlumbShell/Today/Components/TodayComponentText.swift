import Foundation
import PlumbDesign

extension ShellText {
    /// The table of `Resources/TodayComponents.xcstrings`.
    static let todayComponentsTable = "TodayComponents"

    static func component(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: todayComponentsTable)
    }
}

/// Words and sentences of the Today components, resolved to `String` for spoken labels and composed lines.
enum TodayComponentText {
    static func string(_ resource: LocalizedStringResource) -> String {
        String(localized: resource)
    }

    /// Joins the parts of a spoken sentence, leaving out the empty ones.
    static func sentence(_ parts: [String?]) -> String {
        parts.compactMap { part in
            guard let part, !part.isEmpty else { return nil }
            return part
        }.joined(separator: ", ")
    }

    /// Joins the parts of a line with the middle dot, leaving out the empty ones.
    static func join(_ parts: [String?]) -> String {
        parts.compactMap { part -> String? in
            guard let part, !part.isEmpty else { return nil }
            return part
        }.joined(separator: " \u{00B7} ")
    }

    /// "22:10" in the given time zone, always 24-hour (the receipt header reads like the wireframe: 22:10–03:48).
    static func clockTime(_ date: Date, timeZone: TimeZone) -> String {
        date.formatted(Date.VerbatimFormatStyle(
            format: "\(hour: .twoDigits(clock: .twentyFourHour, hourCycle: .zeroBased)):\(minute: .twoDigits)",
            locale: Locale(identifier: "en_US_POSIX"),
            timeZone: timeZone,
            calendar: Calendar(identifier: .gregorian)
        ))
    }
}

/// How long ago an item arrived, from the injected clock: compact ("3w", drawn with monospaced digits) and spoken
/// ("3 weeks ago", plural by the typed count). Nothing here reads the current time. The words of one age bucket are
/// looked up once and kept (a row asks every time it draws; the text changes only when the bucket does).
enum TodayAge: Equatable, Hashable, Sendable {
    case now
    case ago(Int, Unit)

    enum Unit: CaseIterable, Hashable, Sendable {
        case minute, hour, day, week, month, year
    }

    init(from date: Date, to now: Date) {
        let seconds = max(0, Int(now.timeIntervalSince(date)))
        let days = seconds / 86400
        switch seconds {
        case ..<60: self = .now
        case ..<3600: self = .ago(seconds / 60, .minute)
        case ..<86400: self = .ago(seconds / 3600, .hour)
        default:
            switch days {
            case ..<7: self = .ago(days, .day)
            case ..<30: self = .ago(days / 7, .week)
            case ..<365: self = .ago(days / 30, .month)
            default: self = .ago(days / 365, .year)
            }
        }
    }

    var compact: String { Self.words(for: self).compact }

    var spoken: String { Self.words(for: self).spoken }

    private struct Words {
        var compact: String
        var spoken: String
    }

    /// One entry per age bucket seen (a few hundred at most: minutes, hours, days, weeks, months, years).
    private nonisolated(unsafe) static var cache: [TodayAge: Words] = [:]
    private static let cacheLock = NSLock()

    /// The unit suffixes ("m", "h", "d", "w", "mo", "y"), looked up once.
    private static let suffixes: [Unit: String] = Dictionary(uniqueKeysWithValues: Unit.allCases.map { unit in
        let resource: LocalizedStringResource = switch unit {
        case .minute: ShellText.component("todaycomp.age.unit.minute")
        case .hour: ShellText.component("todaycomp.age.unit.hour")
        case .day: ShellText.component("todaycomp.age.unit.day")
        case .week: ShellText.component("todaycomp.age.unit.week")
        case .month: ShellText.component("todaycomp.age.unit.month")
        case .year: ShellText.component("todaycomp.age.unit.year")
        }
        return (unit, TodayComponentText.string(resource))
    })

    private static let nowCompact = TodayComponentText.string(ShellText.component("todaycomp.age.now"))
    private static let nowSpoken = TodayComponentText.string(ShellText.component("todaycomp.age.spoken.now"))

    private static func words(for age: TodayAge) -> Words {
        cacheLock.lock()
        defer { cacheLock.unlock() }
        if let hit = cache[age] { return hit }
        let words: Words
        switch age {
        case .now:
            words = Words(compact: nowCompact, spoken: nowSpoken)
        case let .ago(count, unit):
            let resource: LocalizedStringResource = switch unit {
            case .minute: ShellText.component("todaycomp.age.spoken.minute \(count)")
            case .hour: ShellText.component("todaycomp.age.spoken.hour \(count)")
            case .day: ShellText.component("todaycomp.age.spoken.day \(count)")
            case .week: ShellText.component("todaycomp.age.spoken.week \(count)")
            case .month: ShellText.component("todaycomp.age.spoken.month \(count)")
            case .year: ShellText.component("todaycomp.age.spoken.year \(count)")
            }
            words = Words(compact: "\(count)\(suffixes[unit] ?? "")", spoken: TodayComponentText.string(resource))
        }
        cache[age] = words
        return words
    }
}

// MARK: - Kind and intent presentation

extension TodayItemKindPresentation {
    /// The kind's word ("Finding"; the plain register says "Thing to check"), looked up once per kind and register.
    var word: String { word(register: .technical) }

    func word(register: WordRegister) -> String {
        (register == .plain ? Self.plainWords : Self.words)[self] ?? ""
    }

    private static let words: [TodayItemKindPresentation: String] = Dictionary(uniqueKeysWithValues: allCases.map { kind in
        (kind, TodayComponentText.string(kind.wordResource(register: .technical)))
    })

    private static let plainWords: [TodayItemKindPresentation: String] = Dictionary(uniqueKeysWithValues: allCases.map { kind in
        (kind, TodayComponentText.string(kind.wordResource(register: .plain)))
    })

    private func wordResource(register: WordRegister) -> LocalizedStringResource {
        switch self {
        case .sessionReceipt: register == .plain ? ShellText.component("todaycomp.kind.plain.session_receipt") : ShellText.component("todaycomp.kind.session_receipt")
        case .newDocument: ShellText.component("todaycomp.kind.new_document")
        case .significantChange: ShellText.component("todaycomp.kind.significant_change")
        case .finding: register == .plain ? ShellText.component("todaycomp.kind.plain.finding") : ShellText.component("todaycomp.kind.finding")
        case .conflict: ShellText.component("todaycomp.kind.conflict")
        case .proposal: ShellText.component("todaycomp.kind.proposal")
        case .flaggedFromPhone: ShellText.component("todaycomp.kind.flagged_from_phone")
        case .confirmFromPhone: ShellText.component("todaycomp.kind.confirm_from_phone")
        case .dejaVu: ShellText.component("todaycomp.kind.deja_vu")
        case .instructionConflict: ShellText.component("todaycomp.kind.instruction_conflict")
        case .refutationRederived: ShellText.component("todaycomp.kind.refutation_rederived")
        case .other: ShellText.component("todaycomp.kind.other")
        }
    }

    /// The tile colour family of the kind's glyph.
    var family: DSIntentFamily {
        switch self {
        case .sessionReceipt, .instructionConflict: .agent
        case .newDocument, .significantChange: .record
        case .finding, .refutationRederived, .dejaVu: .exploration
        case .conflict, .confirmFromPhone: .decision
        case .proposal: .plan
        case .flaggedFromPhone, .other: .other
        }
    }

    /// One SF Symbol per kind, taken from the DS symbol sets (never an ad hoc name).
    var symbol: any DSSymbolName {
        switch self {
        case .sessionReceipt: DS.Symbol.Provenance.agent
        case .newDocument: DS.Symbol.Provenance.sourceFile
        case .significantChange: DS.Symbol.Finding.referencedSourceChanged
        case .finding: DS.Symbol.Sidebar.findings
        case .conflict: DS.Symbol.Authority.contested
        case .proposal: DS.Symbol.Authority.proposal
        case .flaggedFromPhone, .confirmFromPhone: DS.Symbol.Provenance.iPhone
        case .dejaVu: DS.Symbol.Finding.reProposedRejectedIdea
        case .instructionConflict: DS.Symbol.Sidebar.agentContext
        case .refutationRederived: DS.Symbol.Sidebar.refuted
        case .other: DS.Symbol.Intent.other
        }
    }
}

extension DS.Symbol.Intent {
    /// The tile family of an intent (APP_DESIGN 5.4: reference, guide, decision, exploration, plan, record, agent).
    var family: DSIntentFamily {
        switch self {
        case .architecture, .specification, .apiReference, .readme, .policy: .reference
        case .guideSetup, .testDocs: .guide
        case .decision: .decision
        case .investigation, .research, .designProposal: .exploration
        case .plan, .todo: .plan
        case .sessionNotes, .changelog, .meetingNotes: .record
        case .agentInstructions: .agent
        case .other: .other
        }
    }

    var title: String {
        let resource: LocalizedStringResource = switch self {
        case .architecture: ShellText.component("todaycomp.intent.architecture")
        case .specification: ShellText.component("todaycomp.intent.specification")
        case .apiReference: ShellText.component("todaycomp.intent.api_reference")
        case .readme: ShellText.component("todaycomp.intent.readme")
        case .guideSetup: ShellText.component("todaycomp.intent.guide_setup")
        case .testDocs: ShellText.component("todaycomp.intent.test_docs")
        case .decision: ShellText.component("todaycomp.intent.decision")
        case .investigation: ShellText.component("todaycomp.intent.investigation")
        case .research: ShellText.component("todaycomp.intent.research")
        case .designProposal: ShellText.component("todaycomp.intent.design_proposal")
        case .sessionNotes: ShellText.component("todaycomp.intent.session_notes")
        case .plan: ShellText.component("todaycomp.intent.plan")
        case .todo: ShellText.component("todaycomp.intent.todo")
        case .changelog: ShellText.component("todaycomp.intent.changelog")
        case .meetingNotes: ShellText.component("todaycomp.intent.meeting_notes")
        case .agentInstructions:
            PageNames.currentRegister == .plain
                ? ShellText.component("todaycomp.plain.intent.agent_instructions") : ShellText.component("todaycomp.intent.agent_instructions")
        case .policy: ShellText.component("todaycomp.intent.policy")
        case .other: ShellText.component("todaycomp.intent.other")
        }
        return TodayComponentText.string(resource)
    }
}

extension DSLifecycle {
    var word: String {
        let resource: LocalizedStringResource = switch self {
        case .draft: ShellText.component("todaycomp.lifecycle.draft")
        case .active: ShellText.component("todaycomp.lifecycle.active")
        case .needsReview: ShellText.component("todaycomp.lifecycle.needsReview")
        case .completed: ShellText.component("todaycomp.lifecycle.completed")
        case .superseded: ShellText.component("todaycomp.lifecycle.superseded")
        case .archived: ShellText.component("todaycomp.lifecycle.archived")
        case .historical: ShellText.component("todaycomp.lifecycle.historical")
        }
        return TodayComponentText.string(resource)
    }
}
