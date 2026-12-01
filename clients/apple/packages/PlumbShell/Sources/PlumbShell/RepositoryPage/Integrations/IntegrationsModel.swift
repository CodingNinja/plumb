import Foundation
import Observation
import PlumbClient

/// Asks the Repository page to open on a given tab (the Repository menu's "Remove Plumb's Connections…").
@MainActor @Observable
final class RepositoryPageTabRequest {
    static let shared = RepositoryPageTabRequest()
    var pending: RepositoryPageTab?
    func take() -> RepositoryPageTab? { defer { pending = nil }; return pending }
}

/// The Integrations tab's state: what `repos.integrations` says, and the remove flow (preview, confirm, remove).
@MainActor @Observable
final class IntegrationsModel {
    enum Phase {
        case loading
        case loaded(RepoIntegrations)
        case failed(ShellError)
        case unavailable
        case noRepository
    }

    /// The remove flow for one connection.
    struct Removal: Identifiable {
        enum Step { case previewing, confirm(String), removing, failed(ShellError) }
        let item: RepoIntegrationItem
        var step: Step
        var id: String { item.id }
    }

    private(set) var phase: Phase = .loading
    var removal: Removal?
    @ObservationIgnored private let source: (any RepositoryIntegrations)?
    @ObservationIgnored private let repoID: String?

    init(source: (any RepositoryIntegrations)?, repoID: String?) {
        self.source = source
        self.repoID = repoID
    }

    func reload() async {
        guard let repoID, !repoID.isEmpty else { phase = .noRepository; return }
        guard let source else { phase = .unavailable; return }
        do {
            phase = .loaded(try await source.reposIntegrations(ReposIntegrationsParams(repoID: repoID)))
        } catch is CancellationError {
            return
        } catch {
            if case .loaded = phase { return }
            phase = .failed((error as? ShellError) ?? ShellError.connectionLost)
        }
    }

    func refresh() async {
        phase = .loading
        await reload()
    }

    /// Step one: ask what would go, change nothing, and show it.
    func beginRemoval(_ item: RepoIntegrationItem) {
        guard let repoID, let source else { return }
        removal = Removal(item: item, step: .previewing)
        Task {
            do {
                let result = try await source.reposRemoveIntegration(
                    ReposRemoveIntegrationParams(repoID: repoID, itemID: item.id, preview: true, meta: WriteMeta(idempotencyKey: UUID().uuidString)))
                if removal?.id == item.id { removal?.step = .confirm(result.diffPreview) }
            } catch is CancellationError {
                return
            } catch {
                if removal?.id == item.id { removal?.step = .failed((error as? ShellError) ?? ShellError.connectionLost) }
            }
        }
    }

    /// Step two: the person said Remove.
    func confirmRemoval() {
        guard let repoID, let source, let current = removal else { return }
        removal?.step = .removing
        Task {
            do {
                _ = try await source.reposRemoveIntegration(
                    ReposRemoveIntegrationParams(repoID: repoID, itemID: current.item.id, preview: false, meta: WriteMeta(idempotencyKey: UUID().uuidString)))
                removal = nil
                await reload()
            } catch is CancellationError {
                return
            } catch {
                removal?.step = .failed((error as? ShellError) ?? ShellError.connectionLost)
            }
        }
    }

    func cancelRemoval() { removal = nil }
}
