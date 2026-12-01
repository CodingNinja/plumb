import PlumbClient
import PlumbDesign
import SwiftUI

/// The Questions gallery's first card, "How does ___ work?" (APP_DESIGN 4.5 Questions gallery, 11.9 `explainArea`): the
/// person names a folder, Plumb reads what is in it on this Mac and writes a short answer with numbered sources. The
/// answer is a hypothesis; with AI off the card says so and the sources are still one click away in the Library.
@MainActor @Observable
final class ExplainAreaModel {
    private(set) var reading: AIReadingModel?
    /// The folder the answer is about, as asked.
    private(set) var asked = ""
    private let source: (any AIReadingSource)?
    private let repoID: String
    private let delays: [Duration]

    init(source: (any AIReadingSource)?, repoID: String, recheckDelays: [Duration] = [.seconds(3), .seconds(8), .seconds(20), .seconds(45)]) {
        self.source = source
        self.repoID = repoID
        delays = recheckDelays
    }

    /// Whether this connection can answer at all (a preview or fixture has no daemon behind it).
    var canAsk: Bool { source != nil }

    /// "docs/billing/" and " billing " both mean the folder named billing under docs.
    nonisolated static func folder(from text: String) -> String {
        text.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
    }

    func ask(_ text: String) {
        let folder = Self.folder(from: text)
        guard let source, !folder.isEmpty else { return }
        reading?.stop()
        asked = folder
        let model = AIReadingModel(
            source: source, repoID: repoID, task: .answerCite, subject: AISubject(kind: "area", id: folder),
            question: AIJudgingText.text("aij.q.how.question \(folder)"), recheckDelays: delays
        )
        reading = model
        model.start()
    }

    func stop() { reading?.stop() }
}

/// The gallery: one card per question. Only the questions Plumb can answer now are here; the others arrive with the
/// tasks that build them (no empty cards).
struct QuestionsGalleryView: View {
    @Bindable var model: ExplainAreaModel
    var open: (AIEvidenceRef) -> Void
    @State private var text = ""

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(AIJudgingText.string("aij.q.how.title")).font(Font.ds.headline)
                Text(AIJudgingText.string("aij.q.how.about")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                HStack {
                    TextField(AIJudgingText.string("aij.q.how.field"), text: $text)
                        .textFieldStyle(.roundedBorder)
                        .onSubmit { model.ask(text) }
                        .accessibilityLabel(Text(AIJudgingText.string("aij.q.how.field.a11y")))
                    Button(AIJudgingText.text("aij.q.how.ask")) { model.ask(text) }
                        .keyboardShortcut(.defaultAction)
                        .disabled(!model.canAsk || ExplainAreaModel.folder(from: text).isEmpty)
                        .help(Text(model.canAsk ? AIJudgingText.string("aij.q.how.ask.help") : AIJudgingText.string("aij.q.how.unavailable")))
                }
                if !model.canAsk {
                    Text(AIJudgingText.string("aij.q.how.unavailable")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                }
            }
            if let reading = model.reading {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(AIJudgingText.string("aij.q.how.answerAbout \(model.asked)")).font(Font.ds.caption)
                        .foregroundStyle(Color.ds.labelTertiary)
                    ExplainAnswer(model: reading, open: open)
                }
            }
        }
        .onDisappear { model.stop() }
    }
}

/// The answer under the card: cited sentences with numbered sources, or one sentence saying what is happening.
struct ExplainAnswer: View {
    let model: AIReadingModel
    var open: (AIEvidenceRef) -> Void

    var body: some View {
        switch model.state {
        case let .ready(content):
            if content.insufficient || content.sentences.isEmpty {
                line("aij.q.how.insufficient", help: "aij.q.how.insufficient.help")
            } else {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(AINarrativeView.paragraph(content)).font(Font.ds.body)
                        .fixedSize(horizontal: false, vertical: true)
                        .environment(\.openURL, OpenURLAction { url in
                            guard let ref = AINarrativeView.ref(url, in: content) else { return .discarded }
                            open(ref)
                            return .handled
                        })
                    HStack(spacing: DS.Space.xsPlus) {
                        AIHypothesisTag()
                        AIWhyLink(why: content.why)
                    }
                }
                .accessibilityElement(children: .contain)
                .accessibilityLabel(Text(AIJudgingText.string("aij.q.how.a11y")))
            }
        case .idle, .summarising: line("aij.q.how.writing", help: "aij.q.how.writing.help")
        case let .off(reason):
            Text(AIReadingState.offText(reason)).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                .help(Text(AIText.string("ai.off.help")))
        case .nothing: line("aij.q.how.nothing", help: "aij.q.how.nothing.help")
        case .failed:
            HStack(spacing: DS.Space.xsPlus) {
                line("aij.failed", help: "aij.failed.help")
                Button(AIText.text("ai.retry"), action: model.retry).buttonStyle(.link).font(Font.ds.caption)
            }
        }
    }

    private func line(_ key: String.LocalizationValue, help: String.LocalizationValue) -> some View {
        Text(AIJudgingText.string(key)).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            .help(Text(AIJudgingText.string(help))).accessibilityHint(Text(AIJudgingText.string(help)))
    }
}
