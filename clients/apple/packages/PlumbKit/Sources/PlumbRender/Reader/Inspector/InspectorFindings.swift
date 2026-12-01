import PlumbClient
import PlumbDesign
import SwiftUI

/// What the Findings tab can ask for. `available` are the judgments the session offers for a read finding.
struct InspectorFindingActions {
    var open: ((FindingRow) -> Void)?
    var copyFixPrompt: ((FindingRow) -> Void)?
    /// Still true / It's wrong now / Describes v1, for a finding whose detail was read.
    var judge: ((ReaderFindingAction, FindingRow) -> Void)?
    var select: (FindingRow) -> Void = { _ in }
}

/// The Findings tab: FindingCards, dismissed ones behind "Show n dismissed". Selecting a card reads the finding in
/// full and offers the session's judgments under it.
struct InspectorFindingsView: View {
    private let reading = ReaderWordingReading()
    let state: InspectorListState<FindingRow>
    var details: [String: FindingDetail] = [:]
    var selectedID: String?
    var available: [ReaderFindingAction] = []
    var actions = InspectorFindingActions()
    let now: Date
    let loadMore: () -> Void
    let retry: () -> Void
    @State private var showsDismissed = false

    var body: some View {
        switch state.phase {
        case .loading:
            InspectorCaption(reading.wording.findingsLoading)
        case let .failed(error):
            InspectorFailure(error: error, retry: retry)
        case .loaded:
            if cards.isEmpty {
                InspectorEmpty(
                    symbol: DS.Symbol.Sidebar.findings,
                    title: reading.wording.findingsEmptyTitle,
                    message: InspectorText.string("findings.empty.message", "Nothing in this document needs attention right now.")
                )
            } else {
                list
            }
        }
    }

    private struct Card: Identifiable {
        var row: FindingRow
        var model: FindingCardModel
        var id: String { row.findingID }
    }

    /// Cards that can be drawn: an AI finding with no evidence is never shown.
    private var cards: [Card] {
        state.items.compactMap { row in
            let model = FindingCardModel(row: row, detail: details[row.findingID])
            return model.isRenderable ? Card(row: row, model: model) : nil
        }
    }

    private var list: some View {
        let all = cards
        let active = all.filter { !$0.model.state.isDismissedKind }
        let dismissed = all.filter { $0.model.state.isDismissedKind }
        return VStack(alignment: .leading, spacing: DS.Space.s) {
            ForEach(active) { card in cardView(card) }
            if !dismissed.isEmpty {
                DismissedFindingsToggle(count: dismissed.count, isShown: $showsDismissed)
                if showsDismissed {
                    ForEach(dismissed) { card in cardView(card) }
                }
            }
            if state.hasMore {
                InspectorMoreFooter(isLoading: state.isLoadingMore, loadMore: loadMore)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func cardView(_ card: Card) -> some View {
        let row = card.row
        let chosen = selectedID == row.findingID
        return VStack(alignment: .leading, spacing: DS.Space.xs) {
            FindingCard(
                card.model,
                now: now,
                actions: FindingCardActions(
                    open: actions.open.map { open in { open(row) } },
                    copyFixPrompt: actions.copyFixPrompt.map { copy in { copy(row) } }
                ),
                isExpanded: chosen
            )
            .fixedSize(horizontal: false, vertical: true)
            .contentShape(Rectangle())
            .onTapGesture { actions.select(row) }
            // Tab reaches the card, Space or Return chooses it, and VoiceOver announces a button that can be pressed.
            .focusable()
            .onKeyPress(.space) { actions.select(row); return .handled }
            .onKeyPress(.return) { actions.select(row); return .handled }
            .accessibilityAddTraits(.isButton)
            .accessibilityAddTraits(chosen ? .isSelected : [])
            .accessibilityHint(Text(verbatim: InspectorText.string(chosen ? "finding.card.hint.selected" : "finding.card.hint", "Shows where this is in the document.")))
            .accessibilityAction { actions.select(row) }
            if chosen, let judge = actions.judge, !available.isEmpty {
                HStack(spacing: DS.Space.s) {
                    ForEach(available, id: \.self) { action in
                        Button(action.localizedTitle) { judge(action, row) }
                            .inspectorLinkStyle().font(Font.ds.callout)
                    }
                }
                .padding(.leading, DS.Space.xs)
            }
        }
    }
}
