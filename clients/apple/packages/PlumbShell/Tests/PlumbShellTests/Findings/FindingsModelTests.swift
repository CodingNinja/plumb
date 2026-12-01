import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

private typealias F = FindingsFixtures

@MainActor
private func started(
    _ backend: FindingsScriptBackend, mode: FindingsModel.Mode = .all, pasteboard: TriagePasteboard = TriagePasteboard { _ in }
) async -> FindingsModel {
    let environment = ShellEnvironment(backend: backend, clock: fixedClock(F.day))
    let model = FindingsModel(mode: mode, scope: F.scope, environment: environment, pasteboard: pasteboard, retryClock: ImmediateClock())
    model.start()
    _ = await eventually { model.feed.phase == .ready }
    return model
}

@MainActor
@Suite("Findings model")
struct FindingsModelTests {
    @Test("rows load, group by type with the most urgent type first, and count")
    func groups() async {
        let model = await started(FindingsScriptBackend(rows: F.sample))
        #expect(model.visibleCount == 10)
        #expect(model.sections.first?.title == "Instructions for AI agents" || model.sections.first?.title == "Broken links and mentions")
        // both contain a critical finding; the type order breaks the tie: integrity before instructions.
        #expect(model.sections.first?.title == "Broken links and mentions")
        #expect(model.sections.map(\.rows.count).reduce(0, +) == 10)
    }

    @Test("type, basis and search narrow what is loaded, and clearing brings it back")
    func clientFilters() async {
        let model = await started(FindingsScriptBackend(rows: F.sample))
        model.category = .instructions
        #expect(model.visibleCount == 2)
        model.category = nil
        model.basis = .hypothesis
        #expect(model.visibleCount == 1)
        model.basis = nil
        model.searchText = "flash"
        #expect(model.visibleCount == 1)
        model.clearFilters()
        #expect(model.visibleCount == 10 && !model.hasFilters)
    }

    @Test("state and urgency are the daemon's: changing them asks again with the new filter")
    func serverFilters() async {
        var rows = F.sample
        rows.append(F.row("h1", title: "An old note", path: "OLD.md", state: .historical))
        let backend = FindingsScriptBackend(rows: rows)
        let model = await started(backend)
        #expect(model.visibleCount == 10)
        model.stateChoices = [.open, .historical]
        _ = await eventually { model.visibleCount == 11 }
        #expect(model.visibleCount == 11)
        model.severities = [.critical]
        _ = await eventually { model.visibleCount == 2 }
        #expect(backend.with { $0.listCalls.last?.severities } == [.critical])
        #expect(Set(backend.with { $0.listCalls.last?.states ?? [] }) == [.confirmed, .suspected, .historical])
    }

    @Test("a page of rows is followed by the next without a tap")
    func paging() async {
        let rows = (0 ..< 450).map { F.row("p\($0)", title: "Finding \($0)", path: "doc\($0).md") }
        let backend = FindingsScriptBackend(rows: rows)
        let model = await started(backend)
        _ = await eventually { model.visibleCount == 450 }
        #expect(model.visibleCount == 450)
        #expect(backend.with { $0.listCalls.count } == 3)
    }

    @Test("a judgment shows at once, leaves the open list, moves the selection on and is one undo group")
    func judging() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let model = await started(backend)
        var records: [TriageRecord] = []
        let collector = Task { for await record in model.records { records.append(record) } }
        model.selection = ["f2"]
        model.perform(.dismiss, extent: .item)
        #expect(model.row("f2") == nil, "gone from the open list before the write ends")
        #expect(model.selection.count <= 1)
        await model.idle()
        let calls = backend.with { $0.setStateCalls }
        #expect(calls.count == 1 && calls[0].state == .dismissed && calls[0].findingIds == ["f2"])
        _ = await eventually { records.count == 1 }
        #expect(records.first?.itemIDs == ["f2"])
        collector.cancel()
    }

    @Test("Mark intentional asks for a reason first; saving judges with it")
    func reason() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let model = await started(backend)
        model.selection = ["f1"]
        model.perform(.intentional, extent: .item)
        #expect(model.reasonPrompt != nil && backend.with { $0.setStateCalls.isEmpty })
        model.reasonPrompt?.reason = "  On purpose  "
        model.saveReason()
        await model.idle()
        #expect(backend.with { $0.setStateCalls.first?.reason } == "On purpose")
    }

    @Test("the Judge menu offers every state but the one a finding is in, and the fix for one finding")
    func availableActions() async {
        let model = await started(FindingsScriptBackend(rows: F.sample))
        #expect(model.availableActions.isEmpty)
        model.selection = ["f3"]  // suspected
        #expect(!model.availableActions.contains(.suspected))
        #expect(model.availableActions.contains(.confirm) && model.availableActions.contains(.fixPrompt))
        model.selection = ["f1", "f2"]
        #expect(!model.availableActions.contains(.fixPrompt))
    }

    @Test("a failed write says so, reads the list again and tells the truth")
    func failure() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let model = await started(backend)
        backend.with { $0.setStateFailure = ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
        model.selection = ["f1"]
        model.perform(.dismiss, extent: .item)
        await model.idle()
        _ = await eventually { model.row("f1") != nil }
        #expect(model.row("f1") != nil)
        // pp-04: a write the daemon never got is "Couldn't save your answer", with Try Again (the old .failed notice is gone).
        #expect(model.notice == .couldNotSave)
    }

    @Test("Try Again sends the same answer for the same findings once more, and clears the notice")
    func tryAgain() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let model = await started(backend)
        backend.with { $0.setStateFailure = ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
        model.selection = ["f1", "f2"]
        model.perform(.dismiss, extent: .item)
        await model.idle()
        #expect(model.notice == .couldNotSave)
        #expect(backend.with { $0.setStateCalls.isEmpty })
        _ = await eventually { model.row("f1") != nil && model.row("f2") != nil }  // the list is read again, so the cards are back
        backend.with { $0.setStateFailure = nil }
        model.retryFailedJudgment()
        #expect(model.notice == nil)
        await model.idle()
        let calls = backend.with { $0.setStateCalls }
        #expect(calls.count == 1)
        #expect(Set(calls.first?.findingIds ?? []) == ["f1", "f2"])
        #expect(calls.first?.state == .dismissed)
        #expect(calls.first?.extent == .item)
        #expect(model.notice != .couldNotSave)
    }

    @Test("dismissing the notice drops the retry; Try Again then sends nothing")
    func dismissDropsRetry() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let model = await started(backend)
        backend.with { $0.setStateFailure = ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true) }
        model.selection = ["f1"]
        model.perform(.dismiss, extent: .item)
        await model.idle()
        #expect(model.notice == .couldNotSave)
        model.dismissNotice()
        #expect(model.notice == nil)
        backend.with { $0.setStateFailure = nil }
        model.retryFailedJudgment()
        await model.idle()
        #expect(backend.with { $0.setStateCalls.isEmpty })
    }

    @Test("a conflict shows its own notice and offers no Try Again")
    func conflictNoRetry() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let model = await started(backend)
        backend.with { $0.setStateFailure = ShellError(plumbCode: .conflict, messageKey: "error.conflict.evidence_changed", retryable: false) }
        model.selection = ["f1"]
        model.perform(.dismiss, extent: .item)
        await model.idle()
        #expect(model.notice == .evidenceChanged)
        backend.with { $0.setStateFailure = nil }
        model.retryFailedJudgment()
        await model.idle()
        #expect(backend.with { $0.setStateCalls.isEmpty }, "the same answer would conflict again")
    }

    @Test("Copy fix puts the daemon's prompt on the pasteboard")
    func copyFix() async {
        let copied = Mutex<[String]>([])
        let backend = FindingsScriptBackend(rows: F.sample)
        let row = F.sample[1]
        backend.with { $0.details[row.findingID] = F.detail(for: row, fixPrompt: "Replace the mention of scripts/flash.sh.") }
        let model = await started(backend, pasteboard: TriagePasteboard { text in copied.withLock { $0.append(text) } })
        model.selection = [row.findingID]
        model.perform(.fixPrompt, extent: .item)
        await model.idle()
        #expect(copied.withLock { $0 } == ["Replace the mention of scripts/flash.sh."])
        #expect(model.notice == .fixCopied)
    }

    @Test("the detail of a single selection loads, and clears with the selection")
    func detail() async {
        let backend = FindingsScriptBackend(rows: F.sample)
        let row = F.sample[0]
        backend.with { $0.details[row.findingID] = F.detail(for: row) }
        let model = await started(backend)
        model.selection = [row.findingID]
        _ = await eventually { model.selectedDetail != nil }
        #expect(model.selectedDetail?.finding.findingID == row.findingID)
        model.selection = []
        #expect(model.detailPhase == .idle)
    }

    @Test("next and previous move through the visible rows")
    func navigation() async {
        let model = await started(FindingsScriptBackend(rows: F.sample))
        model.moveNext()
        #expect(model.selection == [model.flatIDs[0]])
        model.moveNext()
        #expect(model.selection == [model.flatIDs[1]])
        model.movePrevious()
        #expect(model.selection == [model.flatIDs[0]])
        #expect(!model.canMovePrevious)
    }

    @Test("a first index that is still running shows as indexing, not empty")
    func indexing() async {
        let backend = FindingsScriptBackend()
        backend.with { $0.listFailure = ShellError(plumbCode: .indexing, messageKey: "error.indexing", retryable: true, details: ["done": "412", "total": "2300"]) }
        let environment = ShellEnvironment(backend: backend, clock: fixedClock(F.day))
        let clock = ManualClock()
        let model = FindingsModel(mode: .all, scope: F.scope, environment: environment, retryClock: clock)
        model.start()
        _ = await eventually { model.feed.phase == .indexing(done: 412, total: 2300) }
        #expect(model.feed.phase == .indexing(done: 412, total: 2300))
        backend.with { $0.listFailure = nil }
        _ = await settle(clock) { model.feed.phase == .ready }
        #expect(model.feed.phase == .ready)
        model.stop()
    }
}

@MainActor
@Suite("Safe to archive")
struct SafeToArchiveTests {
    @Test("rows group by kind in the design's order; kinds with nothing are left out")
    func groups() async {
        let model = await started(FindingsScriptBackend(rows: F.archiveRows()), mode: .safeToArchive)
        #expect(model.sections.map(\.id) == ["sessionArtifacts", "completedPlans", "superseded", "exactDuplicates", "islands"])
        #expect(model.sections[0].rows.count == 3)
        let none = await started(FindingsScriptBackend(rows: F.sample.filter { $0.category != .orphan && $0.category != .duplication }), mode: .safeToArchive)
        #expect(none.visibleCount == 0)
    }

    @Test("the root-clutter header counts root Markdown files and the session artifacts among them")
    func clutter() async {
        let backend = FindingsScriptBackend(rows: F.archiveRows(), documents: F.documents(rootFiles: 12, artifacts: 5))
        let model = await started(backend, mode: .safeToArchive)
        _ = await eventually { if case .ready = model.clutter { true } else { false } }
        #expect(model.clutter == .ready(RootClutter(documents: F.documents(rootFiles: 12, artifacts: 5), artifactPaths: [])))
        if case let .ready(clutter) = model.clutter { #expect(clutter.markdownFiles == 12 && clutter.sessionArtifacts == 5 && clutter.isShown) }
        let small = RootClutter(documents: F.documents(rootFiles: 3, artifacts: 1), artifactPaths: [])
        #expect(!small.isShown)
    }

    @Test("Copy archive commands writes git mv lines for the selected documents, with a commit")
    func commands() async {
        let copied = Mutex<[String]>([])
        let model = await started(FindingsScriptBackend(rows: F.archiveRows()), mode: .safeToArchive, pasteboard: TriagePasteboard { text in copied.withLock { $0.append(text) } })
        #expect(!model.canCopyArchiveCommands)
        model.selectAll(in: model.sections[0])
        #expect(model.canCopyArchiveCommands)
        model.copyArchiveCommands()
        let text = copied.withLock { $0.first } ?? ""
        #expect(text.contains("git mv SESSION_SUMMARY_FLASH_TOOLING.md docs/_archive/SESSION_SUMMARY_FLASH_TOOLING.md"))
        #expect(text.contains("git mv docs/investigations/live-updates.md docs/_archive/docs/investigations/live-updates.md"))
        #expect(text.contains("mkdir -p docs/_archive docs/_archive/docs/investigations"))
        #expect(text.contains("git commit -m 'Archive 3 documents nothing uses'"))
        #expect(model.notice == .archiveCommandsCopied(count: 3))
    }

    @Test("Mark historical annotates each document once, then reads the list again")
    func markHistorical() async {
        let backend = FindingsScriptBackend(rows: F.archiveRows())
        let model = await started(backend, mode: .safeToArchive)
        model.selectAllVisible()
        #expect(model.canMarkDocumentsHistorical)
        model.markDocumentsHistorical()
        await model.idle()
        let calls = backend.with { $0.annotateCalls }
        #expect(calls.count == 7)
        #expect(calls.allSatisfy { $0.action == .markAuthority && $0.authority == .historical })
        #expect(model.notice == .markedHistorical(count: 7))
    }

    @Test("the fix for an AI agent lists every selected path")
    func fixPrompt() async {
        let copied = Mutex<[String]>([])
        let model = await started(FindingsScriptBackend(rows: F.archiveRows()), mode: .safeToArchive, pasteboard: TriagePasteboard { text in copied.withLock { $0.append(text) } })
        model.selectAll(in: model.sections[1])
        model.perform(.fixPrompt, extent: .item)
        let text = copied.withLock { $0.first } ?? ""
        #expect(text.contains("- IMPLEMENTATION_PLAN.md (Finished plans)"))
        #expect(text.contains("docs/_archive"))
    }

    @Test("shell quoting protects spaces and quotes, and paths already archived are skipped")
    func quoting() {
        #expect(ArchiveText.quote("a b.md") == "'a b.md'")
        #expect(ArchiveText.quote("it's.md") == "'it'\\''s.md'")
        #expect(ArchiveText.commands(paths: ["docs/_archive/x.md"]) == "")
        #expect(ArchiveText.commands(paths: ["a.md", "a.md"]).components(separatedBy: "git mv").count == 2)
    }

    @Test("a rule maps to its kind, with or without its version")
    func kinds() {
        #expect(ArchiveKind(ruleID: "lifecycle.temporary_never_finalised") == .sessionArtifacts)
        #expect(ArchiveKind(ruleID: "duplication.exact@1") == .exactDuplicates)
        #expect(ArchiveKind(ruleID: "orphan.island") == .islands)
        #expect(ArchiveKind(ruleID: "lifecycle.plan_probably_completed") == .completedPlans)
        #expect(ArchiveKind(ruleID: "lifecycle.superseded_not_archived") == .superseded)
        #expect(ArchiveKind(ruleID: "orphan.no_inbound") == nil)
    }
}
