import PlumbClient

/// A backend that can answer what has left this Mac and delete the activity record (Settings › Privacy):
/// `privacy.egress` and `privacy.deleteActivity`. Its own small protocol, like `RepositoryManaging`: a host whose
/// backend can't (the fixture backend) shows the pane saying Plumb can't be reached.
public protocol PrivacyManaging: Sendable {
    /// Everything Plumb has sent off this Mac in the last `days` days, newest first, and the week's byte total.
    func privacyEgress(_ params: PrivacyEgressParams) async throws -> PrivacyEgressResult
    /// Deletes the record of what Plumb and agents did. Documents, decisions and judgments stay.
    func privacyDeleteActivity(_ params: PrivacyDeleteActivityParams) async throws -> PrivacyDeleteActivityResult
}

extension PlumbClientShellBackend: PrivacyManaging {
    public func privacyEgress(_ params: PrivacyEgressParams) async throws -> PrivacyEgressResult {
        var params = params
        params.meta = WriteMetaFactory().read(params.meta)
        let sent = params
        return try await Self.privacyMapped { try await client.api.privacyEgress(sent) }
    }

    public func privacyDeleteActivity(_ params: PrivacyDeleteActivityParams) async throws -> PrivacyDeleteActivityResult {
        var params = params
        params.meta = WriteMetaFactory().stamped(params.meta)
        let sent = params
        return try await Self.privacyMapped { try await client.api.privacyDeleteActivity(sent) }
    }

    private static func privacyMapped<Result: Sendable>(_ call: () async throws -> Result) async throws -> Result {
        do {
            return try await call()
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
