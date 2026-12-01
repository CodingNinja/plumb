import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

/// ⌘K reads the question back (pp-09): the words it understood become capsules, one line says how it was read, and a
/// "why" question answers from the record. Never claims an answer it does not have.
private func token(_ kind: KnowledgeUnderstandTokenKind, _ value: String, label: String? = nil, words: String? = nil, start: Int64 = 0, settled: Bool = true) -> KnowledgeUnderstandToken {
    KnowledgeUnderstandToken(
        kind: kind, value: value, label: label ?? value, words: words ?? value, start: start, end: start + Int64((words ?? value).unicodeScalars.count),
        settled: settled
    )
}

private func reading(
    operator op: KnowledgeUnderstandOperator? = .list, tokens: [KnowledgeUnderstandToken], leftover: String = "", matched: Int64 = 0, of: Int64 = 0,
    breakdown: [(String, Int64)] = [], answer: KnowledgeUnderstandAnswer? = nil, noReasonFor: String? = nil, rows: [KnowledgeUnderstandRow] = [],
    partial: Bool = false, understood: Bool = true
) -> KnowledgeUnderstandResult {
    KnowledgeUnderstandResult(
        index: KnowledgeIndexInfo(repo: "/repo"), trust: "observed", understood: understood, operator: op, tokens: tokens, leftover: leftover,
        readBack: "", matched: matched, of: of, breakdown: breakdown.map { KnowledgeUnderstandCount(state: $0.0, count: $0.1) },
        answer: answer, noReasonFor: noReasonFor, rows: rows, partial: partial, meta: LibraryFixtures.meta
    )
}

@Suite("Palette read-back line")
struct PaletteReadBackLineTests {
    @Test("a question that was not understood has no line and nothing for VoiceOver")
    func notUnderstood() {
        let r = reading(tokens: [], understood: false)
        #expect(PaletteReadBack.parts(r).isEmpty && PaletteReadBack.line(r) == nil && PaletteReadBack.spoken(r) == nil)
    }

    @Test("'ideas in Helm, open': kind, state, system and the count of that state, joined with dots")
    func listQuestion() throws {
        let r = reading(
            tokens: [token(.kind, "ideas"), token(.system, "helm", label: "Helm", start: 6), token(.state, "open", start: 14)], matched: 2,
            breakdown: []
        )
        let parts = PaletteReadBack.parts(r)
        #expect(parts.count == 4)
        #expect(parts[0] == PageNames.current(.ideas))
        #expect(parts[1].lowercased().contains("open"))
        #expect(parts[2].contains("Helm"))
        #expect(parts[3].contains("2") && parts[3].lowercased().contains("open"))
        #expect(PaletteReadBack.line(r) == parts.joined(separator: " · "))
        #expect(PaletteReadBack.spoken(r)?.contains(parts[2]) == true)
    }

    @Test("a stored kind with a breakdown says how many of each state; none found says none, not zero of something")
    func counts() {
        let split = reading(tokens: [token(.kind, "decisions")], matched: 3, breakdown: [("accepted", 2), ("rejected", 1)])
        let last = PaletteReadBack.parts(split).last ?? ""
        #expect(last.contains("2") && last.contains("1") && last.contains(","))
        let none = PaletteReadBack.parts(reading(tokens: [token(.kind, "ideas")], matched: 0))
        #expect(none.last == String(localized: ShellText.palette("palette.readback.none")))
    }

    @Test("documents and findings are counted, not stored: a partial index says the count is not complete, never a number")
    func notStored() {
        let docs = PaletteReadBack.parts(reading(tokens: [token(.kind, "docs")], matched: 12))
        #expect(docs.last?.contains("12") == true)
        let partial = PaletteReadBack.parts(reading(tokens: [token(.kind, "docs")], matched: 12, partial: true))
        #expect(partial.last == String(localized: ShellText.palette("palette.readback.notCounted")))
        let stale = PaletteReadBack.parts(reading(tokens: [token(.state, "stale")], matched: 3, of: 40))
        #expect(stale.last?.contains("3") == true && stale.last?.contains("40") == true)
        let storedPartial = PaletteReadBack.parts(reading(tokens: [token(.kind, "ideas")], matched: 3, partial: true))
        #expect(storedPartial.last == String(localized: ShellText.palette("palette.readback.partial")), "a stored count warns it may be low")
    }

    @Test("'why SQLite' reads the subject back and states no count")
    func whyQuestion() {
        let parts = PaletteReadBack.parts(reading(operator: .why, tokens: [token(.question, "why")], leftover: "SQLite", matched: 1))
        #expect(parts.count == 1 && parts[0].contains("SQLite"))
    }

    @Test("words left over after the filters are what documents are about")
    func about() {
        let parts = PaletteReadBack.parts(reading(operator: .find, tokens: [token(.kind, "docs")], leftover: "billing", matched: 4))
        #expect(parts.contains { $0.contains("billing") })
    }

    @Test("every capsule has a name, a tooltip that says what it does, and a VoiceOver label; its words come back as plain text")
    func capsules() {
        for t in [token(.kind, "ideas"), token(.kind, "docs"), token(.system, "helm", label: "Helm"), token(.state, "parked"), token(.question, "why", words: "why")] {
            let capsule = PaletteToken(t)
            #expect(!capsule.title.isEmpty && !capsule.help.isEmpty && !capsule.spoken.isEmpty)
            #expect(!capsule.title.hasPrefix("palette."), "a raw string key leaked: \(capsule.title)")
            #expect(capsule.id == "\(t.kind.rawValue):\(t.value)")
        }
        #expect(PaletteToken(token(.system, "helm", label: "Helm")).title == "Helm")
        let multi = PaletteToken(token(.system, "engine", label: "Engine Trim", words: "Engine Trim"))
        #expect(multi.plainWords.contains("engine trim") && multi.plainWords.contains("engine") && multi.plainWords.contains("trim"))
    }
}

@Suite("Palette answer row")
struct PaletteAnswerTests {
    private func answer(
        kind: KnowledgeResultKind = .decision, title: String = "Use SQLite", statement: String = "We use SQLite for the index.", status: String = "accepted",
        holds: KnowledgeUnderstandHolds? = .inForce, replacedBy: String? = nil, rationale: String? = nil, revisit: String? = nil, path: String? = nil
    ) -> KnowledgeUnderstandAnswer {
        KnowledgeUnderstandAnswer(
            kind: kind, id: "D-1", title: title, statement: statement, status: status, holds: holds, replacedByTitle: replacedBy, rationale: rationale,
            revisitWhen: revisit, sourcePath: path
        )
    }

    @Test("a decision answer says whether it still stands, the recorded reason, and where it was written down")
    func decision() {
        let built = PaletteUnderstood.answer(answer(rationale: "One file, no server.", path: "decisions/m0-storage.md"), why: true)
        #expect(built.statement == "We use SQLite for the index.")
        #expect(built.status.contains(KnowledgeText.decisionStatus("accepted")) && built.status.contains(" · "))
        #expect(built.reason?.contains("One file, no server.") == true)
        #expect(built.source?.hasPrefix("decisions/m0-storage.md") == true)
        #expect(built.spoken.contains(built.status))
    }

    @Test("a decision with no recorded reason says so for a why question, and is silent for a plain list")
    func noReason() {
        #expect(PaletteUnderstood.answer(answer(), why: true).reason == String(localized: ShellText.palette("palette.answer.noReason")))
        #expect(PaletteUnderstood.answer(answer(), why: false).reason == nil)
    }

    @Test("a replaced decision names what replaced it; a statement that repeats the title is left out")
    func replaced() {
        let named = PaletteUnderstood.answer(answer(status: "superseded", holds: .replaced, replacedBy: "Use Postgres"), why: false)
        #expect(named.status.contains("Use Postgres"))
        let unnamed = PaletteUnderstood.answer(answer(status: "superseded", holds: .replaced), why: false)
        #expect(unnamed.status != named.status)
        #expect(PaletteUnderstood.answer(answer(statement: "Use SQLite"), why: false).statement == nil)
        #expect(PaletteUnderstood.answer(answer(statement: ""), why: false).statement == nil)
    }

    @Test("an idea answer gives why it was not taken, else when to revisit it")
    func idea() {
        let why = PaletteUnderstood.answer(answer(kind: .idea, holds: nil, rationale: "Too early."), why: false)
        #expect(why.reason?.contains("Too early.") == true)
        let revisit = PaletteUnderstood.answer(answer(kind: .idea, holds: nil, revisit: "the API stabilises"), why: false)
        #expect(revisit.reason?.contains("the API stabilises") == true)
        #expect(PaletteUnderstood.answer(answer(kind: .idea, holds: nil), why: true).reason == nil, "an idea with no reason says nothing, not 'no reason'")
    }
}

@Suite("Palette model: reading the question")
@MainActor
struct PaletteReadBackModelTests {
    private func model(_ source: StubPaletteSource) -> PaletteModel {
        PaletteModel(
            source: source,
            context: { PaletteContext(repoID: "r_tell", scope: PaletteFixtures.scope, repoRoot: "/repo", title: "telltale · main") },
            commands: { PaletteFixtures.commands }, isOffline: { false }, isIndexing: { false }, defaults: UserDefaults(suiteName: UUID().uuidString) ?? .standard
        )
    }

    private func settle(_ model: PaletteModel) async throws {
        for _ in 0 ..< 400 {
            if !model.isSearching, model.settledCount != nil { return }
            try await Task.sleep(for: .milliseconds(10))
        }
        Issue.record("the palette never settled")
    }

    private func opened(_ source: StubPaletteSource) async throws -> PaletteModel {
        let m = model(source)
        m.open()
        for _ in 0 ..< 300 where m.isCatalogLoading { try await Task.sleep(for: .milliseconds(10)) }
        return m
    }

    @Test("a question the daemon understood puts its words in capsules, reads itself back, and lists what it found")
    func capsulesAndLine() async throws {
        var source = StubPaletteSource()
        source.reading = { _ in
            reading(
                tokens: [token(.kind, "ideas", words: "ideas"), token(.system, "engine-trim", label: "Engine Trim", words: "trim", start: 6, settled: true)], matched: 1,
                rows: [KnowledgeUnderstandRow(kind: .idea, id: "I-3", title: "Trim autotuning", status: "proposed", system: "Engine Trim")]
            )
        }
        let m = try await opened(source)
        m.query = "ideas trim "
        try await settle(m)
        #expect(m.tokens.map(\.value) == ["ideas", "engine-trim"])
        #expect(m.hasTokens && m.query.isEmpty, "the words moved out of the field into capsules")
        #expect(m.readBack?.contains("Engine Trim") == true && m.readBackSpoken != nil)
        #expect(m.items.contains { $0.id == "idea:I-3" })
    }

    @Test("the last capsule comes back as text on Delete in an empty field; Esc turns them all back into words")
    func removing() async throws {
        var source = StubPaletteSource()
        source.reading = { _ in reading(tokens: [token(.kind, "ideas", words: "ideas")], matched: 0) }
        let m = try await opened(source)
        m.query = "ideas "
        try await settle(m)
        #expect(m.tokens.count == 1 && m.removeLastToken() == true)
        #expect(m.tokens.isEmpty && m.query.hasPrefix("ideas"))
        #expect(m.removeLastToken() == false && m.removeAllTokens() == false)

        source.reading = { _ in reading(tokens: [token(.kind, "ideas", words: "ideas"), token(.state, "open", words: "open", start: 6)]) }
        let two = try await opened(source)
        two.query = "ideas open "
        try await settle(two)
        #expect(two.tokens.count == 2 && two.removeAllTokens())
        #expect(two.tokens.isEmpty && two.query.contains("ideas") && two.query.contains("open"))
    }

    @Test("Delete does nothing while there is still text in the field")
    func deleteNeedsEmptyField() async throws {
        var source = StubPaletteSource()
        source.reading = { _ in reading(tokens: [token(.kind, "ideas", words: "ideas")]) }
        let m = try await opened(source)
        m.query = "ideas "
        try await settle(m)
        m.query = "x"
        #expect(m.removeLastToken() == false && m.tokens.count == 1)
    }

    @Test("a daemon that cannot read questions leaves the words as they are and shows no read-back")
    func notUnderstoodStaysText() async throws {
        let m = try await opened(StubPaletteSource())
        m.query = "trim control"
        try await settle(m)
        #expect(m.tokens.isEmpty && m.readBack == nil && m.query == "trim control")
    }

    @Test("a why question the record cannot answer says what is missing")
    func gap() async throws {
        var source = StubPaletteSource()
        source.reading = { _ in reading(operator: .why, tokens: [token(.question, "why", words: "why")], leftover: "SQLite", noReasonFor: "SQLite") }
        let m = try await opened(source)
        m.query = "why SQLite"
        try await settle(m)
        #expect(m.answerGap == "SQLite")
        #expect(m.readBack?.contains("SQLite") == true)
    }

    @Test("a slower, older reading never overwrites a newer question")
    func staleReading() async throws {
        var source = StubPaletteSource()
        source.reading = { query in
            if query.hasPrefix("slow") { try? await Task.sleep(for: .milliseconds(500)) }
            return reading(tokens: [], leftover: query, matched: query.hasPrefix("slow") ? 99 : 1)
        }
        let m = try await opened(source)
        m.query = "slow one"
        try await Task.sleep(for: .milliseconds(150))
        m.query = "fast one"
        try await settle(m)
        try await Task.sleep(for: .milliseconds(600))
        #expect(m.readBack?.contains("99") != true)
    }
}
