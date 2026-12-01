import PlumbClient
import PlumbDesign
import SwiftUI

/// A proposal as a Today card (M-13): what the agent suggests, which document it is about, and the choices right on the
/// card: Apply Change (or Accept), Reject… and Decide Later, with the Undo sentence from the review after Apply. The
/// actions are the review model's, so the card and the review sheet say the same thing. Works in All repositories: the
/// model is the one of the item's own repository.
struct ProposalTodayCard: View {
    let itemID: String
    let title: String
    let place: String
    let models: TodayProposalModels
    /// Opens the item on its own page (the card's click), where the change itself can be read.
    var open: () -> Void = {}

    var body: some View {
        if let repoID = TodayProposalModels.repoID(ofItem: itemID), let proposalID = TodayProposalModels.proposalID(ofItem: itemID) {
            Inner(model: models.model(for: repoID), proposalID: proposalID, title: title, place: place, open: open)
        }
    }

    private struct Inner: View {
        @Bindable var model: ProposalReviewModel
        let proposalID: String
        let title: String
        let place: String
        let open: () -> Void

        private var proposal: Proposal? { model.details[proposalID] ?? model.proposals.first { $0.proposalID == proposalID } }
        private var isWorking: Bool { model.isWorking(proposalID) }

        var body: some View {
            VStack(alignment: .leading, spacing: DS.Space.s) {
                Button(action: open) {
                    VStack(alignment: .leading, spacing: DS.Space.xs) {
                        Text(verbatim: headerLine).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                        Text(verbatim: proposal?.title ?? title).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
                            .multilineTextAlignment(.leading).lineLimit(3)
                        Text(verbatim: proposal?.path ?? place).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                            .lineLimit(1).truncationMode(.middle)
                        if let rationale = proposal?.rationale, !rationale.isEmpty {
                            Text(verbatim: rationale).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).lineLimit(3)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .dsFocusRing(cornerRadius: DS.Radius.xs)
                .help(Text(TodayCardText.string("card.proposal.help")))
                actionRow
                outcomeLine
            }
            .padding(DS.Space.m)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous))
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(verbatim: TodayCardText.format("card.proposal.a11y", proposal?.title ?? title)))
            .accessibilityIdentifier("today.proposal.card")
            .task { await model.load() }
            .task(id: proposalID) { await model.loadDetail(proposalID) }
            .sheet(item: $model.rejectDraft) { _ in ProposalRejectSheet(model: model) }
        }

        private var headerLine: String {
            if let name = proposal?.clientName, !name.isEmpty { return TodayCardText.format("card.proposal.from", name) }
            return TodayCardText.string("card.proposal.kind")
        }

        @ViewBuilder private var actionRow: some View {
            if let proposal {
                HStack(spacing: DS.Space.s) {
                    if proposal.kind == .change {
                        Button(ProposalText.apply) { run { await model.apply() } }
                            .disabled(!proposal.canApply || isWorking)
                            .help(proposal.canApply ? ProposalText.applyHelp(proposal.path ?? "") : ProposalText.applyUnavailableHelp)
                    } else {
                        Button(ProposalText.accept) { run { await model.accept() } }
                            .disabled(!proposal.canAccept || isWorking)
                            .help(ProposalText.acceptHelp(proposal.kind))
                    }
                    Button(ProposalText.reject) { select(); model.beginReject() }
                        .disabled(isWorking).help(ProposalText.rejectHelp)
                    Button(ProposalText.later) { run { await model.decideLater() } }
                        .disabled(isWorking || proposal.status == .deferred).help(ProposalText.laterHelp)
                    Spacer(minLength: 0)
                    if isWorking { ProgressView().controlSize(.small) }
                }
            } else if model.phase == .loading || model.phase == .idle {
                Text(verbatim: TodayCardText.string("card.proposal.loading")).font(Font.ds.callout).foregroundStyle(Color.ds.labelTertiary)
            } else if model.phase == .ready {
                Text(verbatim: TodayCardText.string("card.proposal.gone")).font(Font.ds.callout).foregroundStyle(Color.ds.labelTertiary)
            }
        }

        @ViewBuilder private var outcomeLine: some View {
            if let outcome = model.outcome, model.selectedID == proposalID || model.lastApplied?.id == proposalID {
                HStack(spacing: DS.Space.s) {
                    Image(systemName: outcome.isFailure ? "exclamationmark.triangle" : "checkmark.circle")
                        .foregroundStyle(outcome.isFailure ? Color.ds.signalWatch : Color.ds.signalOk).accessibilityHidden(true)
                    Text(verbatim: outcome.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 0)
                    if outcome.canRetry { Button(ProposalText.tryAgain) { Task { await model.retry() } } }
                    if outcome.canUndo, model.canUndoLast {
                        Button(ProposalText.undo) { Task { await model.undoLast() } }.help(ProposalText.undoHelp)
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }

        private func select() { model.selectedID = proposalID }

        private func run(_ action: @escaping @MainActor () async -> Void) {
            select()
            Task { await action() }
        }
    }
}
