import PlumbDesign
import SwiftUI

/// The kind glyph of a TodayItem in a tile (APP_DESIGN 5.7.9): the DS tile geometry of `DSGlyphTile` with one symbol
/// per item kind.
struct TodayKindTile: View {
    private static let tileSide: CGFloat = 20
    @Environment(\.colorScheme) private var colorScheme
    let kind: TodayItemKindPresentation

    var body: some View {
        let family = kind.family
        RoundedRectangle(cornerRadius: DS.Radius.xs + 1)
            .fill(family.tint.opacity(colorScheme == .dark ? 0.18 : 0.12))
            .frame(width: Self.tileSide, height: Self.tileSide)
            .overlay { kind.symbol.image.font(Font.ds.caption).foregroundStyle(family.tint) }
            .accessibilityHidden(true)
    }
}

/// Every string of a row that does not depend on the clock, built once when the card is built (the card memo keeps it
/// with the card), so reading it does no localisation lookups. The age is the one
/// part that moves; it is looked up per age bucket (`TodayAge`) and placed into the spoken sentence by `spoken(age:)`.
struct TodayRowTexts: Equatable, Sendable {
    /// At most three quick actions are visible; the rest are swipes.
    static let maxVisibleActions = 3

    /// One visible quick action with its tooltip.
    struct Quick: Identifiable, Equatable, Sendable {
        var action: TodayActionData
        var help: String
        var id: TodayActionKind { action.id }
    }

    /// "by Claude Code".
    var by: String?
    var quick: [Quick]
    /// The spoken sentence before and after the age ("Finding, Possible duplicate, in orbit-api, unread, ..." and
    /// "by Claude Code, ..."), each already joined and empty when nothing is in it.
    private var spokenHead: String
    private var spokenTail: String

    init(
        row: TodayRowData, actor: String?, suggestion: EvidenceLineData?, actions: [TodayActionData],
        register: WordRegister = PageNames.currentRegister
    ) {
        func text(_ resource: LocalizedStringResource) -> String {
            TodayComponentText.string(resource)
        }
        let by = actor.map { text(ShellText.component("todaycomp.row.by \($0)")) }
        self.by = by
        quick = actions.filter { $0.kind != .done && $0.kind != .snooze }
            .prefix(Self.maxVisibleActions)
            .map { Quick(action: $0, help: $0.help.map { String(localized: $0) } ?? "") }
        spokenHead = TodayComponentText.sentence([
            row.kind.word(register: register),
            row.title,
            text(ShellText.component("todaycomp.row.a11y.repo \(row.repoName)")),
            row.isUnread ? text(ShellText.component("todaycomp.row.unread")) : nil,
            row.severity.map { text(ShellText.component("todaycomp.row.a11y.severity \($0.word.lowercased())")) },
            row.label,
        ])
        spokenTail = TodayComponentText.sentence([
            by,
            row.isThinking ? text(ShellText.component("todaycomp.row.thinking")) : nil,
            suggestion.map { text(ShellText.component("todaycomp.row.a11y.suggestion \($0.text)")) },
            row.strongestEvidence.map { text(ShellText.component("todaycomp.row.a11y.signal \($0.text)")) },
            row.isResolving ? text(ShellText.component("todaycomp.row.resolving")) : nil,
        ])
    }

    /// "Finding, Possible duplicate, in orbit-api, unread, high severity, 3 hours ago, by Claude Code, ..."
    func spoken(age: TodayAge) -> String {
        TodayComponentText.sentence([spokenHead, age.spoken, spokenTail])
    }
}

/// The VoiceOver sentence of a row, with typed arguments (counts and ages are numbers, never pre-formatted text).
enum TodayItemSpeech {
    static func sentence(row: TodayRowData, actor: String?, suggestion: EvidenceLineData?, now: Date) -> String {
        TodayRowTexts(row: row, actor: actor, suggestion: suggestion, actions: [])
            .spoken(age: TodayAge(from: row.createdAt, to: now))
    }
}
