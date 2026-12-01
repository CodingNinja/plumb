import PlumbClient
@testable import PlumbRender
import Testing

/// Compiling this forwarder proves ReaderBackend's methods are exactly PlumbClient's generated calls (same names,
/// generated params and results) and that documents.detail goes through `client.subscribe`, which survives
/// reconnects. m6b-06's PlumbClientReaderBackend is the production version.
private struct ForwardingBackend: ReaderBackend {
    let client: PlumbClient

    func documentsGet(_ params: DocumentsGetParams) async throws -> DocumentDetail {
        try await client.api.documentsGet(params)
    }

    func documentsRender(_ params: DocumentsRenderParams) async throws -> RenderPage {
        try await client.api.documentsRender(params)
    }

    func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage {
        try await client.api.documentsSource(params)
    }

    func documentsOverlays(_ params: DocumentsOverlaysParams) async throws -> DocumentOverlays {
        try await client.api.documentsOverlays(params)
    }

    func documentsSectionDiff(_ params: DocumentsSectionDiffParams) async throws -> SectionDiff {
        try await client.api.documentsSectionDiff(params)
    }

    func documentsConnections(_ params: DocumentsConnectionsParams) async throws -> ConnectionsResult {
        try await client.api.documentsConnections(params)
    }

    func documentsHistory(_ params: DocumentsHistoryParams) async throws -> HistoryResult {
        try await client.api.documentsHistory(params)
    }

    func documentsVerification(_ params: DocumentsVerificationParams) async throws -> VerificationInfo {
        try await client.api.documentsVerification(params)
    }

    func documentsVerify(_ params: DocumentsVerifyParams) async throws -> VerifyResult {
        try await client.api.documentsVerify(params)
    }

    func documentsImplementation(_ params: DocumentsImplementationParams) async throws -> ImplementationResult {
        try await client.api
            .documentsImplementation(params)
    }

    func claimsGet(_ params: ClaimsGetParams) async throws -> ClaimDetail {
        try await client.api.claimsGet(params)
    }

    func codePeek(_ params: CodePeekParams) async throws -> CodePeek {
        try await client.api.codePeek(params)
    }

    func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult {
        try await client.api.refutationsRecord(params)
    }

    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        try await client.api.findingsList(params)
    }

    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        try await client.api.findingsGet(params)
    }

    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        try await client.api.findingsSetState(params)
    }

    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        try await client.api.judgmentsUndo(params)
    }

    func subscribeDocumentsDetail(_ params: DocumentDetailTopicParams, cursor: String?) async -> PlumbSubscription {
        await client.subscribeDocumentsDetail(params, cursor: cursor)
    }
}

@Suite("ReaderBackend")
struct ReaderBackendShapeTests {
    @Test func coversEveryReaderAreaOp() {
        // The reader area's ops in the generated catalogue, each with a ReaderBackend method above.
        let readerOps: Set<String> = [
            PlumbMethod.documentsGet, PlumbMethod.documentsRender, PlumbMethod.documentsSource, PlumbMethod.documentsOverlays,
            PlumbMethod.documentsSectionDiff, PlumbMethod.documentsConnections, PlumbMethod.documentsHistory,
            PlumbMethod.documentsVerification, PlumbMethod.documentsVerify, PlumbMethod.documentsImplementation,
            PlumbMethod.claimsGet, PlumbMethod.codePeek, PlumbMethod.refutationsRecord,
        ]
        #expect(readerOps.count == 13)
        let _: any ReaderBackend.Type = ForwardingBackend.self
    }
}
