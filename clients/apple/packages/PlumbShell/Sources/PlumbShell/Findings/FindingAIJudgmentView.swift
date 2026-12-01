import PlumbClient
import PlumbDesign
import SwiftUI

/// Under a finding of a duplicate or contradiction check: what on-device AI makes of the two sides, with its
/// reasoning, labelled a hypothesis, with "Why?". Never shown for other findings; while AI is off it says so in a line.
struct FindingAIJudgmentView: View {
    let model: AIJudgingModel?
    /// The drafted-prompt model, so its state shows beside the reading (nil for a finding with no prompt to draft).
    var fix: AIJudgingModel?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            if let model {
                switch model.state {
                case let .judged(j): judged(j)
                case .idle: EmptyView()
                default: stateLine(model.state, model: model)
                }
            }
            if let fix { fixLine(fix) }
        }
        .task { model?.start(); fix?.start() }
        .onDisappear { model?.stop(); fix?.stop() }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func judged(_ j: AIJudgment) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            HStack(spacing: DS.Space.xsPlus) {
                Text(j.kind == .duplicate ? AIJudgingText.string("aij.title.duplicate") : AIJudgingText.string("aij.title.contradiction"))
                    .font(Font.ds.headline)
                AIHypothesisTag()
                AIWhyLink(why: j.why)
            }
            Text(j.verdict).font(Font.ds.body).fixedSize(horizontal: false, vertical: true)
            if let n = j.primaryNumber {
                Text(AIJudgingText.string("aij.primary \(n)")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            if !j.divergences.isEmpty {
                labelled("aij.divergences", j.divergences.joined(separator: " "))
            }
            if let factor = j.distinguishingFactor { labelled("aij.factor", factor) }
            if let quote = j.decisiveQuote {
                labelled("aij.quote", "\u{201C}\(quote)\u{201D}")
            }
            if let reasoning = j.reasoning { labelled("aij.reasoning", reasoning) }
            Text(AIJudgingText.string("aij.yourCall")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(AIJudgingText.string("aij.a11y \(j.verdict)")))
    }

    private func labelled(_ key: String.LocalizationValue, _ text: String) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(AIJudgingText.string(key)).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            Text(text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
        }
    }

    @ViewBuilder private func stateLine(_ state: AIJudgingState, model: AIJudgingModel) -> some View {
        switch state {
        case .checking: line(AIJudgingText.string("aij.checking"), help: AIJudgingText.string("aij.checking.help"))
        case let .off(reason):
            line(LocalizedStringResource(stringLiteral: AIReadingState.offText(reason)), help: AIText.string("ai.off.help"))
        case .nothing: line(AIJudgingText.string("aij.nothing"), help: AIJudgingText.string("aij.nothing.help"))
        case .failed:
            HStack(spacing: DS.Space.xsPlus) {
                line(AIJudgingText.string("aij.failed"), help: AIJudgingText.string("aij.failed.help"))
                Button(AIText.text("ai.retry")) { model.retry() }.buttonStyle(.link).font(Font.ds.caption)
            }
        default: EmptyView()
        }
    }

    /// One calm line about the drafted prompt: being written, or ready (Copy for an AI Agent uses it).
    @ViewBuilder private func fixLine(_ fix: AIJudgingModel) -> some View {
        switch fix.state {
        case .checking: line(AIJudgingText.string("aij.fix.writing"), help: AIJudgingText.string("aij.fix.writing.help"))
        case let .drafted(d):
            HStack(spacing: DS.Space.xsPlus) {
                line(AIJudgingText.string("aij.fix.ready"), help: AIJudgingText.string("aij.fix.ready.help"))
                AIWhyLink(why: d.why)
            }
        default: EmptyView()
        }
    }

    private func line(_ text: LocalizedStringResource, help: LocalizedStringResource) -> some View {
        Text(text).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            .help(Text(help)).accessibilityHint(Text(help))
    }
}
