import Foundation
import Observation
import PlumbClient

/// Settings › Annotations: where the person's judgments live, sharing them with a team through the repository,
/// the rules and refutations they have recorded (with Revoke), judgments still waiting for their document, and
/// moving the ledger to another Mac. The daemon owns every value; this model reads and writes only through
/// `ShellBackend`, and every failure becomes a state the pane says in words, with the way out.
@MainActor
@Observable
final class AnnotationsSettingsModel {
    enum Phase: Equatable {
        case loading
        case ready
        /// No repository is added yet: there is nothing to share, but the ledger can still move.
        case noRepositories
        case failed(ShellError)
    }

    /// The repository's rules and refutations; they load after the status and may fail on their own.
    enum Annotations: Equatable {
        case loading
        case ready(AnnotationsListResult)
        case failed(ShellError)
    }

    /// The Export to Repository… sheet.
    enum ExportSheet: Equatable {
        case loadingPreview
        case preview(AnnotationsExportPreview)
        case exporting(AnnotationsExportPreview)
        case done(AnnotationsExportResult)
        /// The preview could not be made, or the file changed since it was shown; `Try Again` makes a new preview.
        case failed(ShellError, stale: Bool)
        /// Writing failed after the preview; Try Again repeats the export of the same preview.
        case exportFailed(AnnotationsExportPreview, ShellError)
    }

    enum Item: Equatable, Identifiable {
        case rule(ScopeRuleRow)
        case refutation(RefutationRow)

        var id: String {
            switch self {
            case let .rule(row): row.id
            case let .refutation(row): row.id
            }
        }

        var kind: AnnotationRevokeKind {
            switch self {
            case .rule: .rule
            case .refutation: .refutation
            }
        }
    }

    /// Revoke: confirm first, then revoke; a failure keeps the question open with Try Again.
    enum Revocation: Equatable {
        case confirming(Item)
        case revoking(Item)
        case failed(Item, ShellError)

        var item: Item {
            switch self {
            case let .confirming(item), let .revoking(item), let .failed(item, _): item
            }
        }
    }

    /// Move to another Mac.
    enum Ledger: Equatable {
        case idle
        case exporting(path: String)
        case exported(LedgerExportResult)
        case exportFailed(path: String, ShellError)
        /// Reading the file to say what importing it would do (a dry run: nothing changes).
        case checking(path: String)
        case readyToImport(path: String, LedgerImportResult)
        case importing(path: String)
        case imported(LedgerImportResult)
        case importFailed(path: String, ShellError, wasPreview: Bool)
    }

    private(set) var phase: Phase = .loading
    private(set) var repos: [RepoRow] = []
    private(set) var selection: String?
    private(set) var status: AnnotationsStatusResult?
    /// The status of the selected repository could not be read (the other repositories and the ledger still work).
    private(set) var statusProblem: ShellError?
    private(set) var annotations: Annotations = .loading
    var exportSheet: ExportSheet?
    var revocation: Revocation?
    private(set) var ledger: Ledger = .idle

    @ObservationIgnored private let backend: (any ShellBackend)?
    @ObservationIgnored private let factory = WriteMetaFactory()
    @ObservationIgnored private var loading: Task<Void, Never>?

    init(backend: (any ShellBackend)?) {
        self.backend = backend
    }

    // MARK: What the pane shows

    var selected: RepoRow? { repos.first { $0.repoID == selection } }

    var counts: AnnotationCounts? { status?.counts }

    /// Everything the ledger holds about the selected repository, in one number for the heading line.
    var total: Int64 {
        guard let c = counts else { return 0 }
        return c.findingStates + c.suppressions + c.docOverrides + c.verifications + c.tripwires + c.refutations
    }

    var canExport: Bool { status != nil && backend != nil }

    private static var unavailable: ShellError {
        ShellError(plumbCode: .unavailable, messageKey: ShellError.ClientKey.notAvailable, retryable: false)
    }

    // MARK: Loading

    func load() {
        loading?.cancel()
        loading = Task { await reload() }
    }

    func reload() async {
        guard let backend else {
            phase = .failed(Self.unavailable)
            return
        }
        if repos.isEmpty { phase = .loading }
        do {
            repos = try await backend.reposList(ReposListParams()).repos
        } catch {
            phase = .failed(Self.shellError(error))
            return
        }
        guard !repos.isEmpty else {
            phase = .noRepositories
            return
        }
        phase = .ready
        if selection == nil || selected == nil { selection = repos.first?.repoID }
        await loadSelected()
    }

    func select(_ repoID: String) {
        guard repoID != selection else { return }
        selection = repoID
        status = nil
        statusProblem = nil
        annotations = .loading
        Task { await loadSelected() }
    }

    private func loadSelected() async {
        guard let backend, let id = selection else { return }
        statusProblem = nil
        do {
            let status = try await backend.annotationsStatus(AnnotationsStatusParams(repoID: id))
            guard id == selection else { return }
            self.status = status
        } catch {
            guard id == selection else { return }
            status = nil
            statusProblem = Self.shellError(error)
        }
        do {
            let list = try await backend.annotationsList(AnnotationsListParams(repoID: id))
            guard id == selection else { return }
            annotations = .ready(list)
        } catch {
            guard id == selection else { return }
            annotations = .failed(Self.shellError(error))
        }
    }

    // MARK: Share with your team

    /// Bumped each time the sheet is closed. A preview or export that started before then must not reopen the sheet
    /// when its result arrives late.
    @ObservationIgnored private var exportEpoch = 0
    /// The preview or export now running, so a test (or a caller) can wait for it.
    @ObservationIgnored private(set) var exportTask: Task<Void, Never>?

    func beginExport() {
        exportSheet = .loadingPreview
        let epoch = exportEpoch
        exportTask = Task { await loadPreview(epoch: epoch) }
    }

    func loadPreview() async { await loadPreview(epoch: exportEpoch) }

    private func loadPreview(epoch: Int) async {
        guard let backend, let id = selection, epoch == exportEpoch else { return }
        exportSheet = .loadingPreview
        do {
            let preview = try await backend.annotationsExportPreview(AnnotationsExportPreviewParams(repoID: id))
            guard epoch == exportEpoch else { return }
            exportSheet = .preview(preview)
        } catch {
            guard epoch == exportEpoch else { return }
            exportSheet = .failed(Self.shellError(error), stale: false)
        }
    }

    func export(_ preview: AnnotationsExportPreview) {
        let epoch = exportEpoch
        exportTask = Task { await runExport(preview, epoch: epoch) }
    }

    func runExport(_ preview: AnnotationsExportPreview) async { await runExport(preview, epoch: exportEpoch) }

    private func runExport(_ preview: AnnotationsExportPreview, epoch: Int) async {
        guard let backend, let id = selection, epoch == exportEpoch else { return }
        exportSheet = .exporting(preview)
        do {
            let result = try await backend.annotationsExport(AnnotationsExportParams(
                repoID: id, proposedSha256: preview.proposedSha256, meta: factory.newWrite(repoID: id)
            ))
            if epoch == exportEpoch { exportSheet = .done(result) }
            await loadSelected()
        } catch {
            guard epoch == exportEpoch else { return }
            let problem = Self.shellError(error)
            // The file changed after the preview was made (a conflict): the fix is a fresh preview, not a repeat.
            exportSheet = problem.plumbCode == .conflict ? .failed(problem, stale: true) : .exportFailed(preview, problem)
        }
    }

    func closeExport() {
        exportEpoch += 1
        exportSheet = nil
    }

    // MARK: Rules and refutations

    func askRevoke(_ item: Item) { revocation = .confirming(item) }
    func cancelRevoke() { revocation = nil }

    func revoke() {
        guard let item = revocation?.item else { return }
        Task { await runRevoke(item) }
    }

    func runRevoke(_ item: Item) async {
        guard let backend, let id = selection else { return }
        revocation = .revoking(item)
        do {
            _ = try await backend.annotationsRevoke(AnnotationsRevokeParams(
                repoID: id, kind: item.kind, id: item.id, meta: factory.newWrite(repoID: id)
            ))
            revocation = nil
            await loadSelected()
        } catch {
            let problem = Self.shellError(error)
            if problem.plumbCode == .notFound {
                // Already gone (revoked in another window or on the command line): the list is just out of date.
                revocation = nil
                await loadSelected()
            } else {
                revocation = .failed(item, problem)
            }
        }
    }

    // MARK: Move to another Mac

    func exportLedger(to path: String) {
        Task { await runExportLedger(to: path) }
    }

    func runExportLedger(to path: String) async {
        guard let backend else { return }
        ledger = .exporting(path: path)
        do {
            // The save panel already asked about replacing an existing file.
            let result = try await backend.ledgerExport(LedgerExportParams(path: path, overwrite: true, meta: factory.newWrite()))
            ledger = .exported(result)
        } catch {
            ledger = .exportFailed(path: path, Self.shellError(error))
        }
    }

    func checkImport(of path: String) {
        Task { await runCheckImport(of: path) }
    }

    func runCheckImport(of path: String) async {
        guard let backend else { return }
        ledger = .checking(path: path)
        do {
            let result = try await backend.ledgerImport(LedgerImportParams(path: path, dryRun: true, meta: factory.newWrite()))
            ledger = .readyToImport(path: path, result)
        } catch {
            ledger = .importFailed(path: path, Self.shellError(error), wasPreview: true)
        }
    }

    func importLedger() {
        guard case let .readyToImport(path, _) = ledger else { return }
        Task { await runImport(path: path) }
    }

    func runImport(path: String) async {
        guard let backend else { return }
        ledger = .importing(path: path)
        do {
            let result = try await backend.ledgerImport(LedgerImportParams(path: path, dryRun: false, meta: factory.newWrite()))
            ledger = .imported(result)
            await loadSelected()
        } catch {
            ledger = .importFailed(path: path, Self.shellError(error), wasPreview: false)
        }
    }

    /// Try Again after a failed ledger step.
    func retryLedger() {
        switch ledger {
        case let .exportFailed(path, _): exportLedger(to: path)
        case let .importFailed(path, _, wasPreview):
            if wasPreview {
                checkImport(of: path)
            } else {
                Task { await runImport(path: path) }
            }
        default: break
        }
    }

    func dismissLedger() { ledger = .idle }

    private static func shellError(_ error: any Error) -> ShellError {
        (error as? ShellError) ?? .connectionLost
    }
}
