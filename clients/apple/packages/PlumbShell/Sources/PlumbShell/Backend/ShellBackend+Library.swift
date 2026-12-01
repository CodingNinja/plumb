import PlumbClient

/// Backends that predate the Documents and Timeline screens (the test doubles of other areas) answer these two
/// reads with `unavailable`, so adding them to `ShellBackend` broke nothing (decisions/mp-17-library-backend.md).
/// The real backend and the fixture backend override them.
public extension ShellBackend {
    func documentsList(_: DocumentsListParams) async throws -> DocumentsListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func timelineList(_: TimelineListParams) async throws -> TimelineListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func historyStatus(_: HistoryStatusParams) async throws -> HistoryStatusResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func historyDeepen(_: HistoryDeepenParams) async throws -> HistoryDeepenResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func documentsSource(_: DocumentsSourceParams) async throws -> SourcePage {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func filesPage(_: FilesPageParams) async throws -> FilesPageResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func foldersList(_: FoldersListParams) async throws -> FoldersListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func codePeek(_: CodePeekParams) async throws -> CodePeek {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }
}

/// The same for the Systems, Decisions and Ideas lists (b2-11): a backend that predates them answers `unavailable`.
public extension ShellBackend {
    func systemsList(_: SystemsListParams) async throws -> SystemsListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func decisionsList(_: DecisionsListParams) async throws -> DecisionsListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func ideasList(_: IdeasListParams) async throws -> IdeasListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func directivesList(_: DirectivesListParams) async throws -> DirectivesListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func stacksList(_: StacksListParams) async throws -> StacksListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }
}

/// And for the two detail reads of the designed screens (b2-07).
public extension ShellBackend {
    func systemsGet(_: SystemsGetParams) async throws -> SystemsGetResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func decisionsGet(_: DecisionsGetParams) async throws -> DecisionsGetResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func decisionsSetWatch(_: DecisionsSetWatchParams) async throws -> DecisionsSetWatchResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }
}

public extension ShellBackend {
    /// A backend without a one-page read answers with the whole walk (the fixture backend has a few findings).
    func findingsPage(_ params: FindingsListParams) async throws -> FindingsListResult {
        try await findingsList(params)
    }
}

/// And for "Why did it say no?" (b2-30): a backend that predates it answers `unavailable`.
public extension ShellBackend {
    func refusalsAnalyse(_: RefusalsAnalyseParams) async throws -> RefusalsAnalyseResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func refutationsRecord(_: RefutationsRecordParams) async throws -> JudgmentResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }
}

/// And for the rebuild of a repository's saved results (ix-01).
public extension ShellBackend {
    func reposUpgradeIndex(_: ReposUpgradeIndexParams) async throws -> IndexUpgradeResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }
}

/// And for the list of checks and the switch on each (Settings, Checks): a backend that predates them answers like a
/// daemon that does not know the method, so the pane says to restart Plumb instead of "not connected".
public extension ShellBackend {
    func rulesCatalog(_: RulesCatalogParams) async throws -> RulesCatalogResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
    }

    func settingsGet(_: SettingsGetParams) async throws -> SettingsState {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
    }

    func settingsUpdate(_: SettingsUpdateParams) async throws -> SettingsUpdateResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
    }
}

/// Annotations and ledger export/import (an-01): a backend that predates them answers `unavailable`.
public extension ShellBackend {
    func annotationsStatus(_: AnnotationsStatusParams) async throws -> AnnotationsStatusResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func annotationsExportPreview(_: AnnotationsExportPreviewParams) async throws -> AnnotationsExportPreview {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func annotationsExport(_: AnnotationsExportParams) async throws -> AnnotationsExportResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func annotationsList(_: AnnotationsListParams) async throws -> AnnotationsListResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func annotationsRevoke(_: AnnotationsRevokeParams) async throws -> AnnotationsRevokeResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func ledgerExport(_: LedgerExportParams) async throws -> LedgerExportResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }

    func ledgerImport(_: LedgerImportParams) async throws -> LedgerImportResult {
        throw ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.protocolFault, retryable: false)
    }
}
