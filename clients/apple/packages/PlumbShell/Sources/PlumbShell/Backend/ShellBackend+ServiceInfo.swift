import PlumbClient

/// A backend that can say where Plumb keeps its data and start Plumb afresh (`service.info`, `service.reset`;
/// Settings › Advanced). Its own small protocol: a host whose backend can't (the fixture backend) shows the pane
/// with these parts unavailable, and other areas' test doubles need no change.
public protocol ServiceAdvancing: Sendable {
    /// Where Plumb keeps its data, how big it is, and which version runs.
    func serviceInfo(_ params: ServiceInfoParams) async throws -> ServiceInfoResult
    /// Deletes the index and Plumb's own settings so it rebuilds from the repositories. Judgments only when asked.
    func serviceReset(_ params: ServiceResetParams) async throws -> ServiceResetResult
}

extension PlumbClientShellBackend: ServiceAdvancing {
    public func serviceInfo(_ params: ServiceInfoParams) async throws -> ServiceInfoResult {
        var params = params
        params.meta = WriteMetaFactory().read(params.meta)
        let sent = params
        return try await Self.mappedServiceCall { try await client.api.serviceInfo(sent) }
    }

    public func serviceReset(_ params: ServiceResetParams) async throws -> ServiceResetResult {
        var params = params
        params.meta = WriteMetaFactory().stamped(params.meta)
        let sent = params
        return try await Self.mappedServiceCall { try await client.api.serviceReset(sent) }
    }

    private static func mappedServiceCall<Result: Sendable>(_ call: () async throws -> Result) async throws -> Result {
        do {
            return try await call()
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
