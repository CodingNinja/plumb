import PlumbClient
import PlumbDesign
import SwiftUI

/// What the reader shows for something the repository's first index has not reached yet (b2-16): not an error, so no
/// warning symbol and no "Try again". One calm line, the file count with a determinate bar when the run counts files
/// (APP_DESIGN 5.9: no spinner, so no bar without counts), and what will appear. It follows index.progress while
/// shown: the bar moves, and `refresh` runs when the run reaches a new phase or ends, which replaces this view with
/// the data (or a real "not found") on its own.
struct ReaderIndexingView: View {
    enum Style {
        /// An inspector tab: callout text in the tab's column.
        case inspector
        /// The reader's page: body text in the text column.
        case page
    }

    let progress: IndexProgress
    /// What appears when indexing is done ("Links appear when it's done.").
    let appears: String
    var style: Style = .inspector
    let backend: any ReaderBackend
    let refresh: @MainActor () async -> Void

    @State private var live: IndexProgress?

    var body: some View {
        let model = ReaderIndexingModel(live ?? progress, appears: appears)
        VStack(alignment: .leading, spacing: DS.Space.s) {
            Text(verbatim: model.title)
                .font(style == .page ? Font.ds.body : Font.ds.callout)
                .foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            if let fraction = model.fraction, let count = model.count {
                ProgressView(value: fraction)
                    .progressViewStyle(.linear)
                    .controlSize(.small)
                    .accessibilityHidden(true)
                Text(verbatim: count)
                    .font(Font.ds.caption)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .monospacedDigit()
            }
            Text(verbatim: model.appears)
                .font(style == .page ? Font.ds.callout : Font.ds.caption)
                .foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(model.accessibilityLabel)
        .accessibilityValue(model.count ?? "")
        .accessibilityIdentifier("reader.indexing")
        .task(id: progress.repoID) {
            await ReaderIndexFollow.follow(backend, from: progress, progress: { live = $0 }, moved: refresh)
        }
    }
}

/// The words of the indexing state, apart from the view so a test can read them.
struct ReaderIndexingModel: Equatable {
    let title: String
    /// "412 of 2,300 files" when the run counts files; nil when it does not (Total 0).
    let count: String?
    /// Done over total, clamped to 0...1; nil without counts.
    let fraction: Double?
    let appears: String

    init(_ progress: IndexProgress, appears: String, locale: Locale = .current) {
        title = ReaderCatalog.string("indexing.title") ?? "Still indexing this repository."
        self.appears = appears
        if progress.total > 0 {
            let done = min(max(progress.done, 0), progress.total)
            let template = ReaderCatalog.string("indexing.count") ?? "%1$@ of %2$@ files"
            count = String(format: template, locale: locale, done.formatted(.number.locale(locale)), progress.total.formatted(.number.locale(locale)))
            fraction = Double(done) / Double(progress.total)
        } else {
            count = nil
            fraction = nil
        }
    }

    /// VoiceOver reads the sentence and what appears; the count is the element's value, so it is read on focus and not
    /// announced each time the bar moves.
    var accessibilityLabel: String { "\(title) \(appears)" }
}

/// What appears when indexing is done, per place (ReaderSession catalog).
enum ReaderIndexingText {
    static var links: String { text("indexing.appears.links", "Links appear when it\u{2019}s done.") }
    static var history: String { text("indexing.appears.history", "History appears when it\u{2019}s done.") }
    static var findings: String { text("indexing.appears.findings", "Findings appear when it\u{2019}s done.") }
    static var findingsPlain: String { text("indexing.appears.findings.plain", "Things to check appear when it\u{2019}s done.") }
    static var lock: String { text("indexing.appears.lock", "Verification appears when it\u{2019}s done.") }
    static var document: String { text("indexing.appears.document", "This document opens when it\u{2019}s done.") }

    private static func text(_ key: String, _ fallback: String) -> String {
        ReaderCatalog.string(key) ?? fallback
    }
}
