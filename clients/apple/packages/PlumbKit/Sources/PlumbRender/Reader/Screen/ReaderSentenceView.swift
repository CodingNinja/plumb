import PlumbDesign
import SwiftUI

/// The header's one sentence, drawn as a quiet margin note: a shape beside the words (so colour is never the only
/// signal), the sentence, and a small chevron when a click opens something. When statements are at risk it opens the
/// list of them (a popover under the sentence, like Mail's); when only the findings stand behind it, it opens those;
/// otherwise it is plain text with a tooltip. VoiceOver reads it before the title and says what a click does.
struct ReaderSentenceView: View {
    let sentence: ReaderSentenceModel
    let statements: ReaderStatementsContext?
    /// The inspector's Findings tab, when the window has one: what a sentence without statements opens.
    let showFindings: (@MainActor () -> Void)?
    /// The counter the Document menu's "Show Statements That May Be Wrong…" (Shift-Command-J) bumps (`ReaderSession.statementsRequest`); each new value opens the list.
    let request: Int

    @State private var isOpen = false
    private let reading = ReaderWordingReading()

    var body: some View {
        Group {
            if sentence.opensStatements, statements != nil {
                Button { isOpen.toggle() } label: { label(showsChevron: true) }
                    .buttonStyle(.plain)
                    .popover(isPresented: $isOpen, arrowEdge: .bottom) {
                        if let statements {
                            ReaderStatementsView(context: statements) { isOpen = false }
                        }
                    }
            } else if sentence.hasDetail, let showFindings {
                Button(action: showFindings) { label(showsChevron: false) }
                    .buttonStyle(.plain)
            } else {
                label(showsChevron: false)
            }
        }
        .help(sentence.tooltip)
        .accessibilityLabel(sentence.text)
        .accessibilityHint(hint)
        .accessibilityAddTraits(isInteractive ? .isButton : .isStaticText)
        // Read before the title: what the person needs to know about this page comes first.
        .accessibilitySortPriority(10)
        .onChange(of: request) {
            if sentence.opensStatements, statements != nil { isOpen = true }
        }
        .dsAnimation(DS.Motion.quick, value: sentence.text)
    }

    private var isInteractive: Bool {
        (sentence.opensStatements && statements != nil) || (sentence.hasDetail && showFindings != nil)
    }

    private var hint: String {
        if sentence.opensStatements, statements != nil {
            return sentence.help + " " + ReaderSentenceText.opensList
        }
        if sentence.hasDetail, showFindings != nil {
            return sentence.help + " " + reading.wording.sealOpensHint
        }
        return sentence.help
    }

    private func label(showsChevron: Bool) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
            Image(systemName: sentence.symbol)
                .imageScale(.small)
                .foregroundStyle(tint)
                .accessibilityHidden(true)
            Text(verbatim: sentence.text)
                .font(Font.ds.callout)
                .foregroundStyle(sentence.opensStatements ? Color.ds.labelPrimary : Color.ds.labelSecondary)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
            if showsChevron {
                Image(systemName: "chevron.down")
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
                    .accessibilityHidden(true)
            }
        }
        .contentShape(Rectangle())
    }

    private var tint: Color {
        switch sentence.tone {
        case .ok: Color.ds.signalOk
        case .watch: Color.ds.signalWatch
        case .act: Color.ds.signalAct
        case .quiet: Color.ds.labelTertiary
        }
    }
}
