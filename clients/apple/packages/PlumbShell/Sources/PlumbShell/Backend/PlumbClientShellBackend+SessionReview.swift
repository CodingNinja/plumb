import Foundation
import PlumbClient

extension PlumbClientShellBackend: SessionReviewBackend {
    public func sessionsImport(_ params: SessionsImportParams) async throws -> SessionsImportResult {
        var params = params
        params.meta = writeMetaStamped(params.meta)
        let sent = params
        return try await sessionReviewCall { try await self.client.api.sessionsImport(sent) }
    }

    public func sessionsReview(_ params: SessionsReviewParams) async throws -> SessionsReviewResult {
        var params = params
        params.meta = WriteMetaFactory().read(params.meta)
        let sent = params
        return try await sessionReviewCall { try await self.client.api.sessionsReview(sent) }
    }

    public func sessionsWhy(_ params: SessionsWhyParams) async throws -> SessionsWhyResult {
        var params = params
        params.meta = WriteMetaFactory().read(params.meta)
        let sent = params
        return try await sessionReviewCall { try await self.client.api.sessionsWhy(sent) }
    }

    private func writeMetaStamped(_ meta: WriteMeta) -> WriteMeta { WriteMetaFactory().stamped(meta) }

    private func sessionReviewCall<T>(_ call: () async throws -> T) async throws -> T {
        do {
            return try await call()
        } catch is CancellationError {
            throw CancellationError()
        } catch let error as ShellError {
            throw error
        } catch {
            throw ShellError(client: error)
        }
    }
}
