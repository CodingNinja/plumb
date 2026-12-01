import PlumbClient
import SwiftUI

/// The states every list screen shares (APP_DESIGN 4.5.3 states), now drawn by the one `StateView` every page uses, so the
/// words, symbols and Return key match everywhere. System views only, and never "coming soon".
struct LibraryLoadingView: View {
    var body: some View { StateView.loading() }
}

/// An error in plain words with Try Again; "Plumb can't be reached" becomes the offline state with Reconnect Now.
struct LibraryFailureView: View {
    let error: ShellError
    let retry: () -> Void

    var body: some View { StateView.failure(error, retry: retry) }
}

struct LibraryEmptyView: View {
    let title: LocalizedStringResource
    let symbolName: String
    var detail: LocalizedStringResource?
    var action: StateAction?

    var body: some View { StateView.empty(symbol: symbolName, title: title, message: detail, action: action) }
}

/// A repository the daemon is still reading for the first time: what it is doing, and when the documents appear. A
/// progress bar when the run counts files, a spinner when it does not. Not an error: nothing to retry.
struct DocumentsIndexingView: View {
    let progress: IndexProgress?

    var body: some View {
        StateView.stillReading(
            message: ShellText.library("library.documents.indexing.detail"),
            progress: progress.map { StateProgress(done: $0.done, total: $0.total) })
    }
}

/// The calm line at the foot of a list that is already showing documents while the index runs or the link is remade.
struct DocumentsStatusLine: View {
    let text: LocalizedStringResource
    let progress: IndexProgress?

    var body: some View {
        HStack(spacing: 8) {
            ProgressView().controlSize(.small)
            Text(text)
            if let progress, progress.total > 0 {
                Text(ShellText.library("library.documents.indexing.count \(progress.done.formatted()) \(progress.total.formatted())"))
                    .monospacedDigit()
            }
        }
        .font(.callout)
        .foregroundStyle(.secondary)
        .frame(maxWidth: .infinity)
        .padding(.vertical, 8)
        .background(.bar)
        .accessibilityElement(children: .combine)
    }
}
