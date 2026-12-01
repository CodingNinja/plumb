import PlumbClient
import PlumbDesign
import SwiftUI

/// What the receipt card knows about the session's extra detail (tools used, the git check), which the Today item
/// does not carry: it comes from the Agents page's receipt for the same session.
enum TodayReceiptDetail: Equatable {
    case loading
    case ready(AgentSessionReceipt)
    case unavailable
}

/// A finished agent session on Today: what it read, what it changed, what it left out of date, the tools it used and
/// the git check, with Open Agents Page, Copy Summary and Acknowledge. Every mark has text beside it and a tooltip.
struct TodayReceiptCard: View {
    let receipt: SessionReceipt
    let detail: TodayReceiptDetail
    let controller: TodayReceiptController

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: TodayReceiptWords.headline(receipt)).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
            if receipt.docsRead == 0, receipt.docsAdded + receipt.docsChanged == 0 {
                Text(verbatim: TodayReceiptWords.string("receipt.empty")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            } else {
                line(TodayReceiptWords.read(receipt))
                if let changes = TodayReceiptWords.addedChanged(receipt) { line(changes) }
            }
            staleLine
            detailLines
            if let gate = receipt.gate {
                markedLine(TodayReceiptWords.gate(gate), symbol: gate.result == .pass ? "checkmark.circle" : "exclamationmark.triangle", help: gate.summary)
            }
            if !receipt.couldNotVerify.isEmpty {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(verbatim: TodayReceiptWords.string("receipt.unverified.header")).font(Font.ds.callout.weight(.medium))
                    ForEach(receipt.couldNotVerify.prefix(5), id: \.self) { line($0) }
                }
            }
            status
            actions
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(verbatim: TodayReceiptWords.string("receipt.card.a11y")))
        .accessibilityIdentifier("today.receipt.card")
    }

    private func line(_ text: String) -> some View {
        Text(verbatim: text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
    }

    /// The mark and its words together; the tooltip says what it means and VoiceOver reads the same sentence.
    private func markedLine(_ text: String, symbol: String, help: String) -> some View {
        Label { Text(verbatim: text) } icon: { Image(systemName: symbol) }
            .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            .fixedSize(horizontal: false, vertical: true)
            .help(Text(verbatim: help))
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(verbatim: text))
            .accessibilityHint(Text(verbatim: help))
    }

    private var staleLine: some View {
        markedLine(
            TodayReceiptWords.outOfDate(receipt),
            symbol: receipt.staleReadCount == 0 ? "checkmark.circle" : "exclamationmark.triangle",
            help: TodayReceiptWords.outOfDateHelp
        )
        .accessibilityIdentifier("today.receipt.outofdate")
    }

    @ViewBuilder private var detailLines: some View {
        switch detail {
        case .loading:
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                line(TodayReceiptWords.string("receipt.tools.loading"))
            }
        case .unavailable:
            line(TodayReceiptWords.string("receipt.tools.unavailable"))
        case let .ready(agent):
            if let tools = AgentSessionReceiptWords.tools(agent) { line(tools) }
            if let git = AgentSessionReceiptWords.gitCheck(agent) {
                markedLine(git, symbol: agent.gitCheck?.checked == true ? "checkmark.seal" : "exclamationmark.triangle", help: TodayReceiptWords.gitHelp)
                    .accessibilityIdentifier("today.receipt.git")
            }
        }
    }

    @ViewBuilder private var status: some View {
        switch controller.phase {
        case .idle: EmptyView()
        case .copied: line(TodayReceiptWords.string("receipt.state.copied"))
        case .acknowledging: line(TodayReceiptWords.string("receipt.state.acking"))
        case .acknowledged: line(TodayReceiptWords.string("receipt.state.acked"))
        case .failed:
            HStack(spacing: DS.Space.s) {
                line(TodayReceiptWords.string("receipt.state.failed"))
                Button(TodayReceiptWords.string("receipt.state.retry")) { controller.retry() }
            }
        }
    }

    private var actions: some View {
        HStack(spacing: DS.Space.s) {
            ForEach(TodayReceiptAction.allCases, id: \.self) { action in
                Button { controller.perform(action) } label: { Label(action.title, systemImage: action.symbol) }
                    .keyboardShortcut(action.shortcut)
                    .disabled(!controller.isEnabled(action))
                    .help(Text(verbatim: action.help))
                    .accessibilityHint(Text(verbatim: action.help))
            }
        }
    }
}
