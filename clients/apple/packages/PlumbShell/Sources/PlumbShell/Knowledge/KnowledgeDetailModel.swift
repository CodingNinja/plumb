import Foundation
import Observation
import PlumbClient

/// The detail of the row selected in a designed list: one read by key (`systems.get`, `decisions.get`) each time the
/// selection changes. A newer selection cancels the older read, so a slow answer never replaces a newer one. The list
/// row stays on screen while the detail loads, so a failure here is a note in the detail pane, not a failed screen.
@MainActor
@Observable
public final class KnowledgeDetailModel<Value: Sendable> {
    public enum Phase: Sendable {
        case idle
        case loading(key: String)
        case ready(key: String, Value)
        case failed(key: String, ShellError)
    }

    public typealias Fetch = @Sendable (_ key: String) async throws -> Value

    public internal(set) var phase: Phase = .idle

    @ObservationIgnored private let fetch: Fetch
    /// Bumped by every `show`, so an answer that arrives after a newer request is dropped.
    @ObservationIgnored private var generation = 0

    public init(fetch: @escaping Fetch) {
        self.fetch = fetch
    }

    /// Reads the detail of `key` without touching the pane (a context menu's Copy as Agent Brief on a row that is not the
    /// selected one).
    public func read(_ key: String) async throws -> Value {
        try await fetch(key)
    }

    /// Reads the detail of `key`; nil clears the pane. Call it from `.task(id: key)`: the task is cancelled when the
    /// selection changes, and a cancelled read leaves the phase to the newer one.
    public func show(_ key: String?) async {
        generation += 1
        let mine = generation
        guard let key else {
            phase = .idle
            return
        }
        phase = .loading(key: key)
        do {
            let value = try await fetch(key)
            guard mine == generation else { return }
            phase = .ready(key: key, value)
        } catch is CancellationError {
            return
        } catch {
            guard mine == generation else { return }
            phase = .failed(key: key, ShellError(client: error))
        }
    }
}
