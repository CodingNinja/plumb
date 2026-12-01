import Foundation

/// What someone typed in a list's search field (b2-34): words, every one of which must appear somewhere in a row
/// (in any of the fields the list searches), ignoring case and accents, as Mail and Finder search. Pure and
/// `Sendable`, so a model runs it off the main thread.
public struct SearchQuery: Equatable, Sendable {
    /// What was typed, trimmed.
    public let text: String
    /// The words, in typing order.
    public let terms: [String]

    public init(_ text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        self.text = trimmed
        terms = trimmed.split(whereSeparator: { $0.isWhitespace }).map(String.init)
    }

    public static let none = SearchQuery("")

    /// Nothing typed: every row matches.
    public var isEmpty: Bool { terms.isEmpty }

    /// True when every word is in at least one of `fields` (a missing field never matches).
    public func matches(_ fields: [String?]) -> Bool {
        guard !isEmpty else { return true }
        return terms.allSatisfy { term in
            fields.contains { $0?.range(of: term, options: [.caseInsensitive, .diacriticInsensitive]) != nil }
        }
    }

    public func matches(_ fields: String?...) -> Bool {
        matches(fields)
    }

    /// Keeps the items whose fields match, in order.
    public func filter<T>(_ items: [T], fields: (T) -> [String?]) -> [T] {
        isEmpty ? items : items.filter { matches(fields($0)) }
    }
}

/// Runs a rebuild of a filtered list: at once for a small list, off the main thread for a big one, and drops the
/// answer of one that a newer request has overtaken. The model keeps what it shows until the new answer arrives, so
/// typing never blocks and a slow search never shows an old result as new.
@MainActor
final class SearchRebuilder {
    /// Beyond this many items a rebuild runs on a background task.
    static let backgroundThreshold = 1500

    private var generation = 0
    private var task: Task<Void, Never>?
    /// True while a background rebuild is running.
    private(set) var isWorking = false

    /// Computes `compute` and hands the result to `publish` on the main actor.
    func run<R: Sendable>(count: Int, compute: @escaping @Sendable () -> R, publish: @escaping @MainActor (R) -> Void) {
        generation += 1
        task?.cancel()
        guard count > Self.backgroundThreshold else {
            isWorking = false
            publish(compute())
            return
        }
        let mine = generation
        isWorking = true
        task = Task { [weak self] in
            let result = await Task.detached(priority: .userInitiated) { compute() }.value
            guard let self, mine == generation, !Task.isCancelled else { return }
            isWorking = false
            publish(result)
        }
    }

    /// Waits for the rebuild asked for last (tests).
    func settled() async {
        await task?.value
    }

    isolated deinit {
        task?.cancel()
    }
}
