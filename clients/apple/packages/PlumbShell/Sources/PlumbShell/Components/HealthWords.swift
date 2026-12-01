import PlumbClient
import PlumbDesign
import SwiftUI

extension ShellText {
    /// The table of `Resources/Health.xcstrings`.
    static let healthTable = "Health"

    static func health(_ key: String.LocalizationValue) -> LocalizedStringResource {
        resource(key, table: healthTable)
    }
}

/// The one health vocabulary (design/product-pages.md section 3): every page says "is this still true?" with these
/// phrases and nothing else. Each has a tooltip that says what it means and what to do, a VoiceOver label in the
/// same words, and an SF Symbol whose shape differs from the others, so colour is never the only signal
/// (Differentiate Without Colour). The developer register may add a kind after the phrase, never instead of it.
public enum HealthPhrase: String, CaseIterable, Sendable, Hashable {
    /// What it is based on has not changed since Plumb last checked.
    case upToDate
    /// Some of what it is based on changed, or the check is behind. Worth a glance, no decision yet.
    case mayBeOutOfDate
    /// Someone should decide: update it, or say it still holds.
    case needsALook
    /// Plumb has not compared it yet. Never rounded up to "Up to date".
    case notCheckedYet
    /// Plumb is comparing it now.
    case checking
    /// Exempt from checking (a record of the past). Not a health claim, so it is outside the five.
    case keptAsRecord

    /// The five phrases of the shared vocabulary, in the order people read them.
    public static let shared: [HealthPhrase] = [.upToDate, .mayBeOutOfDate, .needsALook, .notCheckedYet, .checking]

    /// The words come from PlumbDesign (`DSHealthPhrase`), the one source, so the freshness dot, the validity seal and
    /// every page here say the same thing; this type adds the symbol and colour.
    public var words: DSHealthPhrase {
        switch self {
        case .upToDate: .upToDate
        case .mayBeOutOfDate: .mayBeOutOfDate
        case .needsALook: .needsALook
        case .notCheckedYet: .notCheckedYet
        case .checking: .checking
        case .keptAsRecord: .keptAsRecord
        }
    }

    public init(_ words: DSHealthPhrase) {
        switch words {
        case .upToDate: self = .upToDate
        case .mayBeOutOfDate: self = .mayBeOutOfDate
        case .needsALook: self = .needsALook
        case .notCheckedYet: self = .notCheckedYet
        case .checking: self = .checking
        case .keptAsRecord: self = .keptAsRecord
        }
    }

    public var title: LocalizedStringResource { ShellText.health("health.words \(words.title)") }

    /// What it means and what to do, in plain words.
    public var help: LocalizedStringResource { ShellText.health("health.words \(words.help)") }

    /// The tooltip: the phrase, then what it means and what to do.
    public var tooltip: LocalizedStringResource {
        ShellText.health("health.tooltip \(String(localized: title)) \(String(localized: help))")
    }

    /// Each shape differs, so the phrase reads without colour.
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
}

/// How the old words map onto the phrases, and the counts. decisions/pp-01-health-words.md holds the table.
public enum HealthWords {
    /// "3 need a look": the count form, for badges, headers and VoiceOver. Never "problems" or "needs you".
    public static func count(_ n: Int) -> LocalizedStringResource {
        ShellText.health("health.count.need_a_look \(n)")
    }

    /// A phrase followed by what kind of thing it is, for the developer register ("Needs a look · Conflict").
    public static func title(_ phrase: HealthPhrase, kind: LocalizedStringResource) -> LocalizedStringResource {
        ShellText.health("health.with_kind \(String(localized: phrase.title)) \(String(localized: kind))")
    }

    /// A document or system's freshness band. Freshness "Stale" is much of what it cites changing: a person should
    /// decide, so it needs a look; "Drifting" is some of it changing. The band "unknown" is "not checked yet".
    public static func phrase(freshness band: DSFreshnessBand) -> HealthPhrase {
        HealthPhrase(band.phrase)
    }

    /// A document's one health line: freshness, worsened by a seal that says the evidence is broken or doubted or
    /// that its claims changed since checked. A seal that is merely "never verified" adds nothing (freshness
    /// already says whether Plumb has checked it); "not checked yet" is never rounded up.
    public static func phrase(freshness band: DSFreshnessBand, validity: DSValidity?) -> HealthPhrase {
        HealthPhrase(.combined(freshness: band, validity: validity))
    }

    /// A repository's state: its health first, then what its index is doing. Paused, lost access, folder missing
    /// and no documents are not health claims, so they return nil and keep their own words.
    public static func phrase(repoHealth health: RepoHealth, state: RepoState) -> HealthPhrase? {
        switch health {
        case .needsYou: return .needsALook
        case .drifting: return .mayBeOutOfDate
        case .paused, .lostAccess: return nil
        default: break
        }
        switch state {
        case .indexing: return .checking
        case .stale: return .mayBeOutOfDate
        case .missing, .paused, .empty, .needsUpgrade, .newerVersion: return nil
        default: return .upToDate
        }
    }

    /// A Today source of truth.
    public static func phrase(source: SourceHealthPresentation) -> HealthPhrase {
        switch source {
        case .ok: .upToDate
        case .drifting: .mayBeOutOfDate
        case .competing, .conflict: .needsALook
        case .unknown: .notCheckedYet
        }
    }

    /// The words beside a repository's name: "3 need a look" when items wait and the state is "Needs a look" (the count
    /// says why, so no bare number sits beside it), else the state word.
    public static func repoWord(word: LocalizedStringResource, phrase: HealthPhrase?, needs: Int) -> LocalizedStringResource {
        needs > 0 && phrase == .needsALook ? count(needs) : word
    }

    /// A repository's VoiceOver label: "name, state" and, when items wait, how many ("name, state, 3 need a look").
    /// When the state already is "Needs a look" the count stands in for it, so it is not said twice.
    public static func repoLabel(name: String, word: LocalizedStringResource, phrase: HealthPhrase?, needs: Int) -> LocalizedStringResource {
        guard needs > 0 else { return ShellText.sidebar("sidebar.a11y.repo \(name) \(String(localized: word))") }
        let count = String(localized: count(needs))
        if phrase == .needsALook { return ShellText.sidebar("sidebar.a11y.repo \(name) \(count)") }
        return ShellText.sidebar("sidebar.a11y.repo_needs \(name) \(String(localized: word)) \(count)")
    }
}

/// A phrase as its symbol and, unless `showsText` is false, its words. The tooltip says what it means and what to
/// do; VoiceOver reads the phrase with the same explanation as its hint.
public struct HealthLabel: View {
    public let phrase: HealthPhrase
    public let showsText: Bool

    public init(_ phrase: HealthPhrase, showsText: Bool = true) {
        self.phrase = phrase
        self.showsText = showsText
    }

    public var body: some View {
        HStack(spacing: 4) {
            Image(systemName: phrase.symbol).foregroundStyle(phrase.tint).imageScale(.small)
            if showsText { Text(phrase.title) }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(phrase.title))
        .accessibilityHint(Text(phrase.help))
        .help(Text(phrase.tooltip))
    }
}
