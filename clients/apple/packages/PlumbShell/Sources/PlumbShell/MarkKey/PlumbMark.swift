import PlumbClient
import PlumbDesign
import SwiftUI

/// The one registry of marks (ui-02): every glyph a page draws that needs explaining, with its short meaning and the
/// sentence its tooltip says. The key ("What the marks mean") reads only this, and the words come from the same
/// sources the pages use (`HealthPhrase`, PlumbDesign's signal words, the Timeline and Folder words), so the key can
/// never say something the page does not. To add a mark: add a case, give it a glyph, a title and a tooltip, and list
/// it in `MarkKeyPage`.
public enum PlumbMark: Hashable, Sendable, Identifiable {
    /// The shared health words ("Needs a look") with their symbol.
    case health(HealthPhrase)
    /// The coloured dot beside a system's name.
    case freshness(DSFreshnessBand)
    /// The seal at the corner of a document card.
    case seal(DSValidity)
    case severity(DSSeverity)
    /// How Plumb knows something (observed, inferred, a guess ...).
    case basis(DSBasis)
    /// The label that says how much to trust a document ("Working notes", "Superseded").
    case authority(DSAuthority)
    case timelineCommit
    case timelineNoticed
    case change(CommitChange)
    /// A file kind on the folder page ("document", "source", "config", "asset").
    case fileKind(String)
    case importMissing
    case fixedPath
    case problemsCount

    public var id: String {
        switch self {
        case let .health(phrase): "health.\(phrase.rawValue)"
        case let .freshness(band): "freshness.\(band.rawValue)"
        case let .seal(state): "seal.\(state.rawValue)"
        case let .severity(severity): "severity.\(severity.rawValue)"
        case let .basis(basis): "basis.\(basis.rawValue)"
        case let .authority(authority): "authority.\(authority.rawValue)"
        case .timelineCommit: "timeline.commit"
        case .timelineNoticed: "timeline.noticed"
        case let .change(change): "change.\(change.rawValue)"
        case let .fileKind(kind): "fileKind.\(kind)"
        case .importMissing: "agents.importMissing"
        case .fixedPath: "agents.fixedPath"
        case .problemsCount: "agents.problems"
        }
    }

    /// The meaning in a few plain words, shown beside the glyph and read by VoiceOver.
    @MainActor public var title: String { words.title }

    /// What it means and what to do: the tooltip and the hint VoiceOver adds.
    @MainActor public var tooltip: String { words.tooltip }

    /// The key's tooltip: the title, then the sentence (once, when the sentence already starts with the title).
    @MainActor var keyTooltip: String { words.keyTooltip }

    /// A mark's words, looked up once per mark. The page header measures the key several times per layout pass (each
    /// width it might fit in), and a localized lookup each time kept the main thread busy for seconds opening a page
    /// (pf-10, design/perf/app-pf-10.md). The words depend only on the app's language, which is fixed while it runs.
    struct Words {
        let title: String
        let tooltip: String
        let keyTooltip: String
    }

    @MainActor private static var resolved: [PlumbMark: Words] = [:]

    @MainActor private var words: Words {
        if let words = Self.resolved[self] { return words }
        let title = resolvedTitle
        let tooltip = resolvedTooltip
        let words = Words(title: title, tooltip: tooltip, keyTooltip: tooltip.hasPrefix(title) ? tooltip : title + ". " + tooltip)
        Self.resolved[self] = words
        return words
    }

    @MainActor private var resolvedTitle: String {
        switch self {
        case let .health(phrase): String(localized: phrase.title)
        case let .freshness(band): HealthPhrase(band.phrase).titleString
        case let .seal(state): state.shortWord
        case let .severity(severity): severity.word
        case let .basis(basis): basis.keyWord
        case let .authority(authority): authority.keyWord
        case .timelineCommit: ShellText.markKeyString("markkey.timeline.commit")
        case .timelineNoticed: ShellText.markKeyString("markkey.timeline.noticed")
        case let .change(change): String(localized: TimelineLineRow.label(change)).localizedCapitalized
        case let .fileKind(kind): FolderFileKind.words(kind)
        case .importMissing: ShellText.markKeyString("markkey.agents.importMissing")
        case .fixedPath: ShellText.markKeyString("markkey.agents.fixedPath")
        case .problemsCount: ShellText.markKeyString("markkey.agents.problems")
        }
    }

    @MainActor private var resolvedTooltip: String {
        switch self {
        case let .health(phrase): String(localized: phrase.help)
        case let .freshness(band): HealthPhrase(band.phrase).helpString
        case let .seal(state): state.help
        case let .severity(severity): severity.help
        case let .basis(basis): basis.keyHelp
        case let .authority(authority): Self.authorityHelp(authority)
        case .timelineCommit: ShellTooltip.timelineCommit
        case .timelineNoticed: ShellTooltip.timelineOther
        case let .change(change): Self.changeHelp(change)
        case let .fileKind(kind): Self.fileKindHelp(kind)
        case .importMissing: ShellText.markKeyString("markkey.agents.importMissing.help")
        case .fixedPath: ShellText.markKeyString("markkey.agents.fixedPath.help")
        case .problemsCount: ShellText.markKeyString("markkey.agents.problems.help")
        }
    }

    /// The glyph, drawn by the same view or symbol the page uses. Hidden from VoiceOver: the entry carries the words.
    @MainActor @ViewBuilder public var glyph: some View {
        switch self {
        case let .health(phrase):
            Image(systemName: phrase.symbol).foregroundStyle(phrase.tint).accessibilityHidden(true)
        case let .freshness(band):
            FreshnessDot(band).frame(width: 14, height: 14).accessibilityHidden(true)
        case let .seal(state):
            ValidityMark(state).accessibilityHidden(true)
        case let .severity(severity):
            SeverityGlyph(severity).accessibilityHidden(true)
        case let .basis(basis):
            DSBasisMark(basis).accessibilityHidden(true)
        case let .authority(authority):
            Self.authorityGlyph(authority)
        case .timelineCommit:
            Image(systemName: TimelineLineRow.symbol("commit")).foregroundStyle(.secondary).accessibilityHidden(true)
        case .timelineNoticed:
            Image(systemName: TimelineLineRow.symbol("other")).foregroundStyle(.secondary).accessibilityHidden(true)
        case let .change(change):
            Image(systemName: TimelineLineRow.symbol(change: change)).foregroundStyle(.secondary).accessibilityHidden(true)
        case let .fileKind(kind):
            Image(systemName: FolderFileKind.symbol(kind)).foregroundStyle(.secondary).accessibilityHidden(true)
        case .importMissing:
            Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.ds.signalWatch).accessibilityHidden(true)
        case .fixedPath:
            Image(systemName: "exclamationmark.circle").foregroundStyle(Color.ds.signalWatch).accessibilityHidden(true)
        case .problemsCount:
            Image(systemName: "exclamationmark.triangle").foregroundStyle(Color.ds.signalWatch).accessibilityHidden(true)
        }
    }

    /// The same symbol and colour `DSAuthorityBadge` draws (the badge itself carries its words, the key adds them).
    @MainActor @ViewBuilder private static func authorityGlyph(_ authority: DSAuthority) -> some View {
        let symbol: DS.Symbol.Authority? = switch authority {
        case .sourceOfTruth: .sourceOfTruth
        case .proposal: .proposal
        case .workingNotes: .workingNotes
        case .historical: .historical
        case .superseded: .superseded
        case .contested: .contested
        case .current: nil
        }
        if let symbol {
            let tint: Color = switch authority {
            case .sourceOfTruth: Color.ds.labelPrimary
            case .historical: Color.ds.temporalHistorical
            case .superseded: Color.ds.labelTertiary
            case .contested: Color.ds.signalAct
            default: Color.ds.labelSecondary
            }
            Image(systemName: symbol.name).foregroundStyle(tint).accessibilityHidden(true)
        }
    }

    @MainActor private static func authorityHelp(_ authority: DSAuthority) -> String {
        switch authority {
        case .sourceOfTruth: ShellText.markKeyString("markkey.authority.sourceOfTruth.help")
        case .current: ShellText.markKeyString("markkey.authority.current.help")
        case .proposal: ShellText.markKeyString("markkey.authority.proposal.help")
        case .workingNotes: ShellText.markKeyString("markkey.authority.workingNotes.help")
        case .historical: ShellText.markKeyString("markkey.authority.historical.help")
        case .superseded: ShellText.markKeyString("markkey.authority.superseded.help")
        case .contested: ShellText.markKeyString("markkey.authority.contested.help")
        }
    }

    @MainActor private static func changeHelp(_ change: CommitChange) -> String {
        switch change {
        case .added: ShellText.markKeyString("markkey.change.added.help")
        case .modified: ShellText.markKeyString("markkey.change.modified.help")
        case .renamed: ShellText.markKeyString("markkey.change.renamed.help")
        case .deleted: ShellText.markKeyString("markkey.change.deleted.help")
        default: ShellText.markKeyString("markkey.change.other.help")
        }
    }

    @MainActor private static func fileKindHelp(_ kind: String) -> String {
        switch kind {
        case "source", "test": ShellText.markKeyString("markkey.fileKind.source.help")
        case "config", "manifest": ShellText.markKeyString("markkey.fileKind.config.help")
        case "asset": ShellText.markKeyString("markkey.fileKind.asset.help")
        default: ShellText.markKeyString("markkey.fileKind.document.help")
        }
    }
}

private extension HealthPhrase {
    var titleString: String { String(localized: title) }
    var helpString: String { String(localized: help) }
}
