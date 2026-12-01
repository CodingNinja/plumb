import PlumbClient

/// Everything the shell reads and writes, one async method per shell op of plumb.v1 plus the shell topics
/// (decisions/m7a-01-shell-backend.md). Params and results are the generated wire types; nothing here touches
/// repository files, SQLite or markdown (AM1 §7).
///
/// Implementations: `PlumbClientShellBackend` over one PlumbClient (m7a-03) and `FixtureShellBackend` over the
/// committed fixtures-demo answers (PlumbShellTestSupport).
///
/// Contract for every implementation:
/// - Reads keep the caller's `_meta` and add a fresh `trace_id` per request (S50) when the caller set none.
/// - Writes send the caller's `WriteMeta` unchanged except for a fresh `trace_id`. The caller makes the
///   `idempotency_key` with `WriteMetaFactory.newWrite(repoID:)`, once per intent, and reuses the same params only
///   to retry that intent (AM1 §5.4).
/// - List ops are called with an explicit `limit` and follow `next_cursor` (S9, S10).
/// - Every failure is thrown as `ShellError`.
public protocol ShellBackend: Sendable {

    // MARK: Repositories and scopes

    func reposList(_ params: ReposListParams) async throws -> ReposListResult
    func reposSummary(_ params: ReposSummaryParams) async throws -> ReposSummary
    func reposReconcile(_ params: ReposReconcileParams) async throws -> ReconcileResult
    /// Rebuilds the repository's saved results after the person agreed (ix-01): the daemon keeps a backup, builds a
    /// fresh set with progress in the activity popover, and puts the old ones back if that fails. Answers
    /// `unavailable` on a backend that predates it (ShellBackend+Library.swift).
    func reposUpgradeIndex(_ params: ReposUpgradeIndexParams) async throws -> IndexUpgradeResult
    func reposSetWatching(_ params: ReposSetWatchingParams) async throws -> WatchingResult
    func scopesList(_ params: ScopesListParams) async throws -> ScopesListResult

    // MARK: Today

    func todayGet(_ params: TodayGetParams) async throws -> TodaySummary
    func todayList(_ params: TodayListParams) async throws -> TodayListResult
    func todayAck(_ params: TodayAckParams) async throws -> JudgmentResult

    // MARK: Findings and judgments

    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult
    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail
    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult
    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult
    func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult

    // MARK: Documents and Timeline

    /// The Documents list of one scope: every page, merged (the list is a table, so the model wants all rows).
    func documentsList(_ params: DocumentsListParams) async throws -> DocumentsListResult
    /// One page of a document's source lines (the folder page shows a README with it, b2-40).
    func documentsSource(_ params: DocumentsSourceParams) async throws -> SourcePage
    /// What the index knows about one file (the file page, b2-43): the documents that link to or mention it, one page.
    func filesPage(_ params: FilesPageParams) async throws -> FilesPageResult
    /// The direct children of a folder, subfolders and every file, one page (the folder page, b2-48). The folder
    /// model follows `next_cursor` itself.
    func foldersList(_ params: FoldersListParams) async throws -> FoldersListResult
    /// The current lines of a file (the file page's code view, b2-43).
    func codePeek(_ params: CodePeekParams) async throws -> CodePeek
    /// One page of the Timeline, newest first. Unlike the other list ops this does NOT follow `next_cursor`: a
    /// repository's history is unbounded, so the Timeline model asks for the next page itself (S9).
    func timelineList(_ params: TimelineListParams) async throws -> TimelineListResult
    /// How far back Plumb has read this repository's history, and whether it is reading more now (fp-40g).
    func historyStatus(_ params: HistoryStatusParams) async throws -> HistoryStatusResult
    /// Starts reading older history: one step further, back to a date, or all of it (fp-40g).
    func historyDeepen(_ params: HistoryDeepenParams) async throws -> HistoryDeepenResult

    // MARK: Systems, Decisions and Ideas (basic list screens, b2-11)

    /// One page of a list, by key. These three do NOT follow `next_cursor`: the list model asks for the next page.
    func systemsList(_ params: SystemsListParams) async throws -> SystemsListResult
    func decisionsList(_ params: DecisionsListParams) async throws -> DecisionsListResult
    func ideasList(_ params: IdeasListParams) async throws -> IdeasListResult
    /// One system with its documents, decisions and ideas, and one decision with its options and what it replaced
    /// (the designed Systems and Decisions screens, b2-07).
    func systemsGet(_ params: SystemsGetParams) async throws -> SystemsGetResult
    func decisionsGet(_ params: DecisionsGetParams) async throws -> DecisionsGetResult
    /// Switches one of a decision's watches on or off, or adds one of the person's own from a phrase (dw-02). Answers
    /// `unavailable` on a backend that predates it (ShellBackend+Library.swift).
    func decisionsSetWatch(_ params: DecisionsSetWatchParams) async throws -> DecisionsSetWatchResult
    /// The Agent Context lists (b2-12): the rules the agent files give, and what each agent reads per folder.
    func directivesList(_ params: DirectivesListParams) async throws -> DirectivesListResult
    func stacksList(_ params: StacksListParams) async throws -> StacksListResult
    /// "Why did it say no?" (b2-30): the most likely source of an agent's refusal, and recording that its premise is not
    /// true. Both answer `unavailable` on a backend that predates them (ShellBackend+Library.swift).
    func refusalsAnalyse(_ params: RefusalsAnalyseParams) async throws -> RefusalsAnalyseResult
    func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult
    /// One page of `findings.list` (b2-11's Findings list; `findingsList` walks every page, which Today wants but a
    /// repository with tens of thousands of findings does not).
    func findingsPage(_ params: FindingsListParams) async throws -> FindingsListResult

    // MARK: Checks

    /// The packs of checks Plumb has installed and every check in them (Settings, Checks). Describes the software, so
    /// it takes no repository. Answers `unavailable` on a backend that predates it (ShellBackend+Library.swift).
    func rulesCatalog(_ params: RulesCatalogParams) async throws -> RulesCatalogResult
    /// The service's settings, and a change to them (`settings.get`, `settings.update`): Settings, Checks keeps which
    /// checks are turned off in `checks.off`. Both answer like an old daemon on a backend that predates them
    /// (ShellBackend+Library.swift).
    func settingsGet(_ params: SettingsGetParams) async throws -> SettingsState
    func settingsUpdate(_ params: SettingsUpdateParams) async throws -> SettingsUpdateResult

    // MARK: Annotations and the ledger (Settings › Annotations)

    func annotationsStatus(_ params: AnnotationsStatusParams) async throws -> AnnotationsStatusResult
    func annotationsExportPreview(_ params: AnnotationsExportPreviewParams) async throws -> AnnotationsExportPreview
    func annotationsExport(_ params: AnnotationsExportParams) async throws -> AnnotationsExportResult
    func annotationsList(_ params: AnnotationsListParams) async throws -> AnnotationsListResult
    func annotationsRevoke(_ params: AnnotationsRevokeParams) async throws -> AnnotationsRevokeResult
    func ledgerExport(_ params: LedgerExportParams) async throws -> LedgerExportResult
    func ledgerImport(_ params: LedgerImportParams) async throws -> LedgerImportResult

    // MARK: Topics

    /// Snapshot, then deltas, for one shell topic. The stream finishes when the caller stops iterating or the
    /// backend stops for good (it then throws `ShellError`); reconnects are invisible except as `.reset` followed
    /// by a fresh `.snapshot`.
    func subscribe(_ topic: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error>
}
