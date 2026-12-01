import Foundation
import PlumbClient

/// Plain words of Session review. Every string lives in `SessionReview.xcstrings`.
enum SessionReviewText {
    static let table = "SessionReview"

    static func string(_ key: String.LocalizationValue) -> String {
        String(localized: ShellText.resource(key, table: table))
    }

    static func resource(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: table)
    }

    static var windowTitle: String { string("sessionreview.title") }
    static var timelineTitle: String { string("sessionreview.timeline") }
    static var transcriptTitle: String { string("sessionreview.transcript") }
    static var inspectorTitle: String { string("sessionreview.inspector") }
    static var timelineHelp: String { string("sessionreview.timeline.help") }

    // MARK: States
    static var importingTitle: String { string("sessionreview.importing") }
    static var loadingTitle: String { string("sessionreview.loading") }
    static var unavailableTitle: String { string("sessionreview.unavailable.title") }
    static var unavailableBody: String { string("sessionreview.unavailable.body") }
    static var emptyTitle: String { string("sessionreview.empty.title") }
    static var emptyBody: String { string("sessionreview.empty.body") }
    static var readsUnknown: String { string("sessionreview.readsUnknown") }
    static func hidden(_ n: Int) -> String { string("sessionreview.redactions \(n)") }
    static var hiddenHelp: String { string("sessionreview.redactions.help") }

    /// The sentence for a failed load; a few errors have words of their own, the rest use the shared copy.
    static func failure(_ error: ShellError) -> LocalizedStringResource {
        switch error.messageKey {
        case "error.sessions.unknown_format": resource("sessionreview.error.unknownFormat")
        case "error.sessions.file_missing": resource("sessionreview.error.fileMissing")
        case "error.not_found.transcript": resource("sessionreview.error.notFound")
        default: error.copy
        }
    }

    // MARK: Header and timeline
    static func subtitle(_ h: TranscriptHeader) -> String {
        var parts = [h.agent]
        if let b = h.branch { parts.append(b) }
        parts.append(string("sessionreview.turns \(Int(h.turns))"))
        return parts.joined(separator: " · ")
    }

    static func turnNumber(_ n: Int64) -> String { string("sessionreview.turn \(Int(n))") }

    static func roleName(_ role: String) -> String {
        switch role {
        case "user": string("sessionreview.role.user")
        case "assistant": string("sessionreview.role.assistant")
        default: string("sessionreview.role.other \(role)")
        }
    }

    static func opened(_ c: TranscriptToolCall) -> String {
        let path = c.path ?? c.name
        guard let s = c.lineStart, let e = c.lineEnd else { return string("sessionreview.opened \(path)") }
        return string("sessionreview.opened.lines \(path) \(Int(s)) \(Int(e))")
    }

    static func tool(_ c: TranscriptToolCall) -> String {
        c.path != nil && c.name.lowercased() == "read" ? opened(c) : string("sessionreview.tool \(c.name)")
    }

    static func revision(_ c: TranscriptToolCall) -> String? {
        guard let rev = c.rev else { return nil }
        return string("sessionreview.revision \(String(rev.prefix(7)))")
    }

    static var outOfDate: String { string("sessionreview.outOfDate") }
    static var outOfDateHelp: String { string("sessionreview.outOfDate.help") }
    static func changedSince(_ now: String?) -> String {
        guard let now else { return outOfDate }
        return string("sessionreview.outOfDate.now \(String(now.prefix(7)))")
    }

    // MARK: Transcript
    static var shortened: String { string("sessionreview.shortened") }
    static var whyTitle: String { string("sessionreview.why") }
    static var whyHelp: String { string("sessionreview.why.help") }
    static var whyOnlyAgent: String { string("sessionreview.why.onlyAgent") }
    static var previousTitle: String { string("sessionreview.previous") }
    static var previousHelp: String { string("sessionreview.previous.help") }
    static var nextTitle: String { string("sessionreview.next") }
    static var nextHelp: String { string("sessionreview.next.help") }

    // MARK: Inspector
    static func contextTitle(_ turn: Int64) -> String { string("sessionreview.context \(Int(turn))") }
    static var contextHelp: String { string("sessionreview.context.help") }
    static func contextSummary(docs: Int, tokens: Int) -> String { string("sessionreview.context.summary \(docs) \(tokens)") }
    static var contextNone: String { string("sessionreview.context.none") }
    static var traceTitle: String { string("sessionreview.trace") }
    static var traceHelp: String { string("sessionreview.trace.help") }
    static var traceIdle: String { string("sessionreview.trace.idle") }
    static var traceIdleNotAgent: String { string("sessionreview.trace.idle.notAgent") }
    static var tracing: String { string("sessionreview.tracing") }
    static var tryAgain: String { string("sessionreview.tryAgain") }
    static func cameIn(_ turn: Int64) -> String { string("sessionreview.premise.entered \(Int(turn))") }

    static func strength(_ s: PremiseStrength) -> String {
        switch s {
        case .stated: string("sessionreview.strength.stated")
        case .hedged: string("sessionreview.strength.hedged")
        case .inferred: string("sessionreview.strength.inferred")
        default: s.rawValue
        }
    }

    static func strengthHelp(_ s: PremiseStrength) -> String {
        switch s {
        case .stated: string("sessionreview.strength.stated.help")
        case .hedged: string("sessionreview.strength.hedged.help")
        case .inferred: string("sessionreview.strength.inferred.help")
        default: string("sessionreview.strength.other.help")
        }
    }

    static var neverReadTitle: String { string("sessionreview.neverRead") }
    static var neverReadHelp: String { string("sessionreview.neverRead.help") }
    static var faultTitle: String { string("sessionreview.fault") }

    static func fault(_ f: SessionFault) -> String {
        switch f {
        case .staleDoc: string("sessionreview.fault.staleDoc")
        case .misread: string("sessionreview.fault.misread")
        case .missingDoc: string("sessionreview.fault.missingDoc")
        case .proxyInference: string("sessionreview.fault.proxyInference")
        case .none: string("sessionreview.fault.none")
        default: string("sessionreview.fault.other")
        }
    }

    static func faultHelp(_ f: SessionFault) -> String {
        switch f {
        case .staleDoc: string("sessionreview.fault.staleDoc.help")
        case .misread: string("sessionreview.fault.misread.help")
        case .missingDoc: string("sessionreview.fault.missingDoc.help")
        case .proxyInference: string("sessionreview.fault.proxyInference.help")
        case .none: string("sessionreview.fault.none.help")
        default: string("sessionreview.fault.other.help")
        }
    }

    // MARK: Fixes
    static var fixesTitle: String { string("sessionreview.fixes") }
    static var fixesHelp: String { string("sessionreview.fixes.help") }
    static var noFixes: String { string("sessionreview.fixes.none") }
    static var cannotFindDocument: String { string("sessionreview.fix.noDocument") }
    static var nothingToRecord: String { string("sessionreview.fix.noRefutation") }

    static func fixButton(_ fix: CorrectionFix) -> String {
        switch fix.action {
        case .markOutOfDate: string("sessionreview.fix.markOutOfDate")
        case .addKnownNonFact: string("sessionreview.fix.recordWrong")
        default: string("sessionreview.fix.copy")
        }
    }

    static func fixHelp(_ fix: CorrectionFix) -> String {
        switch fix.action {
        case .markOutOfDate: string("sessionreview.fix.markOutOfDate.help \(fix.path ?? "")")
        case .addKnownNonFact: string("sessionreview.fix.recordWrong.help")
        default: string("sessionreview.fix.copy.help")
        }
    }

    static func fixDone(_ fix: CorrectionFix) -> String {
        switch fix.action {
        case .markOutOfDate: string("sessionreview.fix.markOutOfDate.done")
        case .addKnownNonFact: string("sessionreview.fix.recordWrong.done")
        default: string("sessionreview.fix.copy.done")
        }
    }

    static var working: String { string("sessionreview.fix.working") }
}
