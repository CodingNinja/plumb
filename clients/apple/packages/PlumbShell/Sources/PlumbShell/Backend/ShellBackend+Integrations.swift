import PlumbClient

/// A backend that can answer the Repository page's Integrations tab (`repos.integrations`, `repos.removeIntegration`).
/// Its own small protocol, so other areas' test doubles need no change; the tab asks the backend `as? RepositoryIntegrations`.
public protocol RepositoryIntegrations: Sendable {
    /// How Plumb is connected to the repository, and what it keeps.
    func reposIntegrations(_ params: ReposIntegrationsParams) async throws -> RepoIntegrations
    /// Takes one connection out (or, with `preview`, shows what would go).
    func reposRemoveIntegration(_ params: ReposRemoveIntegrationParams) async throws -> RepoRemoveIntegrationResult
}

extension PlumbClientShellBackend: RepositoryIntegrations {
    public func reposIntegrations(_ params: ReposIntegrationsParams) async throws -> RepoIntegrations {
        do {
            return try await client.api.reposIntegrations(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }

    public func reposRemoveIntegration(_ params: ReposRemoveIntegrationParams) async throws -> RepoRemoveIntegrationResult {
        do {
            return try await client.api.reposRemoveIntegration(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
