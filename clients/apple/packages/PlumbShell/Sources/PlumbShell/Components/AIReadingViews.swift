import PlumbClient
import PlumbDesign
import SwiftUI

/// "Hypothesis": the label every AI sentence carries, with a tooltip that says what it means.
struct AIHypothesisTag: View {
    var body: some View {
        Text(AIText.string("ai.tag"))
            .font(Font.ds.caption)
            .foregroundStyle(Color.ds.labelSecondary)
            .padding(.horizontal, DS.Space.xsPlus)
            .background(Capsule().strokeBorder(Color.ds.labelTertiary.opacity(0.6), lineWidth: 0.5))
            .help(Text(AIText.string("ai.tag.help")))
            .accessibilityLabel(Text(AIText.string("ai.tag")))
            .accessibilityHint(Text(AIText.string("ai.tag.help")))
    }
}

/// The Why? popover body: what this is, the model and route, the instructions version, the date, what left the Mac.
struct AIWhyBody: View {
    let why: AIWhy

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(AIText.string("ai.why.title")).font(Font.ds.headline)
            Text(AIText.string("ai.why.what"))
            if why.refreshing { Text(AIText.string("ai.why.refreshing")).foregroundStyle(Color.ds.labelSecondary) }
            row("ai.why.model", why.provenance)
            if let v = why.promptVersion { row("ai.why.instructions", AIText.text("ai.why.instructions.value \(Int(v))")) }
            if let d = why.createdAt { row("ai.why.written", d.formatted(date: .abbreviated, time: .shortened)) }
            row("ai.why.sent", why.bytesSent == 0 ? AIText.text("ai.why.sent.none") : AIText.text("ai.why.sent.some \(Int(why.bytesSent))"))
            if !why.removedNotes.isEmpty { row("ai.why.removed", why.removedNotes.joined(separator: " ")) }
        }
        .font(Font.ds.callout)
        .frame(width: 300, alignment: .leading)
        .fixedSize(horizontal: false, vertical: true)
    }

    private func row(_ key: String.LocalizationValue, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(AIText.string(key)).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            Text(value)
        }
    }
}

/// "Why?" beside an AI answer.
struct AIWhyLink: View {
    let why: AIWhy

    var body: some View {
        Text(AIText.string("ai.why")).font(Font.ds.caption).foregroundStyle(Color.ds.accent)
            .dsWhy { AIWhyBody(why: why) }
    }
}

/// A state with no answer in it: said in a sentence, with the next step where there is one.
struct AIStateLine: View {
    let state: AIReadingState
    var summarising: String.LocalizationValue = "ai.summarising"
    var summarisingHelp: String.LocalizationValue = "ai.summarising.help"
    var retry: () -> Void = {}

    var body: some View {
        switch state {
        case .idle, .ready: EmptyView()
        case .summarising: line(AIText.string(summarising), help: AIText.string(summarisingHelp))
        case let .off(reason):
            line(LocalizedStringResource(stringLiteral: AIReadingState.offText(reason)), help: AIText.string("ai.off.help"))
        case .nothing: line(AIText.string("ai.nothing"), help: AIText.string("ai.nothing.help"))
        case .failed:
            HStack(spacing: DS.Space.xsPlus) {
                line(AIText.string("ai.failed"), help: AIText.string("ai.failed.help"))
                Button(AIText.text("ai.retry"), action: retry).buttonStyle(.link).font(Font.ds.caption)
            }
        }
    }

    private func line(_ text: LocalizedStringResource, help: LocalizedStringResource) -> some View {
        Text(text).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            .help(Text(help))
            .accessibilityHint(Text(help))
    }
}

/// A document's one-line summary (cards, the reader's header). Nothing at all while AI is off and the host asks for it.
public struct AISummaryLine: View {
    let model: AIReadingModel
    var showsOffNote = false

    public init(model: AIReadingModel, showsOffNote: Bool = false) {
        self.model = model
        self.showsOffNote = showsOffNote
    }

    public var body: some View {
        Group {
            switch model.state {
            case let .ready(content):
                if let line = content.oneLiner {
                    HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
                        Text(line).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                        AIHypothesisTag()
                        AIWhyLink(why: content.why)
                    }
                    .accessibilityElement(children: .combine)
                    .accessibilityLabel(Text(AIText.string("ai.summary.a11y \(line)")))
                }
            case .off: if showsOffNote { AIStateLine(state: model.state) }
            default: AIStateLine(state: model.state, retry: model.retry)
            }
        }
        .task { model.start() }
        .onDisappear { model.stop() }
    }
}

/// "What changed and why": one row per concept, each labelled, the whole marked as a hypothesis.
public struct AIChangeExplanationView: View {
    let model: AIReadingModel

    public init(model: AIReadingModel) { self.model = model }

    public var body: some View {
        Group {
            if case let .ready(content) = model.state {
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    HStack(spacing: DS.Space.xsPlus) {
                        Text(AIText.string("ai.change.heading")).font(Font.ds.headline)
                        AIHypothesisTag()
                        AIWhyLink(why: content.why)
                    }
                    if content.changes.isEmpty {
                        Text(AIText.string("ai.change.none")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                    }
                    ForEach(content.changes) { change in
                        VStack(alignment: .leading, spacing: 2) {
                            Text("\(change.kindLabel): \(change.concept)").font(Font.ds.callout.weight(.semibold))
                            if let before = change.before { pair("ai.change.before", before) }
                            if let after = change.after { pair("ai.change.after", after) }
                        }
                        .accessibilityElement(children: .combine)
                    }
                }
            } else {
                AIStateLine(
                    state: model.state, summarising: "ai.explaining", summarisingHelp: "ai.explaining.help", retry: model.retry
                )
            }
        }
        .task { model.start() }
        .onDisappear { model.stop() }
    }

    private func pair(_ label: String.LocalizationValue, _ text: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xsPlus) {
            Text(AIText.string(label)).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            Text(text).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
        }
    }
}

/// The Today briefing's overview paragraph. Each sentence ends in numbered citations that open their source; a sentence
/// with no source cannot reach this view (the checks in plumbd drop it).
public struct AINarrativeView: View {
    let model: AIReadingModel
    var open: (AIEvidenceRef) -> Void

    public init(model: AIReadingModel, open: @escaping (AIEvidenceRef) -> Void) {
        self.model = model
        self.open = open
    }

    public var body: some View {
        Group {
            switch model.state {
            case let .ready(content):
                if content.insufficient || content.sentences.isEmpty {
                    AIStateLine(state: .nothing)
                } else {
                    VStack(alignment: .leading, spacing: DS.Space.xs) {
                        Text(Self.paragraph(content))
                            .font(Font.ds.body)
                            .fixedSize(horizontal: false, vertical: true)
                            .environment(\.openURL, OpenURLAction { url in
                                guard let ref = Self.ref(url, in: content) else { return .discarded }
                                open(ref)
                                return .handled
                            })
                        HStack(spacing: DS.Space.xsPlus) {
                            AIHypothesisTag()
                            AIWhyLink(why: content.why)
                        }
                    }
                    .accessibilityElement(children: .contain)
                    .accessibilityLabel(Text(AIText.string("ai.briefing.a11y")))
                }
            case .off: EmptyView()
            default:
                AIStateLine(
                    state: model.state, summarising: "ai.briefing.writing", summarisingHelp: "ai.briefing.writing.help",
                    retry: model.retry
                )
            }
        }
        .task { model.start() }
        .onDisappear { model.stop() }
    }

    /// Sentences in order; "[n]" after each is a link whose URL carries the sentence and source numbers.
    static func paragraph(_ content: AIReadingContent) -> AttributedString {
        var out = AttributedString()
        var number = 0
        for sentence in content.sentences {
            out += AttributedString(sentence.text)
            for (j, ref) in sentence.sources.enumerated() {
                number += 1
                var mark = AttributedString("[\(number)]")
                mark.font = Font.ds.caption
                if ref.isOpenable {
                    mark.link = URL(string: "plumb-cite://\(sentence.id)/\(j)")
                }
                out += AttributedString(" ") + mark
            }
            out += AttributedString(" ")
        }
        return out
    }

    static func ref(_ url: URL, in content: AIReadingContent) -> AIEvidenceRef? {
        guard url.scheme == "plumb-cite", let host = url.host(), let s = Int(host),
              let j = Int(url.lastPathComponent), content.sentences.indices.contains(s),
              content.sentences[s].sources.indices.contains(j) else { return nil }
        return content.sentences[s].sources[j]
    }
}
