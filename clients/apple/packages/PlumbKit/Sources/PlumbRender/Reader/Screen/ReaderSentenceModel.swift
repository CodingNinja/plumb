import Foundation
import PlumbClient
import PlumbDesign

/// The one calm sentence in the reader header, like an editor's margin note: what the person needs to know about this
/// page ("2 statements here may no longer be true", "Up to date: checked 3 days ago", "Not checked yet", "Checking…").
/// It folds the old seal glyph and its text into words (pp-10; design/product-pages.md section 4). The words match
/// the shared health words (`HealthPhrase` in PlumbShell; PlumbRender cannot import it, so the same five phrases are
/// spelled here from `ReaderScreen.xcstrings` and decisions/pp-10-reader-sentence.md records the pairing).
///
/// Pure and testable. It never overclaims: "Up to date" needs the page's statements to have arrived, no check
/// running and nothing the daemon says has changed.
public struct ReaderSentenceModel: Equatable, Sendable {
    public enum Kind: Equatable, Sendable {
        /// n statements rest on something that changed.
        case statementsAtRisk(Int)
        case upToDate
        /// Some of what the page is based on changed, or the check is behind the code.
        case mayBeOutOfDate
        case needsALook
        case notCheckedYet
        case checking
        /// Exempt from checking (a record of the past): not a health claim.
        case keptAsRecord
        /// The page's statements could not be read, so nothing is claimed either way.
        case unavailable
    }

    public enum Tone: Equatable, Sendable {
        case ok, watch, act, quiet
    }

    /// One statement that may no longer be true: where it is in the text and why Plumb flagged it. Its sentence,
    /// evidence and changes come from claims.get when the list is open.
    public struct Statement: Identifiable, Equatable, Sendable {
        public var id: String
        /// UTF-8 offsets into the raw file, like every source range.
        public var sourceRange: Range<Int>
        public var state: DSClaimState
    }

    /// What the reader knows about the page's overlays right now.
    public struct Inputs: Equatable, Sendable {
        public var overlays: [RenderOverlay]
        /// The overlays have arrived (even when there are none).
        public var isReady: Bool
        /// They could not be read.
        public var failed: Bool
        /// AI is available; hypotheses are never counted when it is not.
        public var aiAvailable: Bool

        /// Before anything is known: the sentence says "Checking…", never "Up to date".
        public init(overlays: [RenderOverlay] = [], isReady: Bool = false, failed: Bool = false, aiAvailable: Bool = true) {
            self.overlays = overlays
            self.isReady = isReady
            self.failed = failed
            self.aiAvailable = aiAvailable
        }
    }

    public var kind: Kind
    /// The sentence itself.
    public var text: String
    /// The tooltip and VoiceOver hint: what it means and what to do.
    public var help: String
    /// "Verified 13 Nov · a83f21d · by you" when a person verified the page; the seal's words, kept in the tooltip.
    public var verification: String?
    public var statements: [Statement]

    public var symbol: String {
        switch kind {
        case .statementsAtRisk, .needsALook: "exclamationmark.circle"
        case .upToDate: "checkmark.circle"
        case .mayBeOutOfDate: "circle.lefthalf.filled"
        case .notCheckedYet, .unavailable: "circle.dashed"
        case .checking: "arrow.triangle.2.circlepath"
        case .keptAsRecord: "archivebox"
        }
    }

    public var tone: Tone {
        switch kind {
        case .statementsAtRisk, .needsALook: .act
        case .mayBeOutOfDate: .watch
        case .upToDate: .ok
        case .notCheckedYet, .checking, .keptAsRecord, .unavailable: .quiet
        }
    }

    /// The sentence opens the list of statements.
    public var opensStatements: Bool { !statements.isEmpty }

    /// The sentence has something behind it (the statements, or the findings) a click can show.
    public var hasDetail: Bool {
        switch kind {
        case .statementsAtRisk, .needsALook, .mayBeOutOfDate: true
        default: false
        }
    }

    /// The tooltip: the help, then who verified the page when someone did.
    public var tooltip: String {
        [help, verification].compactMap { $0 }.joined(separator: " ")
    }

    public init(detail: DocumentDetail, inputs: Inputs, verification: String? = nil, formatting: ReaderFormatting = .init()) {
        statements = Self.statements(in: inputs.overlays, aiAvailable: inputs.aiAvailable)
        self.verification = verification
        let validity = DSValidity(detail.clocks.validity.state)
        let band = DSFreshnessBand(detail.clocks.freshness.band)
        let reason = detail.clocks.validity.reason ?? detail.clocks.freshness.topReason
        let indexing = detail.meta.indexing != nil

        if band == .exempt {
            kind = .keptAsRecord
        } else if !statements.isEmpty {
            kind = .statementsAtRisk(statements.count)
        } else if validity == .evidenceBroken || validity == .suspectedInaccurate || band == .stale {
            kind = .needsALook
        } else if validity == .drifted || band == .drifting || (detail.meta.stale && !indexing) {
            kind = .mayBeOutOfDate
        } else if indexing || !inputs.isReady && !inputs.failed {
            kind = .checking
        } else if inputs.failed {
            kind = .unavailable
        } else if validity == .unknown, band == .unknown {
            kind = .notCheckedYet
        } else {
            kind = .upToDate
        }

        switch kind {
        case let .statementsAtRisk(count):
            text = ReaderSentenceText.atRisk(count)
            help = ReaderSentenceText.atRiskHelp
        case .upToDate:
            text = ReaderSentenceText.upToDate(checked: formatting.checkedAge(detail.meta.indexedAt))
            help = ReaderSentenceText.upToDateHelp
        case .mayBeOutOfDate:
            let why = reason ?? (validity == .drifted || band == .drifting ? ReaderSentenceText.mayBeWhy : ReaderSentenceText.mayBeBehind)
            text = ReaderSentenceText.mayBe(why)
            help = ReaderSentenceText.mayBeHelp
        case .needsALook:
            text = ReaderSentenceText.needsLook(reason ?? ReaderSentenceText.needsLookWhy)
            help = ReaderSentenceText.needsLookHelp
        case .notCheckedYet:
            text = ReaderSentenceText.notChecked
            help = ReaderSentenceText.notCheckedHelp
        case .checking:
            text = ReaderSentenceText.checking
            help = ReaderSentenceText.checkingHelp
        case .keptAsRecord:
            text = ReaderSentenceText.record
            help = ReaderSentenceText.recordHelp
        case .unavailable:
            text = ReaderSentenceText.unavailable
            help = ReaderSentenceText.unavailableHelp
        }
    }

    /// The statements whose evidence changed or that the evidence now contradicts, in reading order. A refuted
    /// statement was already judged; an unchecked one has no evidence to have changed. Hypotheses count only when AI
    /// is available, so the sentence never rests on something the page is hiding.
    public static func statements(in overlays: [RenderOverlay], aiAvailable: Bool) -> [Statement] {
        var seen = Set<String>()
        return overlays.compactMap { overlay -> Statement? in
            guard case let .claim(state) = overlay.state, state == .evidenceChanged || state == .contradicted,
                  aiAvailable || overlay.basis != .hypothesis, seen.insert(overlay.id).inserted
            else { return nil }
            return Statement(id: overlay.id, sourceRange: overlay.sourceRange, state: state)
        }
        .sorted { $0.sourceRange.lowerBound < $1.sourceRange.lowerBound }
    }
}

/// The words of the header sentence (table `ReaderScreen`; keys and English kept in step with the catalog).
enum ReaderSentenceText {
    static func t(_ key: StaticString, _ english: String.LocalizationValue) -> String {
        String(localized: key, defaultValue: english, table: "ReaderScreen", bundle: .module)
    }

    static func atRisk(_ count: Int) -> String {
        count == 1
            ? t("reader.sentence.atRisk.one", "1 statement here may no longer be true")
            : String(format: t("reader.sentence.atRisk.many", "%lld statements here may no longer be true"), count)
    }

    static var atRiskHelp: String {
        t("reader.sentence.atRisk.help", "Something these statements rely on, such as code, has changed since Plumb last checked them. Open the list to read each one beside what changed, then update the text or say it still holds.")
    }

    static var opensList: String { t("reader.sentence.opensList", "Opens the list of statements, each beside what changed.") }
    static func upToDate(checked age: String) -> String { String(format: t("reader.sentence.upToDate", "Up to date: checked %@"), age) }
    static var upToDateHelp: String { t("reader.sentence.upToDate.help", "What it is based on hasn't changed since Plumb last checked. Nothing to do.") }
    static var justNow: String { t("reader.sentence.justNow", "just now") }
    static var notChecked: String { t("reader.sentence.notChecked", "Not checked yet") }
    static var notCheckedHelp: String { t("reader.sentence.notChecked.help", "Plumb hasn't compared this with what it is based on yet, so it can't say whether it is up to date. Nothing to do; Plumb will check it.") }
    static var checking: String { t("reader.sentence.checking", "Checking…") }
    static var checkingHelp: String { t("reader.sentence.checking.help", "Plumb is comparing this with what it is based on. The answer appears here when it's done.") }
    static func needsLook(_ why: String) -> String { String(format: t("reader.sentence.needsLook", "Needs a look: %@"), why) }
    static var needsLookWhy: String { t("reader.sentence.needsLook.why", "something it points to has changed or is missing") }
    static var needsLookHelp: String { t("reader.sentence.needsLook.help", "Something here may no longer be true, and a person should decide. Open it to see what, then update it or say it still holds.") }
    static func mayBe(_ why: String) -> String { String(format: t("reader.sentence.mayBe", "May be out of date: %@"), why) }
    static var mayBeWhy: String { t("reader.sentence.mayBe.why", "something it is based on has changed") }
    static var mayBeBehind: String { t("reader.sentence.mayBe.behind", "the code changed after Plumb's last check") }
    static var mayBeHelp: String { t("reader.sentence.mayBe.help", "Some of what it is based on has changed since Plumb last checked. Open it to see what changed.") }
    static var record: String { t("reader.sentence.record", "Kept as a record: Plumb doesn't check it for being out of date") }
    static var recordHelp: String { t("reader.sentence.record.help", "Kept as a record of the past, so Plumb never marks it out of date. Nothing to do.") }
    static var unavailable: String { t("reader.sentence.unavailable", "Couldn't read this page's checks just now") }
    static var unavailableHelp: String { t("reader.sentence.unavailable.help", "Plumb couldn't load what it knows about this page's statements, so it can't say whether it is up to date. Open the page again to try once more.") }
}
