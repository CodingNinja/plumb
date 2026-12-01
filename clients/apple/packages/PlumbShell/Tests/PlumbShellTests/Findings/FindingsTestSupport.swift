import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization

/// A scripted backend for the Findings and Agent Context tests: the findings, details, documents, stacks and directives it
/// is given, and a record of every write.
final class FindingsScriptBackend: ShellBackend, Sendable {
    struct State {
        var rows: [FindingRow] = []
        var details: [String: FindingDetail] = [:]
        var documents: [DocumentRow] = []
        var stacks: [StackRow] = []
        var directives: [DirectiveRow] = []
        var pageSize = 200
        var listFailure: ShellError?
        var setStateFailure: ShellError?
        var setStateCalls: [FindingsSetStateParams] = []
        var annotateCalls: [DocumentsAnnotateParams] = []
        var undoCalls: [JudgmentsUndoParams] = []
        var listCalls: [FindingsListParams] = []
        var judgments = 0
        var refusal: RefusalsAnalyseResult?
        var refusalFailure: ShellError?
        var refusalCalls: [RefusalsAnalyseParams] = []
        var refutationCalls: [RefutationsRecordParams] = []
    }

    let state = Mutex(State())

    init(rows: [FindingRow] = [], stacks: [StackRow] = [], directives: [DirectiveRow] = [], documents: [DocumentRow] = []) {
        state.withLock {
            $0.rows = rows
            $0.stacks = stacks
            $0.directives = directives
            $0.documents = documents
        }
    }

    func with<T: Sendable>(_ body: (inout State) -> T) -> T { state.withLock { body(&$0) } }

    func findingsList(_ params: FindingsListParams) async throws -> FindingsListResult {
        try await findingsPage(params)
    }

    func findingsPage(_ params: FindingsListParams) async throws -> FindingsListResult {
        try state.withLock { state in
            state.listCalls.append(params)
            if let failure = state.listFailure { throw failure }
            let states = params.states ?? [.confirmed, .suspected]
            let severities = params.severities ?? []
            let matching = state.rows.filter { states.contains($0.state) && (severities.isEmpty || severities.contains($0.severity)) }
            let start = params.cursor.flatMap(Int.init) ?? 0
            let limit = min(Int(params.limit ?? 50), state.pageSize)
            let page = Array(matching.dropFirst(start).prefix(limit))
            var counts = FindingCounts(confirmed: 0, suspected: 0, historical: 0, intentionalException: 0, dismissed: 0, verifiedCorrect: 0, resolved: 0, suppressed: 0)
            for row in state.rows {
                switch row.state {
                case .confirmed: counts.confirmed += 1
                case .suspected: counts.suspected += 1
                case .historical: counts.historical += 1
                case .intentionalException: counts.intentionalException += 1
                case .dismissed: counts.dismissed += 1
                case .verifiedCorrect: counts.verifiedCorrect += 1
                default: break
                }
            }
            let next = start + limit < matching.count ? String(start + limit) : nil
            return FindingsListResult(findings: page, counts: counts, nextCursor: next, meta: FindingsFixtures.meta)
        }
    }

    func findingsGet(_ params: FindingsGetParams) async throws -> FindingDetail {
        try state.withLock { state in
            guard let detail = state.details[params.findingID] else {
                throw ShellError(plumbCode: .notFound, messageKey: "error.not_found", retryable: false)
            }
            return detail
        }
    }

    func findingsSetState(_ params: FindingsSetStateParams) async throws -> JudgmentResult {
        try state.withLock { state in
            if let failure = state.setStateFailure { throw failure }
            state.setStateCalls.append(params)
            state.judgments += 1
            let applied = params.findingIds.map { AppliedJudgment(targetKind: .finding, targetID: $0, state: FindingState(rawValue: params.state.rawValue), effect: "judged") }
            for id in params.findingIds {
                if let index = state.rows.firstIndex(where: { $0.findingID == id }) { state.rows[index].state = FindingState(rawValue: params.state.rawValue) }
            }
            return JudgmentResult(judgmentID: "j_\(state.judgments)", applied: applied)
        }
    }

    func refusalsAnalyse(_ params: RefusalsAnalyseParams) async throws -> RefusalsAnalyseResult {
        let outcome: (RefusalsAnalyseResult?, ShellError?) = state.withLock { state in
            state.refusalCalls.append(params)
            return (state.refusal, state.refusalFailure)
        }
        if let failure = outcome.1 { throw failure }
        guard let result = outcome.0 else { throw ShellError.connectionLost }
        return result
    }

    func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult {
        state.withLock { state in
            state.refutationCalls.append(params)
            state.judgments += 1
            return JudgmentResult(judgmentID: "j_\(state.judgments)", applied: [])
        }
    }

    func judgmentsUndo(_ params: JudgmentsUndoParams) async throws -> JudgmentResult {
        state.withLock { state in
            state.undoCalls.append(params)
            return JudgmentResult(judgmentID: params.judgmentID, applied: [])
        }
    }

    func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult {
        state.withLock { state in
            state.annotateCalls.append(params)
            state.judgments += 1
            return JudgmentResult(judgmentID: "j_\(state.judgments)", applied: [])
        }
    }

    func documentsList(_: DocumentsListParams) async throws -> DocumentsListResult {
        state.withLock { DocumentsListResult(items: $0.documents, meta: FindingsFixtures.meta) }
    }

    func stacksList(_ params: StacksListParams) async throws -> StacksListResult {
        state.withLock { StacksListResult(stacks: $0.stacks, meta: FindingsFixtures.meta) }
    }

    func directivesList(_ params: DirectivesListParams) async throws -> DirectivesListResult {
        state.withLock { DirectivesListResult(directives: $0.directives, meta: FindingsFixtures.meta) }
    }

    func subscribe(_: ShellTopic) -> AsyncThrowingStream<ShellTopicUpdate, any Error> {
        AsyncThrowingStream { _ in }
    }

    private var unsupported: ShellError { ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: false) }
    func reposList(_: ReposListParams) async throws -> ReposListResult { throw unsupported }
    func reposSummary(_: ReposSummaryParams) async throws -> ReposSummary { throw unsupported }
    func reposReconcile(_: ReposReconcileParams) async throws -> ReconcileResult { throw unsupported }
    func reposSetWatching(_: ReposSetWatchingParams) async throws -> WatchingResult { throw unsupported }
    func scopesList(_: ScopesListParams) async throws -> ScopesListResult { throw unsupported }
    func todayGet(_: TodayGetParams) async throws -> TodaySummary { throw unsupported }
    func todayList(_: TodayListParams) async throws -> TodayListResult { throw unsupported }
    func todayAck(_: TodayAckParams) async throws -> JudgmentResult { throw unsupported }
}

enum FindingsFixtures {
    static let day = Date(timeIntervalSince1970: 1_792_746_000)
    static let meta = ResultMeta(snapshotID: "snap_1", generation: 1, indexedAt: day.addingTimeInterval(-240), stale: false)
    static let scope = Scope(repoID: "r_1", kind: .default)

    static func row(
        _ id: String, title: String, path: String, line: Int64? = nil, category: FindingCategory = .integrity, severity: Severity = .medium,
        state: FindingState = .confirmed, basis: Basis = .observed, rule: String = "integrity.missing_reference", authority: AuthorityLabel? = nil,
        detected: Date? = nil
    ) -> FindingRow {
        FindingRow(
            findingID: id, ruleID: rule, ruleVersion: 1, category: category, severity: severity, state: state, basis: basis, title: title,
            subject: DocRef(docUID: "d_\(path)", path: path, title: nil, authority: authority), line: line,
            strongestEvidence: EvidenceLine(basis: basis, text: "line \(line ?? 1): the text this is about", evidence: []),
            detectedAt: detected ?? day.addingTimeInterval(-86400 * 3), evidenceChanged: false
        )
    }

    static func detail(for row: FindingRow, fixPrompt: String = "Fix it.") -> FindingDetail {
        FindingDetail(
            finding: row, description: "\(row.subject?.path ?? "A document") mentions something that is no longer there.\nUpdate or remove the mention. This card closes by itself.",
            evidence: [
                EvidenceLine(basis: .observed, text: "SETUP.md:12 mentions scripts/flash.sh", evidence: []),
                EvidenceLine(basis: .inferred, text: "scripts/flash.sh was deleted in 7c1d2e0", evidence: []),
            ],
            hypothesis: row.basis == .hypothesis ? HypothesisLine(text: "The setup steps were probably moved into the Makefile.", model: "on-device", promptVersion: "adjudicate@3", inputHash: "h", generatedAt: day, evidence: []) : nil,
            provenance: FindingProvenance(createdBy: ActorInfo(kind: .system, name: "Plumb"), commit: "7c1d2e0aabbcc", branch: "main"),
            derivation: Derivation(basis: row.basis, ruleID: row.ruleID, ruleVersion: 1, inputs: ["SETUP.md", "scripts/flash.sh"]),
            suggestion: Suggestion(text: "Point the mention at the Makefile target instead.", basis: .inferred), fixPrompt: fixPrompt,
            peeks: [PeekExcerpt(label: row.subject?.path ?? "Document", path: row.subject?.path, startLine: 10, lines: ["## Flashing", "Run scripts/flash.sh to flash the board.", "Then reboot."], highlight: LineRange(start: 11, end: 11))],
            nextStates: [.confirmed, .historical, .intentionalException, .dismissed, .verifiedCorrect], evidenceHash: "hash-\(row.findingID)", meta: meta
        )
    }

    /// A list that looks like a real repository's: several types, every urgency, possible and checked, long titles.
    static var sample: [FindingRow] {
        [
            row("f1", title: "ENGINE_ARCHITECTURE.md mentions engine_gateway.cpp, which was deleted", path: "ENGINE_ARCHITECTURE.md", line: 41, severity: .critical),
            row("f2", title: "SETUP.md mentions scripts/flash.sh, which was deleted", path: "SETUP.md", line: 12, severity: .high),
            row("f3", title: "TRIM_CONTROL.md says 10 Hz, but trim_broadcast.cpp changed since it was checked", path: "TRIM_CONTROL.md", line: 88, category: .staleness, severity: .medium, state: .suspected, basis: .inferred, rule: "staleness.freshness"),
            row("f4", title: "README.md links to docs/guide.md#setup, which has no such heading", path: "README.md", line: 7, severity: .medium, rule: "integrity.broken_anchor"),
            row("f5", title: "docs/setup-copy.md is the same as docs/setup.md", path: "docs/setup-copy.md", category: .duplication, severity: .low, rule: "duplication.exact"),
            row("f6", title: "docs/notes/alerts-dry-beacon.md is not linked from anywhere", path: "docs/notes/alerts-dry-beacon.md", category: .orphan, severity: .low, state: .suspected, basis: .inferred, rule: "orphan.no_inbound"),
            row("f7", title: "CLAUDE.md says never add database migrations, with no scope or end date", path: "CLAUDE.md", line: 36, category: .instructions, severity: .high, rule: "instructions.absolute_unscoped"),
            row("f8", title: "AGENTS.md runs make lint, but the Makefile has no lint target", path: "AGENTS.md", line: 7, category: .instructions, severity: .critical, rule: "instructions.command_mismatch"),
            row("f9", title: "Some documents only link to each other", path: "docs/legacy-telemetry/collector.md", category: .orphan, severity: .info, rule: "orphan.island"),
            row("f10", title: "An AI model thinks the setup steps moved into the Makefile", path: "SETUP.md", line: 3, category: .consistency, severity: .low, state: .suspected, basis: .hypothesis, rule: "consistency.doc_divergence"),
        ]
    }

    static func archiveRows() -> [FindingRow] {
        [
            row("a1", title: "SESSION_SUMMARY_FLASH_TOOLING.md looks like working notes nobody finalised", path: "SESSION_SUMMARY_FLASH_TOOLING.md", category: .lifecycle, severity: .low, state: .suspected, basis: .inferred, rule: "lifecycle.temporary_never_finalised"),
            row("a2", title: "GATEWAY_ANALYSIS.md looks like working notes nobody finalised", path: "GATEWAY_ANALYSIS.md", category: .lifecycle, severity: .low, state: .suspected, basis: .inferred, rule: "lifecycle.temporary_never_finalised"),
            row("a3", title: "docs/investigations/live-updates.md looks like working notes nobody finalised", path: "docs/investigations/live-updates.md", category: .lifecycle, severity: .low, state: .suspected, basis: .inferred, rule: "lifecycle.temporary_never_finalised"),
            row("a4", title: "IMPLEMENTATION_PLAN.md looks finished: 19 of 20 tasks are done", path: "IMPLEMENTATION_PLAN.md", category: .lifecycle, severity: .low, state: .confirmed, basis: .inferred, rule: "lifecycle.plan_probably_completed"),
            row("a5", title: "docs/setup-copy.md is the same as docs/setup.md", path: "docs/setup-copy.md", category: .duplication, severity: .low, rule: "duplication.exact"),
            row("a6", title: "Some documents only link to each other", path: "docs/legacy-telemetry/collector.md", category: .orphan, severity: .info, rule: "orphan.island"),
            row("a7", title: "docs/architecture-final.md was replaced by docs/architecture.md", path: "docs/architecture-final.md", category: .lifecycle, severity: .low, rule: "lifecycle.superseded_not_archived"),
        ]
    }

    static func documents(rootFiles: Int, artifacts: Int) -> [DocumentRow] {
        (0 ..< rootFiles).map { index in
            var row = DocumentRow(docUID: "d_root\(index)", path: "ROOT_\(index).md", title: "Root \(index)", kind: "markdown", sizeBytes: 100)
            if index < artifacts { row.intent = .sessionNotes }
            return row
        }
    }
}

extension FindingsFixtures {
    static func stack(_ agent: String, directory: String = "", _ entries: [(String, Int64, [String], [String])]) -> StackRow {
        let rows = entries.map { StackEntry(docUID: "d_\($0.0)", path: $0.0, tokensEst: $0.1, imports: $0.2, brokenImports: $0.3) }
        return StackRow(agent: agent, directory: directory, tokensEst: rows.reduce(0) { $0 + $1.tokensEst }, entries: rows)
    }

    static func directive(_ key: String, _ text: String, modality: String, path: String = "CLAUDE.md", line: Int64 = 1, glob: String? = nil, origin: String = "human", absolute: Bool = false, agents: [String] = ["claude-code"]) -> DirectiveRow {
        DirectiveRow(key: key, docUID: "d_\(path)", sourcePath: path, line: line, text: text, modality: modality, subject: nil, scopeGlob: glob, agents: agents, isAbsolute: absolute, origin: origin, ruleID: "directives.cue@1")
    }

    static var stacks: [StackRow] {
        [
            stack("claude-code", [("CLAUDE.md", 1850, ["docs/architecture.md", "docs/legacy/auth-notes.md"], ["docs/legacy/auth-notes.md"])]),
            stack("codex", [("AGENTS.md", 1200, [], [])]),
            stack("cursor", [(".cursor/rules/architecture.mdc", 640, [], [])]),
            stack("claude-code", directory: "src/billing", [("CLAUDE.md", 1850, [], []), ("src/billing/CLAUDE.md", 420, [], [])]),
        ]
    }

    static var directives: [DirectiveRow] {
        [
            directive("1", "Run `npm test` before every commit.", modality: "must", line: 8),
            directive("2", "Use Observation for state; Combine is banned.", modality: "must_not", line: 14),
            directive("3", "Prefer small, focused commits.", modality: "prefer", line: 22),
            directive("4", "Avoid adding dependencies without discussing them first.", modality: "avoid", line: 27),
            directive("5", "Never add database migrations without asking.", modality: "must_not", line: 36, origin: "agent", absolute: true),
            directive("6", "Use 4 spaces for indentation.", modality: "must", path: "AGENTS.md", line: 10, glob: "**/*.swift", agents: ["codex"]),
            directive("7", "Keep views free of networking code.", modality: "should", path: ".cursor/rules/architecture.mdc", line: 12, glob: "src/**/*View.swift", origin: "unknown", agents: ["cursor"]),
        ]
    }
}
