import Foundation
import PlumbClient
import PlumbDesign
import PlumbRender

/// Pure functions from wire values and model state to the Today view data. The only place Today's generated types
/// become component values; the `TodayModel` and `TriageController` extensions below read their state and call these.
public enum TodayViewDataBuilder {
    /// What the model decides about display, passed in so the functions stay pure.
    public struct Context: Sendable, Hashable {
        /// AI available and ⇧⌘H on: hypothesis lines and "Thinking…" exist only then.
        public var hypothesesVisible: Bool
        /// Items striking through after a judgment.
        public var resolving: Set<String>

        public init(hypothesesVisible: Bool, resolving: Set<String> = []) {
            self.hypothesesVisible = hypothesesVisible
            self.resolving = resolving
        }
    }

    // MARK: Values

    public static func evidence(_ line: EvidenceLine) -> EvidenceLineData {
        EvidenceLineData(basis: DSBasis(line.basis), text: line.text)
    }

    public static func document(_ ref: DocRef) -> DocumentData {
        DocumentData(docUID: ref.docUID, path: ref.path, title: ref.title, authority: ref.authority.flatMap { DSAuthority($0) })
    }

    public static func hypothesis(_ line: HypothesisLine?, context: Context) -> HypothesisData? {
        guard context.hypothesesVisible, let line else { return nil }
        return HypothesisData(text: line.text, model: line.model, promptVersion: line.promptVersion, generatedAt: line.generatedAt)
    }

    public static func peek(_ excerpt: PeekExcerpt) -> PeekData {
        let highlight = excerpt.highlight.flatMap { range in
            range.end >= range.start ? Int(range.start) ... Int(range.end) : nil
        }
        return PeekData(label: excerpt.label, path: excerpt.path, startLine: Int(excerpt.startLine), lines: excerpt.lines, highlight: highlight)
    }

    /// The actions in the given order, each known one with its title and keycap; unknown ones are dropped.
    public static func actions(_ actions: [TodayAction]) -> [TodayActionData] {
        actions.compactMap { action in
            guard let kind = TodayActionKind(action), let title = TriageActionText.title(action) else { return nil }
            return TodayActionData(kind: kind, title: title, keycap: kind.keycap, help: TriageActionText.help(action))
        }
    }

    // MARK: Rows

    public static func row(_ item: TodayItem, role: TodayRowData.Role = .ungrouped, context: Context) -> TodayRowData {
        TodayRowData(
            id: item.itemID,
            kind: TodayItemKindPresentation(item.kind),
            role: role,
            repoName: item.repoName,
            title: item.title,
            subject: item.subjectText ?? item.subject?.path,
            document: item.subject.map(document),
            severity: item.severity.map { DSSeverity($0) },
            label: item.label,
            strongestEvidence: item.strongestEvidence.map(evidence),
            createdAt: item.createdAt,
            isUnread: item.unread,
            isResolving: context.resolving.contains(item.itemID),
            isThinking: context.hypothesesVisible && item.aiPending
        )
    }

    public static func row(_ row: TodayRow, context: Context) -> TodayRowData {
        let role: TodayRowData.Role = switch row.role {
        case let .groupHeader(childCount): .groupHeader(childCount: childCount)
        case let .groupChild(headerID): .groupChild(headerID: headerID)
        case .ungrouped: .ungrouped
        }
        return Self.row(row.item, role: role, context: context)
    }

    public static func rows(_ rows: [TodayRow], context: Context) -> [TodayRowData] {
        rows.map { row($0, context: context) }
    }

    // MARK: Cards

    /// A card with its layers. `detail` is findings.get's answer once loaded: then layer 2 shows its description,
    /// state, evidence and AI line, and layer 3 its peeks; before that the item's own lines.
    public static func card(
        _ item: TodayItem,
        role: TodayRowData.Role = .ungrouped,
        layer: TriageLayer,
        actions offered: [TodayAction],
        detail: FindingDetail?,
        showsKeycaps: Bool,
        context: Context
    ) -> TodayCardData {
        let evidenceLines = detail?.evidence ?? item.evidence
        let peeks = detail.map(\.peeks).flatMap { $0.isEmpty ? nil : $0 } ?? item.peeks
        let suggestion = (detail?.suggestion ?? item.suggestion).map { EvidenceLineData(basis: DSBasis($0.basis), text: $0.text) }
        return TodayCardData(
            row: row(item, role: role, context: context),
            layer: layer,
            suggestion: suggestion,
            phone: item.phone.map { PhoneRequestData(device: $0.device, text: $0.text) },
            detail: detail?.description,
            findingState: detail.map { FindingCardState($0.finding.state) },
            evidence: evidenceLines.map(evidence),
            hypothesis: hypothesis(detail?.hypothesis ?? item.hypothesis, context: context),
            peeks: peeks.map(peek),
            actions: actions(offered),
            showsKeycaps: showsKeycaps
        )
    }

    // MARK: Header, banners, overview

    public static func chips(_ chips: TodayChips?, selected: [TodayChip]) -> [TodayChipData] {
        guard let chips else { return [] }
        return TodayChipKind.allCases.map { kind in
            let count: Int64 = switch kind {
            case .sessions: chips.sessions
            case .findings: chips.findings
            case .newDocs: chips.newDocs
            case .proposals: chips.proposals
            case .conflicts: chips.conflicts
            }
            return TodayChipData(kind: kind, count: Int(count), isSelected: selected.contains(kind.wire))
        }
    }

    public static func banner(_ quiet: QuietStart, text: LocalizedStringResource) -> QuietStartBannerData {
        QuietStartBannerData(
            repoID: quiet.repoID,
            repoName: quiet.repoName,
            day: Int(quiet.day),
            days: Int(quiet.days),
            heldCount: Int(quiet.heldCount),
            isOver: quiet.ended ?? false,
            text: text
        )
    }

    public static func overview(_ overview: TodayOverview) -> OverviewData {
        OverviewData(
            sourcesOfTruth: overview.sourcesOfTruth.map {
                OverviewData.Source(area: $0.area, document: $0.doc.map(document), health: SourceHealthPresentation($0.health), detail: $0.detail)
            },
            knowledgeChanges: overview.knowledgeChanges.map {
                OverviewData.KnowledgeChange(at: $0.at, document: document($0.doc), line: EvidenceLineData(basis: DSBasis($0.basis), text: $0.text))
            },
            systems: overview.systems.map {
                OverviewData.System(name: $0.system, coverage: $0.coverage, freshness: DSFreshnessBand($0.freshness))
            }
        )
    }
}

// MARK: From the models

public extension TodayModel {
    var viewDataContext: TodayViewDataBuilder.Context {
        TodayViewDataBuilder.Context(hypothesesVisible: hypothesesVisible, resolving: resolving)
    }

    /// NEEDS YOU as rows, in display order.
    var rowData: [TodayRowData] {
        TodayViewDataBuilder.rows(rows, context: viewDataContext)
    }

    func headlineData(locale: Locale = .current, timeZone: TimeZone = .current) -> HeadlineData {
        HeadlineData(
            dateLine: dateLine(locale: locale, timeZone: timeZone),
            headline: headline,
            overnight: overnight,
            sinceAway: sinceAwayParagraph,
            progressStart: progressStart,
            progressRemaining: progress,
            progressText: progressText,
            chips: TodayViewDataBuilder.chips(chips, selected: selectedChips),
            aiFootnote: aiFootnote,
            isStale: isStale
        )
    }

    /// The quiet-start banners (days 1-6) followed by the day-7 lines not yet shown.
    var quietStartBannerData: [QuietStartBannerData] {
        quietStartBanners.map { TodayViewDataBuilder.banner($0, text: bannerText($0)) }
            + quietStartOverLines.map { TodayViewDataBuilder.banner($0, text: overText($0)) }
    }

    /// Nil unless NEEDS YOU is empty and the daemon sent the modules.
    var overviewData: OverviewData? {
        overview.map(TodayViewDataBuilder.overview)
    }
}

public extension TriageController {
    /// The card of one NEEDS YOU row: its layer, the actions this client can carry out, the loaded findings.get
    /// answer and whether keycaps show.
    func cardData(for row: TodayRow) -> TodayCardData {
        let detail = row.item.findingID.flatMap { details[$0] }
        return TodayViewDataBuilder.card(
            row.item,
            role: TodayViewDataBuilder.row(row, context: model.viewDataContext).role,
            layer: layer(of: row.id),
            actions: actions(for: row.item),
            detail: detail,
            showsKeycaps: showsKeycaps(for: row.id),
            context: model.viewDataContext
        )
    }
}
