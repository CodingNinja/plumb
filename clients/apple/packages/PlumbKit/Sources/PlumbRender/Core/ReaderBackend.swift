import PlumbClient

/// Everything the reader asks plumbd for: one async method per generated op the reader needs, plus the
/// documents.detail subscription (decisions/m6b-01-reader-backend.md). It takes and returns only generated plumb.v1
/// types (and PlumbClient's subscription stream, whose updates carry generated types), so it stays a thin seam:
/// PlumbClientReaderBackend forwards to PlumbClient, FixtureReaderBackend replays fixtures-demo. Writes are
/// human-only and carry `_meta.idempotency_key` in their WriteMeta.
public protocol ReaderBackend: Sendable {
    // Reader area (plumb.v1.1).
    func documentsGet(_ params: DocumentsGetParams) async throws -> DocumentDetail
    func documentsRender(_ params: DocumentsRenderParams) async throws -> RenderPage
    func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage
    func documentsOverlays(_ params: DocumentsOverlaysParams) async throws -> DocumentOverlays
    func documentsSectionDiff(_ params: DocumentsSectionDiffParams) async throws -> SectionDiff
    func documentsConnections(_ params: DocumentsConnectionsParams) async throws -> ConnectionsResult
    func documentsHistory(_ params: DocumentsHistoryParams) async throws -> HistoryResult
    func documentsVerification(_ params: DocumentsVerificationParams) async throws -> VerificationInfo
    func documentsVerify(_ params: DocumentsVerifyParams) async throws -> VerifyResult
    func documentsImplementation(_ params: DocumentsImplementationParams) async throws -> ImplementationResult
    func claimsGet(_ params: ClaimsGetParams) async throws -> ClaimDetail
    func codePeek(_ params: CodePeekParams) async throws -> CodePeek
    func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult

    // Shell area ops the reader also uses.
    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult
    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail
    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult
    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult

    /// documents.detail: a `.snapshot` (DocumentDetail), then `.event`s (document.updated.v1, content_changed.v1,
    /// overlays_changed.v1, deleted.v1); `.reset` is followed by a fresh `.snapshot`. Ends when the consumer stops.
    func subscribeDocumentsDetail(_ params: DocumentDetailTopicParams, cursor: String?) async -> PlumbSubscription

    /// index.progress for one repository: a `.snapshot` (IndexProgressSnapshot), then index.progress.v1 and
    /// index.idle.v1 events. The reader follows it only while it shows "Still indexing" (b2-16).
    func subscribeIndexProgress(_ params: IndexProgressTopicParams) async -> PlumbSubscription
}

public extension ReaderBackend {
    /// A backend with no live index (fixtures, tests): the stream ends at once, so an indexing state stays until the
    /// user leaves it.
    func subscribeIndexProgress(_: IndexProgressTopicParams) async -> PlumbSubscription {
        PlumbSubscription { $0.finish() }
    }
}
