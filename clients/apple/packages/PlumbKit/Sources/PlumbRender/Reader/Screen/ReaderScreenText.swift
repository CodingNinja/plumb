import Foundation
import PlumbClient
import PlumbDesign

/// The format context every date and number in the screen uses (injected, so snapshots and tests are exact).
public struct ReaderFormatting: Sendable, Equatable {
    public var locale: Locale
    public var timeZone: TimeZone
    public var now: Date

    public init(locale: Locale = .current, timeZone: TimeZone = .current, now: Date = Date()) {
        self.locale = locale
        self.timeZone = timeZone
        self.now = now
    }

    public var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.locale = locale
        calendar.timeZone = timeZone
        return calendar
    }

    /// "13 Nov".
    public func shortDate(_ date: Date) -> String {
        date.formatted(Date.FormatStyle(date: .omitted, time: .omitted, locale: locale, calendar: calendar, timeZone: timeZone)
            .day().month(.abbreviated))
    }

    /// "2 d ago", relative to `now`.
    public func age(_ date: Date) -> String {
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = locale
        formatter.calendar = calendar
        formatter.unitsStyle = .abbreviated
        return formatter.localizedString(for: date, relativeTo: now)
    }

    /// "3 days ago", "yesterday", "2 hours ago" or "just now": when Plumb last checked, in words (the header sentence).
    public func checkedAge(_ date: Date) -> String {
        guard now.timeIntervalSince(date) >= 60 else { return ReaderSentenceText.justNow }
        let formatter = RelativeDateTimeFormatter()
        formatter.locale = locale
        formatter.calendar = calendar
        formatter.unitsStyle = .full
        formatter.dateTimeStyle = .named
        return formatter.localizedString(for: date, relativeTo: now)
    }

    public func number(_ value: Int64) -> String {
        Int(value).formatted(.number.locale(locale))
    }
}

/// The reader screen's words (table `ReaderScreen`). Every call site spells its key as a literal, so the catalog and the
/// code stay in step; formatting context is passed in (`ReaderFormatting`), never read from the process.
enum ReaderScreenText {
    /// The hint of the header seal when it opens the findings behind it.
    static var sealOpensHint: String {
        String(localized: "reader.seal.opensFindings", defaultValue: "Opens the Findings tab in the inspector.", table: "ReaderScreen", bundle: .module)
    }

    static func intentTitle(_ intent: Intent) -> String {
        switch intent {
        case .readme: String(localized: "reader.intent.readme", table: "ReaderScreen", bundle: .module)
        case .architecture: String(localized: "reader.intent.architecture", table: "ReaderScreen", bundle: .module)
        case .designProposal: String(localized: "reader.intent.design_proposal", table: "ReaderScreen", bundle: .module)
        case .decision: String(localized: "reader.intent.decision", table: "ReaderScreen", bundle: .module)
        case .specification: String(localized: "reader.intent.specification", table: "ReaderScreen", bundle: .module)
        case .apiReference: String(localized: "reader.intent.api_reference", table: "ReaderScreen", bundle: .module)
        case .guideSetup: String(localized: "reader.intent.guide_setup", table: "ReaderScreen", bundle: .module)
        case .plan: String(localized: "reader.intent.plan", table: "ReaderScreen", bundle: .module)
        case .todo: String(localized: "reader.intent.todo", table: "ReaderScreen", bundle: .module)
        case .investigation: String(localized: "reader.intent.investigation", table: "ReaderScreen", bundle: .module)
        case .sessionNotes: String(localized: "reader.intent.session_notes", table: "ReaderScreen", bundle: .module)
        case .agentInstructions: ReaderWording.current().intentAgentInstructions
        case .changelog: String(localized: "reader.intent.changelog", table: "ReaderScreen", bundle: .module)
        case .meetingNotes: String(localized: "reader.intent.meeting_notes", table: "ReaderScreen", bundle: .module)
        case .testDocs: String(localized: "reader.intent.test_docs", table: "ReaderScreen", bundle: .module)
        case .research: String(localized: "reader.intent.research", table: "ReaderScreen", bundle: .module)
        case .policy: String(localized: "reader.intent.policy", table: "ReaderScreen", bundle: .module)
        case .generatedReference: String(localized: "reader.intent.generated_reference", table: "ReaderScreen", bundle: .module)
        case .lfsPointer: String(localized: "reader.intent.lfs_pointer", table: "ReaderScreen", bundle: .module)
        default: String(localized: "reader.intent.other", table: "ReaderScreen", bundle: .module)
        }
    }

    /// The symbol for an intent; an intent this build does not know is a plain document.
    static func intentSymbol(_ intent: Intent) -> DS.Symbol.Intent {
        switch intent {
        case .readme: .readme
        case .architecture: .architecture
        case .designProposal: .designProposal
        case .decision: .decision
        case .specification: .specification
        case .apiReference: .apiReference
        case .guideSetup: .guideSetup
        case .plan: .plan
        case .todo: .todo
        case .investigation: .investigation
        case .sessionNotes: .sessionNotes
        case .agentInstructions: .agentInstructions
        case .changelog: .changelog
        case .meetingNotes: .meetingNotes
        case .testDocs: .testDocs
        case .research: .research
        case .policy: .policy
        default: .other
        }
    }

    static func lifecycleTitle(_ lifecycle: DSLifecycle) -> String {
        switch lifecycle {
        case .draft: String(localized: "reader.lifecycle.draft", table: "ReaderScreen", bundle: .module)
        case .active: String(localized: "reader.lifecycle.active", table: "ReaderScreen", bundle: .module)
        case .needsReview: String(localized: "reader.lifecycle.needsReview", table: "ReaderScreen", bundle: .module)
        case .completed: String(localized: "reader.lifecycle.completed", table: "ReaderScreen", bundle: .module)
        case .superseded: String(localized: "reader.lifecycle.superseded", table: "ReaderScreen", bundle: .module)
        case .archived: String(localized: "reader.lifecycle.archived", table: "ReaderScreen", bundle: .module)
        case .historical: String(localized: "reader.lifecycle.historical", table: "ReaderScreen", bundle: .module)
        }
    }

    static func lifecycleSymbol(_ lifecycle: DSLifecycle) -> DS.Symbol.Lifecycle {
        switch lifecycle {
        case .draft: .draft
        case .active: .active
        case .needsReview: .needsReview
        case .completed: .completed
        case .superseded: .superseded
        case .archived: .archived
        case .historical: .historical
        }
    }
}
