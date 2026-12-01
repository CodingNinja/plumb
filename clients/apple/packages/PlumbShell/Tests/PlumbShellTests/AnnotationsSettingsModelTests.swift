import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private let meta = ResultMeta(snapshotID: "s", generation: 1, indexedAt: Date(timeIntervalSince1970: 0), stale: false)
private let day = Date(timeIntervalSince1970: 1_700_000_000)

private func status(waiting: [WaitingJudgment] = []) -> AnnotationsStatusResult {
    AnnotationsStatusResult(
        ledgerPath: "/Users/me/Library/Application Support/Plumb/ledger.sqlite", ledgerBytes: 4096,
        counts: AnnotationCounts(findingStates: 4, suppressions: 1, docOverrides: 0, verifications: 2, tripwires: 0, refutations: 1),
        repoFile: AnnotationsRepoFile(path: ".plumb/annotations.json", exists: true, entries: 5, inUse: true, overriddenByLedger: 1),
        shared: true, waiting: waiting, meta: meta
    )
}

private let rule = ScopeRuleRow(id: "sr1", rule: "orphan.no_inbound@1", pathGlob: "docs/notes/**", reason: "scratch", createdAt: day)
private let refutation = RefutationRow(id: "rf1", subject: "our binnacle", predicate: "is", object: "X", reason: "no evidence", at: day)
private let list = AnnotationsListResult(rules: [rule], refutations: [refutation], meta: meta)
private let preview = AnnotationsExportPreview(
    path: ".plumb/annotations.json", currentText: "{}\n", proposedText: "{\n  \"a\": 1\n}\n", proposedSha256: "abc", unchanged: false,
    lines: [ExportLine(op: .same, text: "{"), ExportLine(op: .add, text: "  \"a\": 1"), ExportLine(op: .remove, text: "  \"b\": 2")], meta: meta
)

@MainActor
private func make(_ stubs: (FixtureShellBackend) -> Void = { _ in }) throws -> (AnnotationsSettingsModel, FixtureShellBackend) {
    let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
    backend.stubAnnotations(status: status(waiting: [WaitingJudgment(docPath: "docs/old.md", kinds: ["finding_states"], count: 2, since: day)]), list: list)
    stubs(backend)
    return (AnnotationsSettingsModel(backend: backend), backend)
}

@MainActor
@Suite("AnnotationsSettings model")
struct AnnotationsSettingsModelTests {
    @Test func loadsTheFirstRepositoryStatusRulesAndWaiting() async throws {
        let (model, _) = try make()
        await model.reload()
        #expect(model.phase == .ready)
        #expect(model.selection == model.repos.first?.repoID)
        #expect(model.status?.ledgerBytes == 4096)
        #expect(model.total == 8)
        #expect(model.status?.waiting.map(\.docPath) == ["docs/old.md"])
        #expect(model.annotations == .ready(list))
    }

    @Test func noBackendSaysPlumbCantBeReached() async {
        let model = AnnotationsSettingsModel(backend: nil)
        await model.reload()
        guard case let .failed(error) = model.phase else { Issue.record("expected failed"); return }
        #expect(error.isMethodNotFound)
    }

    @Test func aFailedStatusKeepsTheRestOfThePaneAndSaysSo() async throws {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2))
        backend.stubAnnotations(list: list) // no status stub: the read fails
        let model = AnnotationsSettingsModel(backend: backend)
        await model.reload()
        #expect(model.phase == .ready)
        #expect(model.status == nil)
        #expect(model.statusProblem != nil)
        #expect(model.annotations == .ready(list))
    }

    @Test func exportShowsThePreviewThenWritesExactlyIt() async throws {
        let (model, backend) = try make { $0.stubAnnotations(preview: preview, export: AnnotationsExportResult(path: ".plumb/annotations.json", bytes: 12)) }
        await model.reload()
        await model.loadPreview()
        #expect(model.exportSheet == .preview(preview))
        await model.runExport(preview)
        #expect(model.exportSheet == .done(AnnotationsExportResult(path: ".plumb/annotations.json", bytes: 12)))
        let repo = try #require(model.selection)
        guard case let .annotationsExport(params)? = backend.writes.last else { Issue.record("no export write"); return }
        #expect(params.repoID == repo)
        #expect(params.proposedSha256 == "abc", "the export names the preview it was shown")
    }

    @Test func aFailedPreviewOffersTryAgainAndAFailedWriteKeepsThePreview() async throws {
        let (model, _) = try make() // no preview or export stubs
        await model.reload()
        await model.loadPreview()
        guard case let .failed(_, stale) = model.exportSheet else { Issue.record("expected failed"); return }
        #expect(!stale)
        await model.runExport(preview)
        guard case let .exportFailed(kept, _) = model.exportSheet else { Issue.record("expected exportFailed"); return }
        #expect(kept == preview, "Try Again repeats the export of the preview the person saw")
    }

    @Test func closingTheSheetWhileThePreviewLoadsKeepsItClosed() async throws {
        let (model, _) = try make { $0.stubAnnotations(preview: preview, export: AnnotationsExportResult(path: ".plumb/annotations.json", bytes: 12)) }
        await model.reload()
        model.beginExport()
        #expect(model.exportSheet == .loadingPreview)
        model.closeExport()
        await model.exportTask?.value
        #expect(model.exportSheet == nil, "a late preview must not reopen the sheet")
    }

    @Test func closingTheSheetWhileTheExportRunsKeepsItClosed() async throws {
        let (model, _) = try make { $0.stubAnnotations(preview: preview, export: AnnotationsExportResult(path: ".plumb/annotations.json", bytes: 12)) }
        await model.reload()
        model.export(preview)
        model.closeExport()
        await model.exportTask?.value
        #expect(model.exportSheet == nil, "a late result must not reopen the sheet")
    }

    @Test func revokingAsksFirstThenRevokesAndReloads() async throws {
        let (model, backend) = try make { $0.stubAnnotations(revoke: AnnotationsRevokeResult()) }
        await model.reload()
        model.askRevoke(.rule(rule))
        #expect(model.revocation == .confirming(.rule(rule)))
        #expect(backend.writes.isEmpty, "nothing is revoked before the person confirms")
        model.cancelRevoke()
        #expect(model.revocation == nil)
        await model.runRevoke(.refutation(refutation))
        #expect(model.revocation == nil)
        guard case let .annotationsRevoke(params)? = backend.writes.last else { Issue.record("no revoke write"); return }
        #expect(params.kind == .refutation && params.id == "rf1")
    }

    @Test func aFailedRevokeStaysOpenWithTheReason() async throws {
        let (model, _) = try make() // no revoke stub
        await model.reload()
        await model.runRevoke(.rule(rule))
        guard case let .failed(item, _) = model.revocation else { Issue.record("expected failed"); return }
        #expect(item == .rule(rule))
    }

    @Test func ledgerExportReportsWhatWasSaved() async throws {
        let saved = LedgerExportResult(path: "/tmp/l.jsonl", bytes: 99, rows: 8, repos: 1)
        let (model, backend) = try make { $0.stubAnnotations(ledgerExport: saved) }
        await model.runExportLedger(to: "/tmp/l.jsonl")
        #expect(model.ledger == .exported(saved))
        guard case let .ledgerExport(params)? = backend.writes.last else { Issue.record("no write"); return }
        #expect(params.path == "/tmp/l.jsonl" && params.overwrite == true)
    }

    @Test func ledgerImportLooksFirstThenImportsOnConfirm() async throws {
        let conflict = LedgerConflict(kind: "finding_states", docPath: "docs/a.md", kept: .existing, reason: "newer here")
        let result = LedgerImportResult(imported: 3, unchanged: 5, conflicts: [conflict], waiting: 1, unmatchedRepos: ["other"])
        let (model, backend) = try make { $0.stubAnnotations(ledgerImport: result) }
        await model.reload()
        await model.runCheckImport(of: "/tmp/l.jsonl")
        #expect(model.ledger == .readyToImport(path: "/tmp/l.jsonl", result))
        guard case let .ledgerImport(first)? = backend.writes.last else { Issue.record("no write"); return }
        #expect(first.dryRun == true, "the first look changes nothing")
        model.importLedger()
        await Task.yield()
        for _ in 0 ..< 200 where model.ledger != .imported(result) { try await Task.sleep(for: .milliseconds(10)) }
        #expect(model.ledger == .imported(result))
        guard case let .ledgerImport(second)? = backend.writes.last else { Issue.record("no write"); return }
        #expect(second.dryRun == false)
    }

    @Test func aFailedImportCheckOffersTryAgain() async throws {
        let (model, _) = try make() // no ledger import stub
        await model.runCheckImport(of: "/tmp/bad.jsonl")
        guard case let .importFailed(path, _, wasPreview) = model.ledger else { Issue.record("expected importFailed"); return }
        #expect(path == "/tmp/bad.jsonl" && wasPreview)
    }

    @Test func wordsAreSpokenInPlainLanguage() {
        let c = AnnotationCounts(findingStates: 0, suppressions: 1, docOverrides: 0, verifications: 0, tripwires: 0, refutations: 2)
        #expect(AnnotationsWords.counts(c).contains("1"))
        #expect(AnnotationsWords.checkName("orphan.no_inbound@1") == "orphan.no_inbound")
        #expect(!AnnotationsWords.kinds(["nope", "other"]).isEmpty)
    }
}
