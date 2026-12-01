import PlumbClient

/// A backend that can answer the Repository page's Briefing (`repos.briefing`). Its own small protocol, not a
/// `ShellBackend` requirement: the test doubles of other areas need no change, and the Briefing tab asks the backend
/// `as? RepositoryBriefing` once. A host whose backend can't answer shows a calm sentence instead.
public protocol RepositoryBriefing: Sendable {
    /// The first look at the repository: what it is, what is out of date, what to read first.
    func reposBriefing(_ params: ReposBriefingParams) async throws -> RepoBriefing
}

extension PlumbClientShellBackend: RepositoryBriefing {
    public func reposBriefing(_ params: ReposBriefingParams) async throws -> RepoBriefing {
        do {
            return try await client.api.reposBriefing(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
