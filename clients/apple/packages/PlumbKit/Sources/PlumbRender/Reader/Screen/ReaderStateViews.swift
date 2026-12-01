import PlumbClient
import PlumbDesign
import SwiftUI

/// A centred static caption: the idle state ("Choose a document to read.").
struct ReaderCaption: View {
    let text: String

    var body: some View {
        Text(verbatim: text)
            .font(Font.ds.callout)
            .foregroundStyle(Color.ds.labelTertiary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// Loading: the sentence at once, and a small spinner only once it has taken longer than about 150 ms, so a document
/// that opens at once never flashes one (Apple's apps: a spinner for waits you can feel, nothing for the rest).
public struct ReaderLoadingView: View {
    let text: String
    @State private var showsSpinner = false

    public init(text: String) {
        self.text = text
    }

    public var body: some View {
        VStack(spacing: DS.Space.m) {
            if showsSpinner {
                ProgressView().controlSize(.small)
            }
            Text(verbatim: text)
                .font(Font.ds.callout)
                .foregroundStyle(Color.ds.labelTertiary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .accessibilityElement(children: .combine)
        .accessibilityLabel(Text(verbatim: text))
        .task {
            try? await Task.sleep(for: .milliseconds(150))
            if !Task.isCancelled { showsSpinner = true }
        }
    }
}

/// A document or mode that could not be shown: a centred sentence that says what happened, with Try Again (and the
/// one other thing to do, when the host has one). Replaces the pane; the slim banner below is for a page already on
/// screen.
public struct ReaderUnavailableView: View {
    let message: String
    let retry: (@MainActor () -> Void)?
    let locate: (@MainActor () -> Void)?

    public init(message: String, retry: (@MainActor () -> Void)?, locate: (@MainActor () -> Void)? = nil) {
        self.message = message
        self.retry = retry
        self.locate = locate
    }

    public var body: some View {
        ContentUnavailableView {
            Label {
                Text("reader.state.error.title", tableName: "ReaderScreen", bundle: .module)
            } icon: {
                Image(systemName: "exclamationmark.triangle")
            }
        } description: {
            Text(verbatim: message)
        } actions: {
            if let retry {
                Button { retry() } label: { Text("reader.state.error.retry", tableName: "ReaderScreen", bundle: .module) }
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
                    .accessibilityIdentifier("reader.error.retry")
            }
            if let locate {
                Button { locate() } label: { Text("reader.state.error.locate", tableName: "ReaderScreen", bundle: .module) }
                    .accessibilityIdentifier("reader.error.locate")
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .accessibilityIdentifier("reader.error")
    }
}

/// The empty-file state: rendered honestly, with the finding the index raised about it.
struct ReaderEmptyFileView: View {
    let text: String
    let finding: FindingRow?

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(verbatim: text)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelSecondary)
            if let finding {
                HStack(spacing: DS.Space.s) {
                    FindingDot(DSSeverity(finding.severity))
                    Text(verbatim: finding.title)
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelPrimary)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, DS.Space.xl)
    }
}

/// A read problem: one sentence that says what happened and what to do next, and at most one action (APP_DESIGN 4.5.24).
struct ReaderErrorView: View {
    let message: String
    let retry: (@MainActor () -> Void)?
    let locate: (@MainActor () -> Void)?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
            Image(systemName: "exclamationmark.triangle")
                .foregroundStyle(Color.ds.signalAct)
                .accessibilityHidden(true)
            Text(verbatim: message)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
                .frame(maxWidth: .infinity, alignment: .leading)
            if let retry {
                Button { retry() } label: { Text("reader.state.error.retry", tableName: "ReaderScreen", bundle: .module) }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
            }
            if let locate {
                Button { locate() } label: { Text("reader.state.error.locate", tableName: "ReaderScreen", bundle: .module) }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
            }
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.vertical, DS.Space.m)
        .background(Color.ds.bgSunken)
        .overlay(alignment: .bottom) { Rectangle().fill(Color.ds.separator).frame(height: DS.Metric.hairline) }
        .accessibilityElement(children: .combine)
    }
}

/// The source of a file over 2 MB: monospaced lines with their numbers, loaded page by page as the reader scrolls,
/// under a note that says why it is not rendered.
struct ReaderSourceView: View {
    let note: String?
    let source: PagedLoader<SourceLine, SourceInfo>

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                if let note {
                    Text(verbatim: note)
                        .font(Font.ds.callout)
                        .foregroundStyle(Color.ds.labelSecondary)
                        .padding(.bottom, DS.Space.m)
                }
                ForEach(source.items, id: \.number) { line in
                    HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
                        Text(verbatim: String(line.number))
                            .foregroundStyle(Color.ds.labelTertiary)
                            .frame(width: 56, alignment: .trailing)
                        Text(verbatim: line.text)
                            .foregroundStyle(Color.ds.readerText)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .font(Font.ds.codeUI)
                    .monospacedDigit()
                    .onAppear {
                        if line.number == source.items.last?.number, source.hasMore {
                            Task { await source.loadMore() }
                        }
                    }
                }
            }
            .padding(DS.Space.xl)
        }
        .task { await source.load() }
    }
}
