import PlumbClient
import PlumbDesign
import SwiftUI

/// How far a first read has got, in files. Only shown when the total is known.
struct StateProgress: Equatable, Sendable {
    var done: Int64
    var total: Int64

    var isKnown: Bool { total > 0 }
    var clampedDone: Int64 { min(max(done, 0), total) }
}

/// The primary action under a state: a plain verb that says what happens ("Try Again", "Reconnect Now", "Clear
/// Filters"). It is the keyboard default action (Return) while the state is on screen.
struct StateAction {
    let title: LocalizedStringResource
    var help: LocalizedStringResource?
    let perform: () -> Void
}

/// The one view every page uses when it has no content to show (quality bar section 3; CLAUDE.md "Every state says
/// what's happening"). Built on `ContentUnavailableView`: an SF Symbol, a one-sentence title, a description in plain
/// words, and one primary action where there is a next step. VoiceOver reads the same title and words (the symbol is
/// decoration), Return presses the action, and nothing animates when Reduce Motion is on.
///
/// Six states, one set of words:
/// - `loading`: a short wait with nothing to say yet.
/// - `stillReading`: Plumb is reading the repository for the first time; progress is written in words, and the page
///   fills in by itself. It is never an error and never says "nothing found" or "nothing needs you".
/// - `empty`: there is nothing here, why, and what to do about it.
/// - `offline`: Plumb's helper isn't answering; Reconnect Now.
/// - `failed`: the error in plain words; Try Again.
/// - `filtered`: filters or a search narrowed the list to nothing; Clear Filters.
struct StateView: View {
    enum Kind {
        case loading(LocalizedStringResource)
        case stillReading(message: LocalizedStringResource, progress: StateProgress?)
        case empty(symbol: String, title: LocalizedStringResource, message: LocalizedStringResource?, action: StateAction?)
        case offline(StateAction)
        case failed(title: LocalizedStringResource, message: LocalizedStringResource, action: StateAction?)
        case filtered(message: LocalizedStringResource, action: StateAction)
    }

    let kind: Kind

    @Environment(\.motionPolicy) private var motionPolicy

    init(_ kind: Kind) { self.kind = kind }

    // MARK: The six states

    /// A short wait. `title` names what is loading ("Loading this folder…"); the default is plain "Loading…".
    static func loading(_ title: LocalizedStringResource = ShellText.states("state.loading.title")) -> StateView {
        StateView(.loading(title))
    }

    /// The first read of the repository is still running. `message` says what will appear here when it finishes.
    static func stillReading(
        message: LocalizedStringResource = ShellText.states("state.reading.message"), progress: StateProgress? = nil
    ) -> StateView {
        StateView(.stillReading(message: message, progress: progress))
    }

    /// Nothing here: say why, and what Plumb or the person can do about it.
    static func empty(
        symbol: String, title: LocalizedStringResource, message: LocalizedStringResource? = nil, action: StateAction? = nil
    ) -> StateView {
        StateView(.empty(symbol: symbol, title: title, message: message, action: action))
    }

    /// Plumb's helper isn't answering.
    static func offline(reconnect: @escaping () -> Void) -> StateView {
        StateView(.offline(StateAction(
            title: ShellText.states("state.offline.reconnect"), help: ShellText.states("state.offline.reconnect.help"), perform: reconnect
        )))
    }

    /// Something went wrong. An error that means "Plumb can't be reached" becomes the offline state, so every page
    /// words that the same way; any other error shows its plain-words sentence and Try Again.
    static func failure(
        _ error: ShellError, title: LocalizedStringResource = ShellText.states("state.failed.title"), retry: @escaping () -> Void
    ) -> StateView {
        error.plumbCode == .unavailable ? .offline(reconnect: retry) : .failure(error.copy, title: title, retry: retry)
    }

    /// A failure whose sentence the page already has (a `ShellError.copy` kept in the page's model).
    static func failure(
        _ message: LocalizedStringResource, title: LocalizedStringResource = ShellText.states("state.failed.title"), retry: (() -> Void)?
    ) -> StateView {
        StateView(.failed(title: title, message: message, action: retry.map {
            StateAction(title: ShellText.states("state.failed.retry"), help: ShellText.states("state.failed.retry.help"), perform: $0)
        }))
    }

    /// Filters narrowed the list to nothing; Clear Filters puts everything back.
    static func filtered(
        message: LocalizedStringResource = ShellText.states("state.filtered.message"), clear: @escaping () -> Void
    ) -> StateView {
        StateView(.filtered(message: message, action: StateAction(
            title: ShellText.states("state.filtered.clear"), help: ShellText.states("state.filtered.clear.help"), perform: clear
        )))
    }

    // MARK: Body

    var body: some View {
        content
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color.ds.bgContent)
    }

    @ViewBuilder private var content: some View {
        switch kind {
        case let .loading(title):
            VStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small)
                Text(title).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(title))
            .accessibilityAddTraits(.updatesFrequently)

        case let .stillReading(message, progress):
            ContentUnavailableView {
                Label { Text(ShellText.states("state.reading.title")) } icon: { Image(systemName: "text.magnifyingglass") }
            } description: {
                VStack(spacing: DS.Space.s) {
                    Text(message)
                    readingProgress(progress)
                }
            }
            .symbolRenderingMode(.hierarchical)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.updatesFrequently)

        case let .empty(symbol, title, message, action):
            unavailable(symbol: symbol, title: title, message: message, action: action)

        case let .offline(action):
            unavailable(
                symbol: "bolt.horizontal.circle", title: ShellText.states("state.offline.title"),
                message: ShellText.states("state.offline.message"), action: action
            )

        case let .failed(title, message, action):
            unavailable(symbol: "exclamationmark.triangle", title: title, message: message, action: action)

        case let .filtered(message, action):
            unavailable(
                symbol: "line.3.horizontal.decrease.circle", title: ShellText.states("state.filtered.title"), message: message, action: action
            )
        }
    }

    private func unavailable(
        symbol: String, title: LocalizedStringResource, message: LocalizedStringResource?, action: StateAction?
    ) -> some View {
        ContentUnavailableView {
            Label { Text(title) } icon: { Image(systemName: symbol) }
        } description: {
            if let message { Text(message) }
        } actions: {
            if let action {
                Button { action.perform() } label: { Text(action.title) }
                    .keyboardShortcut(.defaultAction)
                    .help(Text(action.help ?? action.title))
            }
        }
        .symbolRenderingMode(.hierarchical)
        .accessibilityElement(children: .contain)
    }

    /// A bar and "412 of 2,300 files read" when the total is known; a spinner and "Counting the files…" when not. The
    /// bar is decoration: the words carry the number, so VoiceOver and a reader of the screen get the same thing.
    @ViewBuilder private func readingProgress(_ progress: StateProgress?) -> some View {
        if let progress, progress.isKnown {
            VStack(spacing: DS.Space.xs) {
                ProgressView(value: Double(progress.clampedDone), total: Double(progress.total))
                    .frame(maxWidth: 220)
                    .accessibilityHidden(true)
                    .animation(motionPolicy.reduces ? nil : .default, value: progress.done)
                Text(progressWords(progress)).monospacedDigit()
            }
        } else {
            HStack(spacing: DS.Space.s) {
                ProgressView().controlSize(.small).accessibilityHidden(true)
                Text(ShellText.states("state.reading.counting"))
            }
        }
    }

    private func progressWords(_ progress: StateProgress?) -> LocalizedStringResource {
        if let progress, progress.isKnown {
            ShellText.states("state.reading.count \(progress.clampedDone.formatted()) \(progress.total.formatted())")
        } else {
            ShellText.states("state.reading.counting")
        }
    }
}

extension StateProgress {
    init?(_ indexing: KnowledgeIndexing?) {
        guard let indexing else { return nil }
        self.init(done: indexing.done, total: indexing.total)
    }
}
