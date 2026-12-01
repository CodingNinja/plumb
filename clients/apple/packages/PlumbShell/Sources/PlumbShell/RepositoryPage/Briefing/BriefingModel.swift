import Foundation
import Observation
import PlumbClient

/// The Briefing tab's state: what the repository is, read from `repos.briefing`.
@MainActor @Observable
final class BriefingModel {
    enum Phase {
        case loading
        case loaded(RepoBriefing)
        case failed(ShellError)
        /// The host's backend has no briefing (the fixture backend).
        case unavailable
        /// No repository is open.
        case noRepository
    }

    private(set) var phase: Phase = .loading
    @ObservationIgnored private let source: (any RepositoryBriefing)?
    @ObservationIgnored private let repoID: String?

    init(source: (any RepositoryBriefing)?, repoID: String?) {
        self.source = source
        self.repoID = repoID
    }

    /// Reads the briefing once. A failed read after a good one keeps the good one on screen.
    func reload() async {
        guard let repoID, !repoID.isEmpty else { phase = .noRepository; return }
        guard let source else { phase = .unavailable; return }
        do {
            let result = try await source.reposBriefing(ReposBriefingParams(repoID: repoID))
            phase = .loaded(result)
        } catch is CancellationError {
            return
        } catch {
            if case .loaded = phase { return }
            phase = .failed((error as? ShellError) ?? ShellError.connectionLost)
        }
    }

    /// Reads the briefing, and while Plumb is still reading the repository reads it again every few seconds so the
    /// page fills in by itself. Ends when the view goes away.
    func run() async {
        await reload()
        while !Task.isCancelled, case .loaded(let briefing) = phase, briefing.state == .scanning {
            try? await Task.sleep(for: .seconds(4))
            if Task.isCancelled { return }
            await reload()
        }
    }

    func refresh() async {
        phase = .loading
        await reload()
    }
}
