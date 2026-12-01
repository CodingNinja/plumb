import Foundation
import PlumbClient

/// ReaderBackend over the PlumbClient actor (AM1 5.4, 5.5): requests go through `client.api`, so Task cancellation
/// sends `$/cancel` and a dropped connection throws `PlumbClientError.connectionLost` (requests are never resent);
/// documents.detail goes through `client.subscribe`, which maps daemon sub ids, resumes after reconnects and yields
/// `.snapshot`, `.event` and `.reset`. Every request carries `_meta.trace_id` (S50), a caller's own id kept. Writes
/// keep the caller's idempotency key (a human action makes one key per intent).
///
/// documents.render answers with the page itself (RenderPage has no stream handle in plumb.v1.1), so there is no
/// stream to follow (S22); PlumbClient has no binary frames yet.
public struct PlumbClientReaderBackend: ReaderBackend {
    private let api: PlumbV1Client
    private let subscribe: @Sendable (DocumentDetailTopicParams, String?) async -> PlumbSubscription
    private let subscribeProgress: (@Sendable (IndexProgressTopicParams) async -> PlumbSubscription)?
    private let makeTraceID: @Sendable () -> String

    public init(client: PlumbClient, traceID: @escaping @Sendable () -> String = { UUID().uuidString.lowercased() }) {
        self.init(
            api: client.api,
            subscribe: { params, cursor in await client.subscribeDocumentsDetail(params, cursor: cursor) },
            subscribeProgress: { params in await client.subscribeIndexProgress(params) },
            traceID: traceID
        )
    }

    /// The seam tests use: any transport for requests, any source for the subscription.
    init(
        api: PlumbV1Client,
        subscribe: @escaping @Sendable (DocumentDetailTopicParams, String?) async -> PlumbSubscription,
        subscribeProgress: (@Sendable (IndexProgressTopicParams) async -> PlumbSubscription)? = nil,
        traceID: @escaping @Sendable () -> String
    ) {
        self.api = api
        self.subscribe = subscribe
        self.subscribeProgress = subscribeProgress
        makeTraceID = traceID
    }

    public func subscribeIndexProgress(_ params: IndexProgressTopicParams) async -> PlumbSubscription {
        guard let subscribeProgress else { return PlumbSubscription { $0.finish() } }
        return await subscribeProgress(params)
    }

    public func documentsGet(_ params: DocumentsGetParams) async throws -> DocumentDetail {
        try await api.documentsGet(read(params, \.meta))
    }

    public func documentsRender(_ params: DocumentsRenderParams) async throws -> RenderPage {
        try await api.documentsRender(read(params, \.meta))
    }

    public func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage {
        try await api.documentsSource(read(params, \.meta))
    }

    public func documentsOverlays(_ params: DocumentsOverlaysParams) async throws -> DocumentOverlays {
        try await api.documentsOverlays(read(params, \.meta))
    }

    public func documentsSectionDiff(_ params: DocumentsSectionDiffParams) async throws -> SectionDiff {
        try await api.documentsSectionDiff(read(params, \.meta))
    }

    public func documentsConnections(_ params: DocumentsConnectionsParams) async throws -> ConnectionsResult {
        try await api.documentsConnections(read(params, \.meta))
    }

    public func documentsHistory(_ params: DocumentsHistoryParams) async throws -> HistoryResult {
        try await api.documentsHistory(read(params, \.meta))
    }

    public func documentsVerification(_ params: DocumentsVerificationParams) async throws -> VerificationInfo {
        try await api.documentsVerification(read(params, \.meta))
    }

    public func documentsVerify(_ params: DocumentsVerifyParams) async throws -> VerifyResult {
        try await api.documentsVerify(write(params, \.meta))
    }

    public func documentsImplementation(_ params: DocumentsImplementationParams) async throws -> ImplementationResult {
        try await api.documentsImplementation(read(params, \.meta))
    }

    public func claimsGet(_ params: ClaimsGetParams) async throws -> ClaimDetail {
        try await api.claimsGet(read(params, \.meta))
    }

    public func codePeek(_ params: CodePeekParams) async throws -> CodePeek {
        try await api.codePeek(read(params, \.meta))
    }

    public func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult {
        try await api.refutationsRecord(write(params, \.meta))
    }

    public func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        try await api.findingsList(read(params, \.meta))
    }

    public func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        try await api.findingsGet(read(params, \.meta))
    }

    public func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        try await api.findingsSetState(write(params, \.meta))
    }

    public func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        try await api.judgmentsUndo(write(params, \.meta))
    }

    public func subscribeDocumentsDetail(_ params: DocumentDetailTopicParams, cursor: String?) async -> PlumbSubscription {
        await subscribe(params, cursor)
    }

    /// `params` with `_meta.trace_id` set when the caller did not set one.
    private func read<P>(_ params: P, _ meta: WritableKeyPath<P, RequestMeta?>) -> P {
        var params = params
        var value = params[keyPath: meta] ?? RequestMeta()
        if value.traceID == nil {
            value.traceID = makeTraceID()
        }
        params[keyPath: meta] = value
        return params
    }

    private func write<P>(_ params: P, _ meta: WritableKeyPath<P, WriteMeta>) -> P {
        var params = params
        if params[keyPath: meta].traceID == nil {
            params[keyPath: meta].traceID = makeTraceID()
        }
        return params
    }
}
