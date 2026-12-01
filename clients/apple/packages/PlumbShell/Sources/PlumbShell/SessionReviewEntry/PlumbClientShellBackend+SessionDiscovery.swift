import PlumbClient

extension PlumbClientShellBackend: SessionDiscoveryBackend {
    public func sessionsDiscover(_ params: SessionsDiscoverParams) async throws -> SessionsDiscoverResult {
        do {
            return try await client.api.sessionsDiscover(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as ShellError {
            throw error
        } catch {
            throw ShellError(client: error)
        }
    }
}
