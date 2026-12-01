import Foundation
import Observation
import PlumbClient

/// What Settings › Privacy shows: what has left this Mac this week, the list of sends, and deleting the activity
/// record. All of it is plumbd's; the pane keeps no copy of any rule.
@MainActor
@Observable
final class PrivacySettingsModel {
    enum Phase: Equatable {
        case loading
        case ready
        /// The background service can't be reached, or is older than the app and doesn't know this question.
        case unavailable
    }

    enum DeleteState: Equatable {
        case idle
        case deleting
        case done(Int64)
        case failed
    }

    private(set) var phase: Phase = .loading
    private(set) var bytesSentWeek: Int64 = 0
    private(set) var entries: [EgressEntry] = []
    private(set) var deleteState: DeleteState = .idle

    private let backend: (any ShellBackend)?
    private var loading = false

    init(backend: (any ShellBackend)?) {
        self.backend = backend
    }

    private var manager: (any PrivacyManaging)? { backend as? any PrivacyManaging }

    func reload() {
        guard !loading else { return }
        guard let manager else {
            phase = .unavailable
            return
        }
        loading = true
        if entries.isEmpty { phase = .loading }
        Task {
            defer { loading = false }
            do {
                let result = try await manager.privacyEgress(PrivacyEgressParams(days: 30))
                bytesSentWeek = result.bytesSentWeek
                entries = result.entries
                phase = .ready
            } catch is CancellationError {
                return
            } catch {
                phase = .unavailable
            }
        }
    }

    func deleteActivity() {
        guard let manager, deleteState != .deleting else { return }
        deleteState = .deleting
        Task {
            do {
                let result = try await manager.privacyDeleteActivity(PrivacyDeleteActivityParams(meta: WriteMetaFactory().newWrite()))
                deleteState = .done(result.deletedRows)
            } catch is CancellationError {
                deleteState = .idle
            } catch {
                deleteState = .failed
            }
        }
    }
}
