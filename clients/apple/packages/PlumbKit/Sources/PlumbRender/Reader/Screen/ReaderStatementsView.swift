import PlumbClient
import PlumbDesign
import SwiftUI

/// What the header's statements list needs from the window: the session (claims, overlays, the text), how the finding
/// opens, and the request counter a menu item or shortcut bumps. A seam for pp-04: when Today's focused item view is
/// shared with the reader, the rows below become that view and this type goes away.
public struct ReaderStatementsContext {
    let session: ReaderSession
    let formatting: ReaderFormatting
    /// Opens the finding behind a statement (its id); nil where the window has no such place.
    let openFinding: (@MainActor (String) -> Void)?

    public init(session: ReaderSession, formatting: ReaderFormatting, openFinding: (@MainActor (String) -> Void)? = nil) {
        self.session = session
        self.formatting = formatting
        self.openFinding = openFinding
    }
}

/// The list behind the sentence: each statement that may no longer be true, quoted, beside what it rests on and what
/// changed, with a plain reason and the actions that make sense next. It reads the session live, so a statement the
/// person answers leaves the list, and the last one leaves a calm ending instead of an empty box.
struct ReaderStatementsView: View {
    static let width: CGFloat = 440

    let context: ReaderStatementsContext
    let dismiss: () -> Void

    private var statements: [ReaderSentenceModel.Statement] {
        ReaderSentenceModel.statements(in: context.session.overlays, aiAvailable: context.session.aiAvailable)
    }

    var body: some View {
        let list = statements
        VStack(alignment: .leading, spacing: 0) {
            if list.isEmpty {
                VStack(alignment: .leading, spacing: DS.Space.m) {
                    Text(verbatim: ReaderStatementsText.none).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    Button(ReaderStatementsText.done, action: dismiss).keyboardShortcut(.defaultAction)
                }
                .padding(DS.Space.l)
            } else {
                Text(verbatim: ReaderStatementsText.intro)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(DS.Space.l)
                Divider()
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        ForEach(Array(list.enumerated()), id: \.element.id) { index, statement in
                            ReaderStatementRow(statement: statement, position: (index + 1, list.count), context: context, dismiss: dismiss)
                            if index < list.count - 1 { Divider() }
                        }
                    }
                }
                .frame(maxHeight: 440)
            }
        }
        .frame(width: Self.width, alignment: .leading)
        .background(Color.ds.bgRaised)
        .accessibilityElement(children: .contain)
    }
}

/// One statement: quoted, why it may be wrong in plain words, what it rests on, what changed, and the actions.
struct ReaderStatementRow: View {
    private let reading = ReaderWordingReading()
    let statement: ReaderSentenceModel.Statement
    let position: (Int, Int)
    let context: ReaderStatementsContext
    let dismiss: () -> Void

    @State private var controller: EvidenceCardController

    init(statement: ReaderSentenceModel.Statement, position: (Int, Int), context: ReaderStatementsContext, dismiss: @escaping () -> Void) {
        self.statement = statement
        self.position = position
        self.context = context
        self.dismiss = dismiss
        _controller = State(initialValue: EvidenceCardController(
            claimID: statement.id, session: context.session, formatting: context.formatting
        ))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            switch controller.phase {
            case .loading:
                Text(verbatim: ReaderStatementsText.loading).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            case let .failed(error):
                failed(error)
            case let .ready(model):
                ready(model)
            }
        }
        .padding(DS.Space.l)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(ReaderStatementsText.rowLabel(position.0, of: position.1))
        .task { await controller.load() }
    }

    private func failed(_ error: ReaderError) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: ReaderStatementsText.failed).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
            Text(verbatim: error.message).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            Button(ReaderStatementsText.retry) { Task { await controller.load(force: true) } }
                .controlSize(.small)
        }
    }

    @ViewBuilder private func ready(_ model: EvidenceCardModel) -> some View {
        // The statement, quoted with a rule in the margin like an editor's note against the line.
        HStack(alignment: .top, spacing: DS.Space.s) {
            RoundedRectangle(cornerRadius: 1).fill(statementTint).frame(width: 2).accessibilityHidden(true)
            Text(verbatim: "“\(model.text)”")
                .font(Font.ds.cardTitleSerif.italic().weight(.regular))
                .foregroundStyle(Color.ds.labelPrimary)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        }
        section(ReaderStatementsText.whyHeading) {
            Text(verbatim: why(model)).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
        }
        if !model.chips.isEmpty {
            section(ReaderStatementsText.reliesHeading) {
                EvidenceChipsView(model: model) { chip in controller.openCode(chip) }
            }
        }
        if !model.changes.isEmpty {
            section(ReaderStatementsText.changedHeading) {
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    ForEach(model.changes) { EvidenceMiniDiff(change: $0) }
                }
            }
        }
        actions(model)
        if let notice = controller.notice {
            Text(verbatim: notice).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
                .accessibilityAddTraits(.updatesFrequently)
        }
    }

    private var statementTint: Color {
        statement.state == .contradicted ? Color.ds.signalAct : Color.ds.signalWatch
    }

    private func why(_ model: EvidenceCardModel) -> String {
        model.state == .contradicted ? ReaderStatementsText.whyContradicted : ReaderStatementsText.whyChanged
    }

    private func section(_ title: String, @ViewBuilder _ content: () -> some View) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
                .accessibilityAddTraits(.isHeader)
            content()
        }
    }

    private func actions(_ model: EvidenceCardModel) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            EvidenceFlow(spacing: DS.Space.s) {
                Button(ReaderStatementsText.showInText) {
                    dismiss()
                    context.session.showStatementInText(sourceRange: statement.sourceRange)
                }
                .help(ReaderStatementsText.showInTextHelp)
                if let findingID = model.findingID, let open = context.openFinding {
                    Button(reading.wording.openFinding) {
                        dismiss()
                        open(findingID)
                    }
                    .help(reading.wording.openFindingHelp)
                }
                if model.canCopyFixPrompt {
                    Button(reading.wording.copyForAI) { Task { await controller.copyFixPrompt() } }
                        .disabled(controller.isBusy)
                        .help(reading.wording.copyForAIHelp)
                }
            }
            if !model.actions.isEmpty {
                section(ReaderStatementsText.decideHeading) {
                    EvidenceFlow(spacing: DS.Space.s) {
                        ForEach(model.actions, id: \.self) { action in
                            Button(ReaderStatementsText.answerTitle(action)) { Task { await controller.perform(action) } }
                                .disabled(controller.isBusy)
                        }
                    }
                }
            }
        }
        .controlSize(.small)
    }
}

/// The words of the statements list (table `ReaderScreen`).
enum ReaderStatementsText {
    static func t(_ key: StaticString, _ english: String.LocalizationValue) -> String { ReaderSentenceText.t(key, english) }

    static var intro: String { t("reader.statements.intro", "Plumb found these statements resting on something that has changed since it last checked. Read each beside what changed, then update the text or say it still holds.") }
    static var whyHeading: String { t("reader.statements.why", "Why it may be wrong") }
    static var whyChanged: String { t("reader.statements.why.changed", "Something this statement relies on has changed since Plumb last checked it, so it may no longer be true.") }
    static var whyContradicted: String { t("reader.statements.why.contradicted", "The code or evidence now says something different from this statement.") }
    static var reliesHeading: String { t("reader.statements.relies", "It relies on") }
    static var changedHeading: String { t("reader.statements.changed", "What changed") }
    static var showInText: String { t("reader.statements.showInText", "Show in Text") }
    static var showInTextHelp: String { t("reader.statements.showInText.help", "Scrolls to this statement in the page and marks it.") }
    static var decideHeading: String { t("reader.statements.decide", "After you've looked") }
    static var loading: String { t("reader.statements.loading", "Reading the statement…") }
    static var failed: String { t("reader.statements.failed", "Couldn't read this statement.") }
    static var retry: String { t("reader.statements.retry", "Try Again") }
    static var none: String { t("reader.statements.none", "Nothing left to look at here.") }
    static var done: String { t("reader.statements.done", "Done") }

    /// The answers in plain words: the card's "Describes v1" means the statement was true of an older version.
    static func answerTitle(_ action: ReaderFindingAction) -> String {
        action == .describesPast ? t("reader.statements.answer.older", "True of an older version") : action.localizedTitle
    }

    static func rowLabel(_ index: Int, of count: Int) -> String {
        String(format: t("reader.statements.a11y.row", "Statement %lld of %lld"), index, count)
    }
}
