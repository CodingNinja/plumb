import PlumbClient

/// A backend that can register a repository (`repos.add`, m89-07). It is its own small protocol, not a `ShellBackend`
/// requirement: the test doubles of other areas need no change, and the Add Repository flow asks the backend
/// `as? RepositoryAdding` once at start. A host whose backend can't add (the fixture backend) gets no working
/// File > Add Repository… (decisions/qa-12-add-repository.md).
public protocol RepositoryAdding: Sendable {
    /// Registers the repository (or folder) at `params.path` and starts reading it. Answers `already_added` when the
    /// folder was registered before; nothing changes then.
    func reposAdd(_ params: ReposAddParams) async throws -> RepoAddResult
}

extension PlumbClientShellBackend: RepositoryAdding {
    /// One Add Repository intent sends one idempotency key; a retry of the same intent reuses the same params.
    public func reposAdd(_ params: ReposAddParams) async throws -> RepoAddResult {
        var params = params
        params.meta = WriteMetaFactory().stamped(params.meta)
        let sent = params
        do {
            return try await client.api.reposAdd(sent)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}

/// A backend that can change and remove registered repositories (Settings › Repositories, b2-31b): `repos.update`,
/// `repos.remove` and `settings.schema`. Its own small protocol for the same reason as `RepositoryAdding`: a host whose
/// backend can't (the fixture backend) shows the pane's list and settings with these actions unavailable.
public protocol RepositoryManaging: Sendable {
    /// Changes how Plumb shows the repository (today its name); answers the row as the daemon now lists it.
    func reposUpdate(_ params: ReposUpdateParams) async throws -> RepoRow
    /// Stops watching the repository and deletes Plumb's index and cache for it. The folder is never touched.
    func reposRemove(_ params: ReposRemoveParams) async throws -> RepoRemoveResult
    /// The service settings' keys, kinds and ranges.
    func settingsSchema(_ params: SettingsSchemaParams) async throws -> SettingsSchemaResult
}

extension PlumbClientShellBackend: RepositoryManaging {
    public func reposUpdate(_ params: ReposUpdateParams) async throws -> RepoRow {
        var params = params
        params.meta = WriteMetaFactory().stamped(params.meta)
        let sent = params
        return try await Self.mapped { try await client.api.reposUpdate(sent) }
    }

    public func reposRemove(_ params: ReposRemoveParams) async throws -> RepoRemoveResult {
        var params = params
        params.meta = WriteMetaFactory().stamped(params.meta)
        let sent = params
        return try await Self.mapped { try await client.api.reposRemove(sent) }
    }

    public func settingsSchema(_ params: SettingsSchemaParams) async throws -> SettingsSchemaResult {
        try await Self.mapped { try await client.api.settingsSchema(params) }
    }

    /// The client's errors as `ShellError`, so every page words them the same way.
    private static func mapped<Result: Sendable>(_ call: () async throws -> Result) async throws -> Result {
        do {
            return try await call()
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
