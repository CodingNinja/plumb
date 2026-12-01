import Foundation
import Observation
import PlumbClient
import SwiftUI

/// The sessions op of plumb.v1 (APP_DESIGN 12.8): each time an agent worked in a repository, with its receipt. A
/// protocol of its own so `ShellBackend`'s many test doubles keep compiling; a backend without it shows the page's
/// "can't show sessions" sentence, never an empty list that looks like "no agent ever worked here".
public protocol AgentSessionsBackend: Sendable {
    func agentsSessions(_ params: AgentsSessionsParams) async throws -> AgentsSessionsResult
}

extension PlumbClientShellBackend: AgentSessionsBackend {
    public func agentsSessions(_ params: AgentsSessionsParams) async throws -> AgentsSessionsResult {
        var params = params
        params.meta = WriteMetaFactory().read(params.meta, repoID: params.repoID)
        let sent = params
        do {
            return try await client.api.agentsSessions(sent)
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as ShellError {
            throw error
        } catch {
            throw ShellError(client: error)
        }
    }
}

/// The Sessions lens of the Agents page: loads the repository's sessions once, newest first, and says which state it is in.
@MainActor
@Observable
final class AgentSessionsModel {
    enum Phase: Equatable {
        case loading
        /// The running Plumb service does not know about sessions (an older one).
        case unavailable
        case failed(ShellError)
        case ready
    }

    private(set) var phase: Phase = .loading
    private(set) var sessions: [AgentSessionReceipt] = []
    let repoID: String
    private let backend: (any AgentSessionsBackend)?

    init(repoID: String, backend: Any) {
        self.repoID = repoID
        self.backend = backend as? any AgentSessionsBackend
    }

    func load() async {
        guard let backend else { phase = .unavailable; return }
        if sessions.isEmpty { phase = .loading }
        do {
            let result = try await backend.agentsSessions(AgentsSessionsParams(repoID: repoID, limit: 50))
            sessions = result.sessions
            phase = .ready
        } catch is CancellationError {
            return
        } catch let error as ShellError {
            phase = .failed(error)
        } catch {
            phase = .failed(ShellError(client: error))
        }
    }
}

/// One session: who, when, where, and its receipt in plain words.
struct AgentSessionRow: View {
    let receipt: AgentSessionReceipt
    @Environment(\.reviewAgentSession) private var review

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Text(verbatim: receipt.agent).font(.body.weight(.semibold))
                if let branch = receipt.branch {
                    Text(verbatim: AgentSessionsText.onBranch(branch)).foregroundStyle(.secondary)
                }
                Spacer(minLength: 8)
                if receipt.live {
                    Label { Text(verbatim: AgentSessionsText.liveLabel) } icon: { Image(systemName: "circle.fill").foregroundStyle(.green) }
                        .font(.subheadline)
                        .help(Text(verbatim: AgentSessionsText.liveHelp))
                } else {
                    Text(receipt.startedAt, format: .relative(presentation: .named)).foregroundStyle(.secondary)
                }
            }
            ReceiptCard(receipt: receipt)
            HStack {
                Spacer(minLength: 0)
                Button { review?(receipt) } label: { Text(verbatim: AgentSessionsText.reviewTitle) }
                    .disabled(review == nil)
                    .help(Text(verbatim: review == nil ? AgentSessionsText.reviewUnavailableHelp : AgentSessionsText.reviewHelp))
                    .accessibilityHint(Text(verbatim: review == nil ? AgentSessionsText.reviewUnavailableHelp : AgentSessionsText.reviewHelp))
            }
        }
        .padding(.vertical, 6)
    }
}

/// The Sessions lens: every state is a sentence (loading, can't show, failed with Try Again, none yet), then the list.
struct AgentSessionsView: View {
    @Bindable var model: AgentSessionsModel

    var body: some View {
        Group {
            switch model.phase {
            case .loading:
                StateView.loading()
            case .unavailable:
                StateView.empty(
                    symbol: "exclamationmark.circle", title: LocalizedStringResource(stringLiteral: AgentSessionsText.unavailableTitle),
                    message: LocalizedStringResource(stringLiteral: AgentSessionsText.unavailableBody)
                )
            case let .failed(error):
                StateView.failure(error) { Task { await model.load() } }
            case .ready where model.sessions.isEmpty:
                StateView.empty(
                    symbol: AgentsLens.sessions.symbolName, title: LocalizedStringResource(stringLiteral: AgentSessionsText.emptyTitle),
                    message: LocalizedStringResource(stringLiteral: AgentSessionsText.emptyBody)
                )
            case .ready:
                List(model.sessions, id: \.sessionID) { AgentSessionRow(receipt: $0) }
            }
        }
        .task { await model.load() }
        .accessibilityIdentifier("agents.sessions")
    }
}
