import PlumbClient

/// A backend that can write a Change Report (`documents.changeReport`) and give the line-by-line changes
/// (`documents.diff`). Its own small protocol, so other backends and test doubles need no change; the Change Report
/// asks the backend `as? ChangeReporting` once and says so in plain words when it can't.
public protocol ChangeReporting: Sendable {
    /// What changed in one document between two versions.
    func documentsChangeReport(_ params: DocumentsChangeReportParams) async throws -> ChangeReport
    /// The lines that changed between the same two versions.
    func documentsDiff(_ params: DocumentsDiffParams) async throws -> DocumentDiff
}

extension PlumbClientShellBackend: ChangeReporting {
    public func documentsChangeReport(_ params: DocumentsChangeReportParams) async throws -> ChangeReport {
        do {
            return try await client.api.documentsChangeReport(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }

    public func documentsDiff(_ params: DocumentsDiffParams) async throws -> DocumentDiff {
        do {
            return try await client.api.documentsDiff(params)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
