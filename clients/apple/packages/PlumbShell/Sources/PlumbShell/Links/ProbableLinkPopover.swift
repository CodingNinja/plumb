import PlumbClient
import PlumbDesign
import PlumbRender
import SwiftUI

/// What a link to a missing file shows when the reader has a guess (b2-41): what was not found, the file it probably
/// means and why, Open, the other possibilities, and "None of these". It starts from the guess the document came with
/// and fills in the alternatives when plumbd answers. Return opens the guess; Esc (or a click elsewhere) closes it.
public struct ProbableLinkPopover: View {
    private let target: String
    private let load: @MainActor () async -> LinkSuggestions?
    private let open: @MainActor (LinkSuggestion) -> Void
    private let dismiss: @MainActor () -> Void
    @State private var probable: LinkSuggestion
    @State private var alternatives: [LinkSuggestion] = []

    public init(
        target: String, probable: LinkSuggestion, load: @escaping @MainActor () async -> LinkSuggestions?,
        open: @escaping @MainActor (LinkSuggestion) -> Void, dismiss: @escaping @MainActor () -> Void
    ) {
        self.target = target
        self.load = load
        self.open = open
        self.dismiss = dismiss
        _probable = State(initialValue: probable)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: String(format: ReaderLinkText.string("probable.notFound"), target))
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .lineLimit(2)
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                Text(verbatim: String(format: ReaderLinkText.string("probable.probably"), probable.path))
                    .font(Font.ds.headline)
                    .textSelection(.enabled)
                Text(verbatim: probable.reason)
                    .font(Font.ds.callout)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if alternatives.isEmpty == false {
                Divider()
                Text(verbatim: ReaderLinkText.string("probable.others"))
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelTertiary)
                ForEach(alternatives, id: \.path) { alternative in
                    Button { open(alternative) } label: {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(verbatim: alternative.path).font(Font.ds.callout)
                            Text(verbatim: alternative.reason)
                                .font(Font.ds.caption)
                                .foregroundStyle(Color.ds.labelSecondary)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(Text(verbatim: String(format: ReaderLinkText.string("probable.action.open"), alternative.path)))
                    .accessibilityHint(Text(verbatim: alternative.reason))
                }
            }
            HStack {
                Button(ReaderLinkText.string("probable.none")) { dismiss() }
                    .keyboardShortcut(.cancelAction)
                Spacer(minLength: DS.Space.m)
                Button(ReaderLinkText.string("probable.open")) { open(probable) }
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(DS.Space.l)
        .frame(width: 320, alignment: .leading)
        .accessibilityElement(children: .contain)
        .task {
            guard let answer = await load() else { return }
            if let better = answer.probable { probable = better }
            alternatives = answer.alternatives.filter { $0.path != probable.path }
        }
    }
}
