import PlumbClient
import PlumbDesign
import SwiftUI

/// The loaded finding as the one item view (Components/ItemView, pp-04): the same claim, evidence and three plain
/// choices as Today's focused view, in the same words. What only Findings has (the suggestion, the AI line, "Why?",
/// "Show in document", the less common answers under "More") rides along as fields of the same data.
struct FindingItemView: View {
    @Bindable var model: FindingsModel
    let detail: FindingDetail

    @Environment(\.openSettings) private var openSettings

    private var row: FindingRow { detail.finding }
    private var available: [TodayAction] { model.actions(for: [row]) }

    var body: some View {
        VStack(spacing: 0) {
            itemView
            aiReading
        }
        .id(row.findingID)
    }

    /// What on-device AI makes of a duplicate or contradiction finding, under the item; nothing for other findings.
    @ViewBuilder private var aiReading: some View {
        let judging = model.ai.judging(findingID: row.findingID, ruleID: row.ruleID)
        let fix = available.contains(.fixPrompt) ? model.ai.fixPrompt(findingID: row.findingID) : nil
        if judging != nil || fix != nil {
            Divider()
            ScrollView {
                FindingAIJudgmentView(model: judging, fix: fix)
                    .padding(DS.Space.m)
            }
            .frame(maxHeight: 220)
        }
    }

    private var itemView: some View {
        ItemView(
            data: FindingItemData.make(detail: detail, available: available, model: model),
            actions: ItemViewActions(
                decide: { choice in
                    guard let action = choice.action(in: available) else { return }
                    model.perform(action, extent: .item, on: [row.findingID])
                },
                perform: { kind in
                    if kind == .markDocHistorical {
                        model.markDocumentsHistorical(for: [row.findingID])
                    } else {
                        model.perform(kind.wire, extent: .item, on: [row.findingID])
                    }
                },
                copyForAgent: { model.perform(.fixPrompt, extent: .item, on: [row.findingID]) },
                showDocument: {
                    if let request = model.openRequest(for: row) { model.documentOpening?(request) }
                },
                toggleWhy: { model.showWhy() },
                showCheck: {
                    ChecksSelection.show(ruleID: row.ruleID, opening: { openSettings() })
                }
            ),
            showsShortcuts: false
        )
    }
}

/// Builds the item view's content from one finding. Pure, so it can be tested without a view.
enum FindingItemData {
    @MainActor
    static func make(detail: FindingDetail, available: [TodayAction], model: FindingsModel) -> ItemViewData {
        let row = detail.finding
        let decisions = ItemChoice.decisions(available: available)
        let used = Set(ItemChoice.allCases.compactMap { $0.action(in: available) })
        // The rest of the judgments the Judge menu offers (Mark intentional, Back to possible, ...), under "More".
        var more = TodayViewDataBuilder.actions(available.filter { !used.contains($0) && $0 != .fixPrompt })
        if let doc = row.subject, doc.authority != .historical,
           let title = TriageActionText.title(.markDocHistorical) {
            more.append(TodayActionData(kind: .markDocHistorical, title: title, keycap: nil, help: TriageActionText.help(.markDocHistorical)))
        }
        let health = FindingsWords.health(row.state)
        return ItemViewData(
            id: row.findingID,
            title: row.title,
            severity: DSSeverity(row.severity),
            summary: detail.description.isEmpty ? nil : detail.description,
            place: KnowledgeText.place(path: row.subject?.path, line: row.line),
            authority: row.subject?.authority.flatMap { DSAuthority($0) },
            health: health,
            stateWord: health == nil ? FindingsWords.state(row.state) : nil,
            evidence: detail.evidence.map(TodayViewDataBuilder.evidence),
            peeks: detail.peeks.prefix(4).map(TodayViewDataBuilder.peek),
            suggestion: detail.suggestion.map { ItemSuggestionData(basis: DSBasis($0.basis), text: $0.text) },
            hypothesis: TodayViewDataBuilder.hypothesis(detail.hypothesis, context: .init(hypothesesVisible: true)),
            why: ItemWhyData(lines: whyLines(detail), isExpanded: model.showsWhy, checkRuleID: row.ruleID.isEmpty ? nil : row.ruleID),
            decisions: decisions,
            // A finding with none of the three choices (all taken) still offers what it can.
            otherActions: decisions.isEmpty ? TodayViewDataBuilder.actions(available.filter { $0 != .fixPrompt }) : [],
            moreActions: decisions.isEmpty ? [] : more,
            canCopyForAgent: available.contains(.fixPrompt) && !detail.fixPrompt.isEmpty,
            canShowDocument: model.openRequest(for: row) != nil && model.documentOpening != nil
        )
    }

    /// "Why?": how Plumb came to say this, in plain words: how it knows, which check, from what, and who or what raised it.
    static func whyLines(_ detail: FindingDetail) -> [ItemWhyData.Line] {
        var lines: [ItemWhyData.Line] = []
        func add(_ key: String.LocalizationValue, _ value: String) {
            if !value.isEmpty { lines.append(.init(label: ShellText.findings(key), value: value)) }
        }
        add("findings.why.basis", FindingsWords.basis(detail.derivation.basis))
        add("findings.why.check", KnowledgeText.words(detail.derivation.ruleID.map { $0.replacingOccurrences(of: ".", with: " ") } ?? ""))
        if !detail.derivation.inputs.isEmpty { add("findings.why.inputs", detail.derivation.inputs.joined(separator: ", ")) }
        if let actor = detail.provenance.createdBy?.name { add("findings.why.raisedBy", actor) }
        if let commit = detail.provenance.commit { add("findings.why.commit", String(commit.prefix(7))) }
        if let branch = detail.provenance.branch { add("findings.why.branch", branch) }
        if let model = detail.derivation.model { add("findings.why.model", model) }
        return lines
    }
}
