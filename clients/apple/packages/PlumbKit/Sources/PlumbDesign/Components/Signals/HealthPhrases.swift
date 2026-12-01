import SwiftUI

/// The five health phrases of the shared vocabulary, plus "Kept as a record" (decisions/pp-01-health-words.md), as
/// words. This is the one source of the words: the freshness band, the validity seal and PlumbShell's `HealthPhrase`
/// (which adds the symbol and colour) all read their words from here, so no page can say "Drifting" or "Stale".
public enum DSHealthPhrase: String, CaseIterable, Sendable, Hashable {
    case upToDate, mayBeOutOfDate, needsALook, notCheckedYet, checking, keptAsRecord

    public var title: String {
        switch self {
        case .upToDate: SignalText.sig("phrase.upToDate", "Up to date")
        case .mayBeOutOfDate: SignalText.sig("phrase.mayBeOutOfDate", "May be out of date")
        case .needsALook: SignalText.sig("phrase.needsALook", "Needs a look")
        case .notCheckedYet: SignalText.sig("phrase.notCheckedYet", "Not checked yet")
        case .checking: SignalText.sig("phrase.checking", "Checking…")
        case .keptAsRecord: SignalText.sig("phrase.keptAsRecord", "Kept as a record")
        }
    }

    /// What it means and what to do, in plain words.
    public var help: String {
        switch self {
        case .upToDate: SignalText.sig("phrase.upToDate.help", "What it is based on hasn't changed since Plumb last checked. Nothing to do.")
        case .mayBeOutOfDate: SignalText.sig("phrase.mayBeOutOfDate.help", "Some of what it is based on has changed since Plumb last checked. Open it to see what changed.")
        case .needsALook: SignalText.sig("phrase.needsALook.help", "Something here may no longer be true, and a person should decide. Open it to see what, then update it or say it still holds.")
        case .notCheckedYet: SignalText.sig("phrase.notCheckedYet.help", "Plumb hasn't compared this with what it is based on yet, so it can't say whether it is up to date. Nothing to do; Plumb will check it.")
        case .checking: SignalText.sig("phrase.checking.help", "Plumb is comparing this with what it is based on. The answer appears here when it's done.")
        case .keptAsRecord: SignalText.sig("phrase.keptAsRecord.help", "Kept as a record of the past, so Plumb never marks it out of date. Nothing to do.")
        }
    }

    /// Each shape differs, so the phrase reads without colour (Differentiate Without Colour). PlumbShell's `HealthPhrase`
    /// draws the same shapes; this copy lets PlumbDesign's own cards show the phrase as text beside its mark.
    public var symbol: String {
        switch self {
        case .upToDate: "checkmark.circle"
        case .mayBeOutOfDate: "circle.lefthalf.filled"
        case .needsALook: "exclamationmark.circle"
        case .notCheckedYet: "circle.dashed"
        case .checking: "arrow.triangle.2.circlepath"
        case .keptAsRecord: "archivebox"
        }
    }

    public var tint: Color {
        switch self {
        case .upToDate: Color.ds.signalOk
        case .mayBeOutOfDate: Color.ds.signalWatch
        case .needsALook: Color.ds.signalAct
        case .notCheckedYet, .checking, .keptAsRecord: Color.ds.labelTertiary
        }
    }

    /// The tooltip: the phrase, then what it means and what to do.
    public var tooltip: String { title + ". " + help }

    /// A document's one health phrase: freshness, worsened by a seal that says the evidence is broken or doubted
    /// ("Needs a look") or that its claims changed since checked ("May be out of date"). A seal that is merely
    /// "never verified" adds nothing, and "not checked yet" is never rounded up.
    public static func combined(freshness band: DSFreshnessBand, validity: DSValidity?) -> DSHealthPhrase {
        let base = band.phrase
        guard base != .keptAsRecord else { return base }
        switch validity {
        case .evidenceBroken?, .suspectedInaccurate?: return .needsALook
        case .drifted?: return base == .upToDate ? .mayBeOutOfDate : base
        default: return base
        }
    }
}

public extension DSFreshnessBand {
    /// Stale is much of what it cites changing, so a person should decide: Needs a look. Drifting is some of it.
    var phrase: DSHealthPhrase {
        switch self {
        case .fresh: .upToDate
        case .drifting: .mayBeOutOfDate
        case .stale: .needsALook
        case .unknown: .notCheckedYet
        case .exempt: .keptAsRecord
        }
    }
}

public extension DSValidity {
    var phrase: DSHealthPhrase {
        switch self {
        case .verifiedCurrent: .upToDate
        case .drifted: .mayBeOutOfDate
        case .evidenceBroken, .suspectedInaccurate: .needsALook
        case .unknown: .notCheckedYet
        }
    }
}

/// A health phrase as its mark and its words, with a tooltip that says what it means and what to do and the same words
/// for VoiceOver. The words are handed in already worked out (a card computes them once, not on every redraw).
public struct DSHealthLabel: View {
    private let phrase: DSHealthPhrase
    private let title: String
    private let tooltip: String

    public init(phrase: DSHealthPhrase, title: String, tooltip: String) {
        self.phrase = phrase
        self.title = title
        self.tooltip = tooltip
    }

    public init(_ phrase: DSHealthPhrase) {
        self.init(phrase: phrase, title: phrase.title, tooltip: phrase.tooltip)
    }

    public var body: some View {
        HStack(spacing: DS.Space.xs) {
            Image(systemName: phrase.symbol).foregroundStyle(phrase.tint).imageScale(.small).accessibilityHidden(true)
            Text(verbatim: title)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: title))
        .accessibilityHint(Text(verbatim: phrase.help))
        .help(tooltip)
    }
}
