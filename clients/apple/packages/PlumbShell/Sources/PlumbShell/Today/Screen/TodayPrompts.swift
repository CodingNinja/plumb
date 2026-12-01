import PlumbDesign
import SwiftUI

/// The E reason field (optional reason, ↩ saves, Escape cancels). While it is open the triage keys are inert.
struct ReasonPromptSheet: View {
    @Bindable var triage: TriageController
    @FocusState private var fieldFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(ShellText.screen("screen.prompt.reason.title")).font(Font.ds.title2).accessibilityAddTraits(.isHeader)
            TextField(
                text: Binding(get: { triage.reasonPrompt?.reason ?? "" }, set: { triage.reasonPrompt?.reason = $0 }),
                axis: .vertical
            ) {
                Text(ReasonPrompt.placeholder)
            }
            .lineLimit(1 ... 4)
            .textFieldStyle(.roundedBorder)
            .onSubmit { triage.saveReason() }
            .focused($fieldFocused)
            .onAppear { fieldFocused = true }
            HStack {
                Spacer()
                Button { triage.cancelReason() } label: { Text(ShellText.screen("screen.prompt.cancel")) }
                    .keyboardShortcut(.cancelAction)
                Button { triage.saveReason() } label: { Text(ShellText.screen("screen.prompt.save")) }
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(DS.Space.l)
        .frame(width: 380)
    }
}

/// One line of feedback under the cards (a conflict, a failure, "fix prompt copied", an expired undo) with a close
/// button. Static text; no timer.
struct TodayNoticeLine: View {
    let text: LocalizedStringResource
    let dismiss: () -> Void
    /// Set when the notice offers Try Again (a decision that could not be saved).
    var retry: (@MainActor () -> Void)?

    var body: some View {
        HStack(spacing: DS.Space.s) {
            Text(text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
            if let retry {
                Button(action: retry) {
                    Text(ShellText.screen("screen.error.retry")).font(Font.ds.callout).foregroundStyle(Color.ds.accent)
                }
                .buttonStyle(.plain)
                .dsFocusRing(cornerRadius: DS.Radius.xs)
                .help(Text(ShellText.screen("screen.judgment.retry_help")))
            }
            Button(action: dismiss) {
                Image(systemName: "xmark").font(Font.ds.badge).foregroundStyle(Color.ds.labelSecondary)
            }
            .buttonStyle(.plain)
            .dsFocusRing(cornerRadius: DS.Radius.xs)
            .accessibilityLabel(Text(ShellText.screen("screen.prompt.dismiss_notice")))
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
        .background(Color.ds.bgRaised, in: RoundedRectangle(cornerRadius: DS.Radius.m))
        .overlay { RoundedRectangle(cornerRadius: DS.Radius.m).strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline) }
        // Contain, never combine: the close button and Try Again stay reachable by VoiceOver.
        .accessibilityElement(children: .contain)
    }
}
