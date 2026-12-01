import Foundation
import PlumbClient
import PlumbCore

/// The shell's backend over one `PlumbClient` (AM1 7: Swift is a client; the daemon owns every fact).
///
/// - Reads add a fresh trace id; writes keep the caller's idempotency key and add a fresh trace id (S50). Every
///   request's trace id is logged with `PlumbLog` next to the method.
/// - List ops send an explicit limit (default 50) and follow `next_cursor` to the end (S9, S10), returning one
///   merged result.
/// - Every failure is thrown as `ShellError` (never the daemon's English message).
/// - Subscriptions map `PlumbSubscriptionUpdate` to `ShellTopicUpdate`; a refetch after a gap, which the client
///   reports as a second snapshot, is announced with `.reset` first.
public struct PlumbClientShellBackend: ShellBackend {
    /// The capabilities the Mac shell announces in `session.hello`.
    public static let capabilities: [ClientCapability] = [.localFiles, .openInEditor, .nativeNotifications, .quickLook]

    /// The reset reason the backend reports for a gap: the client refetched because deltas were missing.
    public static let gapReset = SubResetReason(rawValue: "gap")

    /// The page size used when a caller sets no limit (S9).
    public static let defaultPageLimit: Int64 = 50

    /// Documents pages are as big as the daemon allows (200): the list is walked to the end for the table.
    public static let documentsPageLimit: Int64 = 200

    public let client: PlumbClient
    private let writeMeta: WriteMetaFactory
    private let pageLimit: Int64

    public init(client: PlumbClient, writeMeta: WriteMetaFactory = WriteMetaFactory(), pageLimit: Int64 = PlumbClientShellBackend.defaultPageLimit) {
        self.client = client
        self.writeMeta = writeMeta
        self.pageLimit = pageLimit
    }

    /// A backend over a new client; call `start()` to connect.
    public init(configuration: PlumbClientConfiguration, writeMeta: WriteMetaFactory = WriteMetaFactory()) {
        self.init(client: PlumbClient(configuration: configuration), writeMeta: writeMeta)
    }

    /// A backend for the app: `-PlumbSocket <path>` when given, else the standard socket.
    public init(launchOptions: ShellLaunchOptions, writeMeta: WriteMetaFactory = WriteMetaFactory()) {
        self.init(configuration: Self.configuration(for: launchOptions), writeMeta: writeMeta)
    }

    /// Client configuration for the shell.
    public static func configuration(
        for launchOptions: ShellLaunchOptions,
        reconnect: ReconnectPolicy = ReconnectPolicy()
    ) -> PlumbClientConfiguration {
        PlumbClientConfiguration(
            endpoint: .unix(path: launchOptions.socketPath ?? standardSocketPath()),
            client: ClientInfo(name: "plumb-mac", version: appVersion, platform: "macos", build: appBuild),
            capabilities: capabilities,
            reconnect: reconnect
        )
    }

    /// `<data>/run/plumb.sock`: `$PLUMB_DATA_DIR` (set by `make` for each worktree), else
    /// `~/Library/Application Support/Plumb`.
    public static func standardSocketPath(environment: [String: String] = ProcessInfo.processInfo.environment) -> String {
        let data = if let explicit = environment["PLUMB_DATA_DIR"], !explicit.isEmpty {
            URL(fileURLWithPath: explicit, isDirectory: true)
        } else {
            URL.applicationSupportDirectory.appending(path: "Plumb", directoryHint: .isDirectory)
        }
        return data.appending(path: "run/plumb.sock").path
    }

    private static var appVersion: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0"
    }

    private static var appBuild: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "0"
    }

    // MARK: Connection

    /// Starts connecting (idempotent).
    public func start() async {
        await client.start()
    }

    /// Stops the client for good.
    public func stop() async {
        await client.stop()
    }

    /// Connection states for `ConnectionModel`.
    public func connectionStates() async -> AsyncStream<PlumbConnectionState> {
        await client.states()
    }

    // MARK: Repositories and scopes

    public func reposList(_ params: ReposListParams) async throws -> ReposListResult {
        var params = params
        params.meta = readMeta(params.meta)
        trace(PlumbMethod.reposList, params.meta?.traceID)
        let first = params
        let pages = try await PagedFetch.pages(from: first.cursor, fetch: { cursor in
            var page = first
            page.cursor = cursor
            page.limit = first.limit ?? pageLimit
            return try await perform { try await client.api.reposList(page) }
        }, next: \.nextCursor)
        return .merged(pages)
    }

    public func reposSummary(_ params: ReposSummaryParams) async throws -> ReposSummary {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.reposSummary, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.reposSummary(sent) }
    }

    public func reposReconcile(_ params: ReposReconcileParams) async throws -> ReconcileResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.reposReconcile)
        let sent = params
        return try await perform { try await client.api.reposReconcile(sent) }
    }

    public func reposUpgradeIndex(_ params: ReposUpgradeIndexParams) async throws -> IndexUpgradeResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.reposUpgradeIndex)
        let sent = params
        return try await perform { try await client.api.reposUpgradeIndex(sent) }
    }

    public func reposSetWatching(_ params: ReposSetWatchingParams) async throws -> WatchingResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.reposSetWatching)
        let sent = params
        return try await perform { try await client.api.reposSetWatching(sent) }
    }

    public func scopesList(_ params: ScopesListParams) async throws -> ScopesListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.scopesList, params.meta?.traceID)
        let first = params
        let pages = try await PagedFetch.pages(from: first.cursor, fetch: { cursor in
            var page = first
            page.cursor = cursor
            page.limit = first.limit ?? pageLimit
            return try await perform { try await client.api.scopesList(page) }
        }, next: \.nextCursor)
        return .merged(pages)
    }

    // MARK: Today

    public func todayGet(_ params: TodayGetParams) async throws -> TodaySummary {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.todayGet, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.todayGet(sent) }
    }

    public func todayList(_ params: TodayListParams) async throws -> TodayListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.todayList, params.meta?.traceID)
        let first = params
        let pages = try await PagedFetch.pages(from: first.cursor, fetch: { cursor in
            var page = first
            page.cursor = cursor
            page.limit = first.limit ?? pageLimit
            return try await perform { try await client.api.todayList(page) }
        }, next: \.nextCursor)
        return .merged(pages)
    }

    public func todayAck(_ params: TodayAckParams) async throws -> JudgmentResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.todayAck)
        let sent = params
        return try await perform { try await client.api.todayAck(sent) }
    }

    // MARK: Findings and judgments

    public func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.findingsList, params.meta?.traceID)
        let first = params
        let pages = try await PagedFetch.pages(from: first.cursor, fetch: { cursor in
            var page = first
            page.cursor = cursor
            page.limit = first.limit ?? pageLimit
            return try await perform { try await client.api.findingsList(page) }
        }, next: \.nextCursor)
        return .merged(pages)
    }

    public func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        var params = params
        params.meta = readMeta(params.meta)
        trace(PlumbMethod.findingsGet, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.findingsGet(sent) }
    }

    public func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.findingsSetState)
        let sent = params
        return try await perform { try await client.api.findingsSetState(sent) }
    }

    public func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.judgmentsUndo)
        let sent = params
        return try await perform { try await client.api.judgmentsUndo(sent) }
    }

    public func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.documentsAnnotate)
        let sent = params
        return try await perform { try await client.api.documentsAnnotate(sent) }
    }

    // MARK: Documents and Timeline

    public func documentsList(_ params: DocumentsListParams) async throws -> DocumentsListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.documentsList, params.meta?.traceID)
        let first = params
        let pages = try await PagedFetch.pages(from: first.cursor, fetch: { cursor in
            var page = first
            page.cursor = cursor
            page.limit = first.limit ?? Self.documentsPageLimit
            return try await perform { try await client.api.documentsList(page) }
        }, next: \.nextCursor)
        return .merged(pages)
    }

    public func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.documentsSource, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.documentsSource(sent) }
    }

    public func filesPage(_ params: FilesPageParams) async throws -> FilesPageResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.filesPage, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.filesPage(sent) }
    }

    public func foldersList(_ params: FoldersListParams) async throws -> FoldersListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.foldersList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.foldersList(sent) }
    }

    public func codePeek(_ params: CodePeekParams) async throws -> CodePeek {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.codePeek, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.codePeek(sent) }
    }

    /// One page: the Timeline model owns the paging (see `ShellBackend.timelineList`).
    public func timelineList(_ params: TimelineListParams) async throws -> TimelineListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.timelineList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.timelineList(sent) }
    }

    public func historyStatus(_ params: HistoryStatusParams) async throws -> HistoryStatusResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.historyStatus, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.historyStatus(sent) }
    }

    public func historyDeepen(_ params: HistoryDeepenParams) async throws -> HistoryDeepenResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.historyDeepen)
        let sent = params
        return try await perform { try await client.api.historyDeepen(sent) }
    }

    // MARK: Systems, Decisions and Ideas (one page each; the list model owns the paging)

    public func systemsList(_ params: SystemsListParams) async throws -> SystemsListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.systemsList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.systemsList(sent) }
    }

    public func decisionsList(_ params: DecisionsListParams) async throws -> DecisionsListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.decisionsList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.decisionsList(sent) }
    }

    public func ideasList(_ params: IdeasListParams) async throws -> IdeasListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.ideasList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.ideasList(sent) }
    }

    public func systemsGet(_ params: SystemsGetParams) async throws -> SystemsGetResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.systemsGet, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.systemsGet(sent) }
    }

    public func decisionsGet(_ params: DecisionsGetParams) async throws -> DecisionsGetResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        trace(PlumbMethod.decisionsGet, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.decisionsGet(sent) }
    }

    public func decisionsSetWatch(_ params: DecisionsSetWatchParams) async throws -> DecisionsSetWatchResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.decisionsSetWatch)
        let sent = params
        return try await perform { try await client.api.decisionsSetWatch(sent) }
    }

    public func directivesList(_ params: DirectivesListParams) async throws -> DirectivesListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.directivesList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.directivesList(sent) }
    }

    public func rulesCatalog(_ params: RulesCatalogParams) async throws -> RulesCatalogResult {
        var params = params
        params.meta = readMeta(params.meta)
        trace(PlumbMethod.rulesCatalog, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.rulesCatalog(sent) }
    }

    public func settingsGet(_ params: SettingsGetParams) async throws -> SettingsState {
        var params = params
        params.meta = readMeta(params.meta)
        trace(PlumbMethod.settingsGet, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.settingsGet(sent) }
    }

    public func settingsUpdate(_ params: SettingsUpdateParams) async throws -> SettingsUpdateResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.settingsUpdate)
        let sent = params
        return try await perform { try await client.api.settingsUpdate(sent) }
    }

    public func refusalsAnalyse(_ params: RefusalsAnalyseParams) async throws -> RefusalsAnalyseResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.refusalsAnalyse, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.refusalsAnalyse(sent) }
    }

    public func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.refutationsRecord)
        let sent = params
        return try await perform { try await client.api.refutationsRecord(sent) }
    }

    public func stacksList(_ params: StacksListParams) async throws -> StacksListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.stacksList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.stacksList(sent) }
    }

    public func annotationsStatus(_ params: AnnotationsStatusParams) async throws -> AnnotationsStatusResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.annotationsStatus, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.annotationsStatus(sent) }
    }

    public func annotationsExportPreview(_ params: AnnotationsExportPreviewParams) async throws -> AnnotationsExportPreview {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.annotationsExportPreview, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.annotationsExportPreview(sent) }
    }

    public func annotationsExport(_ params: AnnotationsExportParams) async throws -> AnnotationsExportResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.annotationsExport)
        let sent = params
        return try await perform { try await client.api.annotationsExport(sent) }
    }

    public func annotationsList(_ params: AnnotationsListParams) async throws -> AnnotationsListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.repoID)
        trace(PlumbMethod.annotationsList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.annotationsList(sent) }
    }

    public func annotationsRevoke(_ params: AnnotationsRevokeParams) async throws -> AnnotationsRevokeResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.annotationsRevoke)
        let sent = params
        return try await perform { try await client.api.annotationsRevoke(sent) }
    }

    public func ledgerExport(_ params: LedgerExportParams) async throws -> LedgerExportResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.ledgerExport)
        let sent = params
        return try await perform { try await client.api.ledgerExport(sent) }
    }

    public func ledgerImport(_ params: LedgerImportParams) async throws -> LedgerImportResult {
        var params = params
        params.meta = stamp(params.meta, PlumbMethod.ledgerImport)
        let sent = params
        return try await perform { try await client.api.ledgerImport(sent) }
    }

    public func findingsPage(_ params: FindingsListParams) async throws -> FindingsListResult {
        var params = params
        params.meta = readMeta(params.meta, repoID: params.scope.repoID)
        params.limit = params.limit ?? pageLimit
        trace(PlumbMethod.findingsList, params.meta?.traceID)
        let sent = params
        return try await perform { try await client.api.findingsList(sent) }
    }

    // MARK: Topics

    public func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        let client = client
        let params = topic.params
        return AsyncThrowingStream { continuation in
            let task = Task {
                var delivered = false
                var awaitingSnapshot = false
                do {
                    for try await update in await client.subscribe(params) {
                        switch update {
                        case let .snapshot(result):
                            if delivered, !awaitingSnapshot {
                                continuation.yield(.reset(Self.gapReset))
                            }
                            delivered = true
                            awaitingSnapshot = false
                            continuation.yield(.snapshot(result.snapshot))
                        case let .event(event):
                            continuation.yield(.event(event.data))
                        case let .reset(reason):
                            awaitingSnapshot = true
                            continuation.yield(.reset(reason))
                        }
                    }
                    continuation.finish()
                } catch is CancellationError {
                    continuation.finish()
                } catch {
                    continuation.finish(throwing: ShellError(client: error))
                }
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    // MARK: Helpers

    private func readMeta(_ meta: RequestMeta?, repoID: String? = nil) -> RequestMeta {
        writeMeta.read(meta, repoID: repoID)
    }

    private func stamp(_ meta: WriteMeta, _ method: String) -> WriteMeta {
        let stamped = writeMeta.stamped(meta)
        trace(method, stamped.traceID)
        return stamped
    }

    private func trace(_ method: String, _ traceID: String?) {
        PlumbLog.core.debug("request \(method, privacy: .public) trace \(traceID ?? "-", privacy: .public)")
    }

    private func perform<Result: Sendable>(_ call: () async throws -> Result) async throws -> Result {
        do {
            return try await call()
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            throw ShellError(client: error)
        }
    }
}
