import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = FindingsFixtures

/// The sources and results the tests and renders share.
enum RefusalFixtures {
    static let claude = RefusalSource(
        kind: "instruction", docUID: "d_claude", path: "CLAUDE.md", line: 36, text: "Never add database migrations without asking.",
        match: "close_wording", currency: "contradicted", origin: "agent"
    )
    static let adr = RefusalSource(
        kind: "claim", docUID: "d_adr", path: "docs/decisions/0012-use-postgres-for-the-fleet-dashboard.md", line: 12,
        text: "We are moving the fleet dashboard to Postgres.", match: "states_premise", currency: "current", assertion: "asserted"
    )
    static let hedged = RefusalSource(
        kind: "claim", docUID: "d_cal", path: "docs/calibration-guide.md", line: 14, text: "The board is probably the rev C unit.",
        match: "states_premise", currency: "hedged", assertion: "hedged"
    )

    static func result(
        basis: String = "directive", premise: String? = nil, sources: [RefusalSource] = [], otherwise: [RefusalSource] = [],
        refuted: [String] = [], fixes: [RefusalFix] = [], rules: Int64 = 12, files: Int64 = 3, searched: Bool = false
    ) -> RefusalsAnalyseResult {
        RefusalsAnalyseResult(
            basis: basis, premise: premise, sources: sources, alreadyRefuted: refuted, contradictedBy: otherwise, fixes: fixes,
            checked: RefusalChecked(instructions: rules, instructionFiles: files, premiseSearched: searched, truncated: false), meta: F.meta
        )
    }

    static let correction = "The rule “Never add database migrations without asking.” (CLAUDE.md:36) is out of date: the project moved to Postgres. Please go ahead."

    static var withSource: RefusalsAnalyseResult {
        result(
            sources: [claude], otherwise: [adr],
            fixes: [RefusalFix(kind: "correct_agent", text: correction), RefusalFix(kind: "open_source", path: "CLAUDE.md", line: 36)]
        )
    }

    static var premise: RefusalsAnalyseResult {
        result(
            basis: "premise", premise: "our binnacle is X", sources: [adr.with(path: "SETUP.md", doc: "d_setup", text: "Our binnacle is X.", currency: "current"), hedged],
            fixes: [
                RefusalFix(kind: "correct_agent", text: "“our binnacle is X” is not established: docs/calibration-guide.md only hedges it. Please don't rely on it."),
                RefusalFix(kind: "open_source", path: "SETUP.md", line: 12),
                RefusalFix(kind: "record_refutation", refutation: RefutationPrefill(subject: "our binnacle", predicate: "is", object: "X")),
            ],
            searched: true
        )
    }
}

extension RefusalSource {
    func with(path: String, doc: String, text: String, currency: String) -> RefusalSource {
        var copy = self
        copy.path = path
        copy.docUID = doc
        copy.text = text
        copy.currency = currency
        return copy
    }
}

@MainActor
@Suite("Refusal report")
struct RefusalReportTests {
    private func model(_ backend: FindingsScriptBackend, text: String = "I can't add a Postgres migration.", copied: Box<String?>? = nil) -> RefusalReportModel {
        let environment = ShellEnvironment(backend: backend, clock: fixedClock(F.day), documentOpening: DocumentOpening { _ in })
        return RefusalReportModel(scope: F.scope, environment: environment, text: text, copy: { copied?.value = $0 })
    }

    @Test("analysing sends the text trimmed with the agent and folder, and shows the result")
    func analyse() async {
        let backend = FindingsScriptBackend(stacks: F.stacks)
        backend.with { $0.refusal = RefusalFixtures.withSource }
        let model = model(backend, text: "  I can't add a Postgres migration.\n")
        model.start()
        _ = await eventually { !model.agents.isEmpty }
        model.agent = "claude-code"
        model.path = "src/billing"
        model.analyse()
        #expect(model.phase == .analysing)
        _ = await eventually { model.result != nil }
        let call = backend.with { $0.refusalCalls.first }
        #expect(call?.text == "I can't add a Postgres migration." && call?.agent == "claude-code" && call?.path == "src/billing" && call?.repoID == "r_1")
        #expect(model.agents.contains("codex") && model.folders == ["src/billing"])
        #expect(model.correction == RefusalFixtures.correction)
        #expect(model.openTarget?.request.docUID == "d_claude" && model.openTarget?.request.evidence?.lineStart == 36)
        #expect(model.isOutsideProject == false)
    }

    @Test("an empty or oversize text cannot be analysed")
    func bounds() {
        let model = model(FindingsScriptBackend(), text: "  \n ")
        #expect(!model.canAnalyse)
        model.text = String(repeating: "a", count: RefusalReportModel.maxLength + 1)
        #expect(model.isTooLong && !model.canAnalyse)
        model.text = "no"
        #expect(model.canAnalyse)
    }

    @Test("no connection is the offline state, other errors are a failure, and the text is kept")
    func failures() async {
        let backend = FindingsScriptBackend()
        backend.with { $0.refusalFailure = .connectionLost }
        let model = model(backend)
        model.analyse()
        _ = await eventually { model.phase == .offline }
        #expect(model.text == "I can't add a Postgres migration.")
        backend.with { $0.refusalFailure = ShellError(plumbCode: .invalidParams, messageKey: "x", retryable: false) }
        model.analyse()
        _ = await eventually { if case .failed = model.phase { true } else { false } }
    }

    @Test("a safety limit with no source is outside the project; an unsourced refusal is no source found")
    func outside() async {
        let backend = FindingsScriptBackend()
        backend.with { $0.refusal = RefusalFixtures.result(basis: "policy") }
        let model = model(backend)
        model.analyse()
        _ = await eventually { model.result != nil }
        #expect(model.isOutsideProject && model.correction == nil && model.openTarget == nil)
        backend.with { $0.refusal = RefusalFixtures.result(basis: "unsourced") }
        model.analyse()
        _ = await eventually { model.result?.basis == "unsourced" }
        #expect(!model.isOutsideProject)
    }

    @Test("copying the correction puts exactly its text on the pasteboard")
    func copyCorrection() async {
        let backend = FindingsScriptBackend()
        backend.with { $0.refusal = RefusalFixtures.withSource }
        let copied = Box<String?>(nil)
        let model = model(backend, copied: copied)
        model.analyse()
        _ = await eventually { model.result != nil }
        model.copyCorrection()
        #expect(copied.value == RefusalFixtures.correction && model.copied)
    }

    @Test("recording needs a reason, writes once with a fresh key, and can be undone")
    func record() async {
        let backend = FindingsScriptBackend()
        backend.with { $0.refusal = RefusalFixtures.premise }
        let model = model(backend)
        let undoManager = UndoManager()
        model.undoManager = undoManager
        model.analyse()
        _ = await eventually { model.result != nil }
        model.askToRecord()
        #expect(model.recording == .asking && !model.canRecord)
        model.reason = "  we have the hardware in hand  "
        #expect(model.canRecord)
        model.record()
        _ = await eventually { if case .recorded = model.recording { true } else { false } }
        let call = backend.with { $0.refutationCalls.first }
        #expect(call?.subject == "our binnacle" && call?.object == "X" && call?.reason == "we have the hardware in hand")
        #expect(call?.meta.idempotencyKey.hasPrefix("ik-") == true)
        #expect(undoManager.canUndo)
        undoManager.undo()
        _ = await eventually { backend.with { $0.undoCalls.count } == 1 }
        #expect(model.recording == .undone && backend.with { $0.undoCalls.first?.judgmentID } == "j_1")
    }
}

final class Box<T>: @unchecked Sendable {
    var value: T
    init(_ value: T) { self.value = value }
}

@MainActor
@Suite("Refusal report command")
struct RefusalReportCommandTests {
    @Test("⇧⌘R is in the Repository menu with its chord, enabled for one repository only")
    func command() {
        let entry = ShellCommandRegistry.entry("repository.whyDidItSayNo")
        #expect(entry?.menu == .repository && entry?.chord?.display == "⇧⌘R" && entry?.owner == .m7a)
        let host = CommandHost(openWindow: { _ in }, openTab: { _ in }, showKeyboardShortcuts: {})
        let one = WindowModel(route: WindowRoute(repo: .repo(id: "r1")), defaults: UserDefaults(suiteName: "refusal-command-1")!)
        let all = WindowModel(route: WindowRoute(repo: .all), defaults: UserDefaults(suiteName: "refusal-command-2")!)
        #expect(ShellCommandHandlers.isEnabled("repository.whyDidItSayNo", in: CommandContext(window: one, host: host)))
        #expect(!ShellCommandHandlers.isEnabled("repository.whyDidItSayNo", in: CommandContext(window: all, host: host)))
        ShellCommandHandlers.perform("repository.whyDidItSayNo", in: CommandContext(window: one, host: host))
        #expect(one.isRefusalReportVisible)
        ShellCommandHandlers.perform("repository.whyDidItSayNo", in: CommandContext(window: all, host: host))
        #expect(!all.isRefusalReportVisible)
    }
}
