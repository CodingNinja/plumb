import AppKit
import PlumbClient
import PlumbDesign
import SwiftUI
import UniformTypeIdentifiers

/// The sheet that asks which session to review: recent sessions when the repository's setting is on, and always a
/// way to choose a file. Every state is a sentence.
struct SessionReviewEntryPicker: View {
    let picker: SessionReviewEntryModel.Picker
    let open: (String) -> Void
    let retry: () -> Void
    let cancel: () -> Void

    private var listing: Bool {
        if case .ready = picker.listing { true } else { false }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(verbatim: SessionReviewEntryText.title).font(.title2.weight(.semibold))
            Text(verbatim: SessionReviewEntryText.intro(listing: listing)).foregroundStyle(.secondary)
            if let note = picker.note {
                Label { Text(verbatim: SessionReviewEntryText.note(note)) } icon: { Image(systemName: "info.circle") }
                    .font(.callout)
            }
            content
            HStack {
                Button { cancel() } label: { Text(verbatim: SessionReviewEntryText.cancel) }
                    .keyboardShortcut(.cancelAction)
                Spacer()
                Button { Self.choose(open) } label: { Text(verbatim: SessionReviewEntryText.choose) }
                    .help(Text(verbatim: SessionReviewEntryText.chooseHelp))
                    .keyboardShortcut(.defaultAction)
            }
        }
        .padding(20)
        .frame(width: 520)
        .accessibilityIdentifier("sessionreview.picker")
    }

    @ViewBuilder private var content: some View {
        switch picker.listing {
        case .loading:
            HStack(spacing: 8) {
                ProgressView().controlSize(.small)
                Text(SessionReviewEntryText.resource("sre.loading")).foregroundStyle(.secondary)
            }
        case .off:
            Text(SessionReviewEntryText.resource("sre.off")).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
        case .none:
            Text(SessionReviewEntryText.resource("sre.none")).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
        case let .failed(error):
            HStack {
                Text(error.copy).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                Spacer()
                Button { retry() } label: { Text(SessionReviewEntryText.resource("sre.tryAgain")) }
            }
        case let .ready(files):
            List(files, id: \.path) { file in
                Button { open(file.path) } label: { SessionFileRow(file: file) }
                    .buttonStyle(.plain)
                    .help(Text(verbatim: SessionReviewEntryText.rowHelp(path: file.path)))
            }
            .frame(height: min(CGFloat(files.count) * 48 + 8, 280))
            .listStyle(.bordered)
        }
    }

    /// The file panel for a `.jsonl` session file; opens in the folder of the newest recent session when there is one.
    @MainActor
    static func choose(_ open: (String) -> Void) {
        let panel = NSOpenPanel()
        panel.message = SessionReviewEntryText.panelMessage
        panel.prompt = SessionReviewEntryText.panelPrompt
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        if let json = UTType(filenameExtension: "jsonl") { panel.allowedContentTypes = [json, .json, .plainText] }
        if panel.runModal() == .OK, let url = panel.url { open(url.path) }
    }
}

private struct SessionFileRow: View {
    let file: DiscoveredTranscript

    var body: some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(file.modifiedAt, format: .dateTime.day().month().year().hour().minute()).font(.body)
                Text(verbatim: ByteCountFormatter.string(fromByteCount: file.size, countStyle: .file))
                    .font(.caption).foregroundStyle(.secondary)
            }
            Spacer(minLength: 8)
            if file.imported {
                Text(verbatim: SessionReviewEntryText.reviewed).font(.caption).foregroundStyle(.secondary)
                    .help(Text(verbatim: SessionReviewEntryText.reviewedHelp))
            }
        }
        .contentShape(Rectangle())
        .padding(.vertical, 2)
    }
}
