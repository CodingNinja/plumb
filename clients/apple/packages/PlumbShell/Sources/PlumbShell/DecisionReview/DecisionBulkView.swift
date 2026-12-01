import PlumbDesign
import SwiftUI

/// What the right side shows while several decisions are selected: how many, and the three things to do with all of
/// them (accept the agent's picks, reject with one reason, set aside). Files are never changed from here.
struct DecisionBulkView: View {
    let count: Int
    let isWorking: Bool
    let acceptPicks: () -> Void
    let reject: () -> Void
    let later: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: DecisionText.selected(count)).font(Font.ds.title3).foregroundStyle(Color.ds.labelPrimary)
                .accessibilityAddTraits(.isHeader)
            Text(verbatim: DecisionText.bulkBody).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: DS.Space.s) {
                Button(DecisionText.bulkAccept, action: acceptPicks)
                    .disabled(isWorking).help(Text(verbatim: DecisionText.bulkAcceptHelp))
                Button(DecisionText.bulkReject, action: reject)
                    .disabled(isWorking).help(Text(verbatim: DecisionText.bulkRejectHelp))
                Button(DecisionText.bulkLater, action: later)
                    .disabled(isWorking).help(Text(verbatim: DecisionText.bulkLaterHelp))
                if isWorking { ProgressView().controlSize(.small) }
            }
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.ds.bgRaised)
        .clipShape(RoundedRectangle(cornerRadius: DS.Radius.l, style: .continuous))
        .accessibilityIdentifier("decision.bulk")
    }
}

/// One reason for every rejected decision in the selection.
struct DecisionBulkRejectSheet: View {
    @Binding var reason: String
    let confirm: () -> Void
    let cancel: () -> Void
    @FocusState private var focused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: DecisionText.bulkRejectTitle).font(Font.ds.headline)
            TextField(DecisionText.bulkRejectPrompt, text: $reason, axis: .vertical)
                .lineLimit(1...4)
                .textFieldStyle(.roundedBorder)
                .focused($focused)
                .onSubmit(confirm)
            HStack {
                Spacer()
                Button(DecisionText.cancel, action: cancel).keyboardShortcut(.cancelAction)
                Button(DecisionText.bulkRejectConfirm, action: confirm)
                    .keyboardShortcut(.defaultAction)
                    .disabled(reason.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .padding(DS.Space.l)
        .frame(width: 420)
        .onAppear { focused = true }
    }
}
