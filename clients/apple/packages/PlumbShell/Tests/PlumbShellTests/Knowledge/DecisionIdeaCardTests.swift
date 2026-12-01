import Foundation
import PlumbClient
@testable import PlumbShell
import Synchronization
import Testing

/// The Decisions and Ideas cards (pp-05, pp-06) and the "Is it still true?" watches (dw-02): what a card says for each
/// kind of record, that a missing part is left out and never made up, and that the watch switches say what is happening.
private func decision(
    _ key: String = "D-1", title: String = "Poll at 10 Hz", status: String = "accepted", basis: Basis = .observed,
    decision: String? = nil, system: String? = nil, decided: Date? = nil, superseded: String? = nil, supersededTitle: String? = nil,
    tripwires: Int64? = nil, held: Int64? = nil, changed: Int64? = nil, hits: Int64? = nil, path: String? = nil, line: Int64? = nil
) -> DecisionRow {
    DecisionRow(
        key: key, title: title, status: status, sourceKind: "adr", basis: basis, decidedAt: decided, sourcePath: path, sourceLine: line,
        decision: decision, supersededBy: superseded, subsystemTitle: system, supersededByTitle: supersededTitle, tripwiresSet: tripwires,
        assumptionsHeld: held, assumptionsChanged: changed, tripwireHits: hits
    )
}

@Suite("Decision card: health line")
struct DecisionHealthLineTests {
    @Test("each situation has its own words, its own mark shape and a tooltip, and the marks differ so colour is not the only signal")
    func everyKindExplains() {
        let rows: [(DecisionRow, DecisionHealthLine.Kind)] = [
            (decision(status: "superseded", supersededTitle: "Use events"), .replaced),
            (decision(basis: .hypothesis), .notConfirmed),
            (decision(status: "proposed"), .notInUse),
            (decision(status: "rejected"), .notInUse),
            (decision(status: "deferred"), .notInUse),
            (decision(status: "reverted"), .notInUse),
            (decision(status: "mystery"), .notChecked),
            (decision(tripwires: 2, hits: 1), .changed),
            (decision(held: 1, changed: 1), .changed),
            (decision(tripwires: 3), .holds),
            (decision(held: 2), .holds),
            (decision(), .notChecked),
        ]
        for (row, kind) in rows {
            let line = DecisionHealthLine.make(row)
            #expect(line.kind == kind, "\(row.status) \(row.basis)")
            #expect(!line.text.isEmpty && !line.help.isEmpty && !line.symbol.isEmpty)
            #expect(!line.text.hasPrefix("decision."), "a raw string key leaked: \(line.text)")
        }
        let symbols = Dictionary(grouping: rows.map { DecisionHealthLine.make($0.0) }, by: \.kind).mapValues { Set($0.map(\.symbol)).count }
        #expect(symbols.values.allSatisfy { $0 == 1 })
        #expect(Set(rows.map { DecisionHealthLine.make($0.0).symbol }).count >= 6)
    }

    @Test("a replaced decision names what replaced it, or says a later one did")
    func replaced() {
        let named = DecisionHealthLine.make(decision(status: "superseded", supersededTitle: "Use events"))
        #expect(named.text.contains("Use events") && named.tone == .quiet)
        let unnamed = DecisionHealthLine.make(decision(superseded: "D-9"))
        #expect(unnamed.kind == .replaced && !unnamed.text.contains("%"))
        #expect(unnamed.text != named.text)
    }

    @Test("something changed beats still holds; still holds is only said when something was actually checked")
    func honesty() {
        #expect(DecisionHealthLine.make(decision(tripwires: 3, held: 1, changed: 1)).kind == .changed)
        #expect(DecisionHealthLine.make(decision(tripwires: 3, hits: 2)).tone == .watch)
        let none = DecisionHealthLine.make(decision(tripwires: 0, held: 0))
        #expect(none.kind == .notChecked && none.tone == .quiet, "nothing to check against is never 'still holds'")
        #expect(DecisionHealthLine.make(decision(basis: .hypothesis, tripwires: 3)).kind == .notConfirmed, "a guess is never called holding")
        #expect(DecisionHealthLine.make(decision(status: "superseded", tripwires: 3)).kind == .replaced)
    }

    @Test("a decision that holds says how many things are watched, once any are (dw-02), and says nothing for none")
    func watchingN() {
        let one = DecisionHealthLine.make(decision(tripwires: 1))
        let three = DecisionHealthLine.make(decision(tripwires: 3))
        #expect(one.detail?.contains("1") == true && three.detail?.contains("3") == true)
        #expect(one.detail != three.detail)
        #expect(DecisionHealthLine.make(decision(held: 2)).detail == nil, "assumptions alone are not 'watching things'")
        #expect(DecisionHealthLine.make(decision(tripwires: 1, hits: 1)).detail == nil, "a changed decision does not say it is quietly watching")
    }
}

@Suite("Decision card: words")
struct DecisionCardContentTests {
    private let now = Date(timeIntervalSince1970: 1_790_000_000) // 2026-09
    private func date(_ year: Int, _ month: Int) -> Date {
        Calendar.current.date(from: DateComponents(year: year, month: month, day: 10, hour: 12)) ?? .distantPast
    }

    @Test("the title is the record's own, else the first sentence of what was decided, else its key")
    func headline() {
        #expect(DecisionWords.headline(decision(title: "  Poll at 10 Hz  ")) == "Poll at 10 Hz")
        #expect(DecisionWords.headline(decision(title: " ", decision: "We poll. It is simple.")) == "We poll.")
        #expect(DecisionWords.headline(decision("D-7", title: "")) == "D-7")
    }

    @Test("first sentence: stops at a full stop, takes the first paragraph, and is cut at 160 characters with an ellipsis")
    func firstSentence() {
        #expect(DecisionWords.firstSentence("One. Two.") == "One.")
        #expect(DecisionWords.firstSentence("Line one\nLine two") == "Line one")
        #expect(DecisionWords.firstSentence("   ") == nil && DecisionWords.firstSentence("") == nil)
        let long = DecisionWords.firstSentence(String(repeating: "word ", count: 80))
        #expect(long?.count == 158 && long?.hasSuffix("…") == true)
    }

    @Test("decided in a month, with the year only when it is not this year; nothing when the record has no date")
    func decidedIn() {
        let sameYear = Calendar.current.component(.year, from: now)
        #expect(DecisionWords.decidedIn(nil, now: now) == nil)
        let this = DecisionWords.decidedIn(date(sameYear, 3), now: now)
        let earlier = DecisionWords.decidedIn(date(sameYear - 2, 3), now: now)
        #expect(this?.contains(String(sameYear)) == false)
        #expect(earlier?.contains(String(sameYear - 2)) == true)
    }

    @Test("the summary is the decided sentence only when it adds to the title")
    func summary() {
        let title = "Poll at 10 Hz"
        #expect(DecisionWords.summary(decision(decision: "Poll at 10 Hz."), title: title) == nil)
        #expect(DecisionWords.summary(decision(decision: "We poll at 10 Hz because events were flaky."), title: title) == nil, "it repeats the title")
        #expect(DecisionWords.summary(decision(decision: "Events were flaky on old hardware."), title: title) == "Events were flaky on old hardware.")
        #expect(DecisionWords.summary(decision(decision: nil), title: title) == nil)
    }

    @Test("plain words say 'under discussion' for a proposal; the technical register keeps the record's word")
    func registers() {
        #expect(DecisionWords.status("proposed", register: .plain) != DecisionWords.status("proposed", register: .technical))
        #expect(DecisionWords.status("accepted", register: .plain) == DecisionWords.status("accepted", register: .technical))
    }

    @Test("a card leaves out what the record lacks, and the developer register adds where it was found")
    func card() {
        let bare = DecisionCardContent.make(decision(), register: .plain, now: now)
        #expect(bare.facts.isEmpty && bare.source == nil && bare.summary == nil)
        let rich = DecisionCardContent.make(
            decision(system: "Engine Trim", decided: date(2026, 3), path: "docs/adr/0007.md", line: 12), register: .technical, now: now
        )
        #expect(rich.facts.hasPrefix("Engine Trim · ") && rich.facts.split(separator: "·").count == 2)
        #expect(rich.source?.contains("docs/adr/0007.md") == true && rich.source?.contains("12") == true)
        let plain = DecisionCardContent.make(decision(system: "Engine Trim", path: "docs/adr/0007.md"), register: .plain, now: now)
        #expect(plain.source == nil, "no file paths for a reader who is not technical")
    }

    @Test("VoiceOver reads the title, status, system, health and what to do, and says when it is only suggested by AI")
    func spoken() {
        let card = DecisionCardContent.make(decision(basis: .hypothesis, system: "Engine Trim"), register: .plain, now: now)
        #expect(card.spoken.hasPrefix("Poll at 10 Hz. "))
        #expect(card.spoken.contains("Engine Trim") && card.spoken.contains(card.health.text) && card.spoken.contains(card.health.help))
        #expect(card.spoken.contains(KnowledgeText.w("decision.spoken.guessed", "Suggested by on-device AI")))
        let sure = DecisionCardContent.make(decision(), register: .plain, now: now)
        #expect(!sure.spoken.contains(KnowledgeText.w("decision.spoken.guessed", "Suggested by on-device AI")))
        #expect(sure.basis != card.basis)
    }
}

private func idea(
    _ title: String = "Autotune trim", status: String = "proposed", summary: String? = nil, reasoning: String? = nil, whyNot: String? = nil,
    revisit: String? = nil, system: String? = nil, basis: Basis = .observed
) -> IdeaRow {
    IdeaRow(
        key: "I-1", title: title, status: status, basis: basis, extractor: "rule:ideas@1", summary: summary, sourcePath: "src/ble.go",
        sourceLine: 88, reasoning: reasoning, whyNot: whyNot, revisitWhen: revisit, subsystemTitle: system
    )
}

@Suite("Idea card")
struct IdeaCardContentTests {
    @Test("revisit: the verb is stripped, quotes and full stops trimmed, one line for the card and the whole for the page")
    func revisit() {
        #expect(IdeaRevisit.make(nil) == nil && IdeaRevisit.make("   ") == nil)
        // BUG (tq-05): the text is trimmed before the "Revisit when " prefix is looked for, so a bare "Revisit when" keeps
        // its own label as the condition and the card reads "Revisit when Revisit when". Knowledge/IdeaCard.swift:make.
        withKnownIssue("a bare 'Revisit when' is shown as its own condition (IdeaCard.swift IdeaRevisit.make)") {
            #expect(IdeaRevisit.make("Revisit when ") == nil)
        }
        for raw in ["Revisit when the API stabilises.", "revisit if the API stabilises", "when the API stabilises", "\"the API stabilises\""] {
            #expect(IdeaRevisit.make(raw)?.full == "the API stabilises", "\(raw)")
        }
        let two = IdeaRevisit.make("the API stabilises. Then check the docs.")
        #expect(two?.short == "the API stabilises" && two?.full == "the API stabilises. Then check the docs")
        #expect(two?.sentence.hasSuffix("the API stabilises") == true)
        #expect(two?.help.isEmpty == false, "the tooltip says Plumb does not watch for it yet")
    }

    @Test("a set-aside idea leads with why it was not taken; others lead with why they are interesting")
    func reasoning() {
        let title = "Autotune trim"
        let deferred = IdeaWords.reasoningLine(idea(status: "deferred", reasoning: "It would help.", whyNot: "Too early."), title: title)
        let rejected = IdeaWords.reasoningLine(idea(status: "rejected", reasoning: "It would help.", whyNot: "Too risky."), title: title)
        let open = IdeaWords.reasoningLine(idea(reasoning: "It would help.", whyNot: "Too early."), title: title)
        #expect(deferred?.contains("Too early.") == true && rejected?.contains("Too risky.") == true)
        #expect(deferred != rejected && !(deferred ?? "").contains("%"))
        #expect(open == "It would help.")
        #expect(IdeaWords.reasoningLine(idea(summary: "A summary."), title: title) == "A summary.")
        #expect(IdeaWords.reasoningLine(idea(), title: title) == nil)
        // BUG (tq-05): "never repeats the title" compares the sentence with its full stop to the title without one, so a
        // reasoning that is just the title ("Autotune trim.") is shown under it. Knowledge/IdeaCard.swift:IdeaWords.clean.
        withKnownIssue("a reasoning line equal to the title plus a full stop is not recognised as a repeat (IdeaCard.swift IdeaWords.clean)") {
            #expect(IdeaWords.reasoningLine(idea(reasoning: "Autotune trim."), title: title) == nil, "never repeats the title")
        }
        #expect(IdeaWords.reasoningLine(idea(reasoning: "Autotune trim"), title: title) == nil, "the same words without a full stop are caught")
        #expect(IdeaWords.reasoningLine(idea(whyNot: "Costly."), title: title)?.contains("Costly.") == true, "a why-not still shows when it is all there is")
    }

    @Test("the plain register says Suggested, Done and Left alone; the technical register keeps the record's words")
    func status() {
        for raw in ["proposed", "implemented", "abandoned"] {
            #expect(IdeaWords.status(raw, register: .plain) != IdeaWords.status(raw, register: .technical), "\(raw)")
        }
        #expect(IdeaWords.status("deferred", register: .plain) == IdeaWords.status("deferred", register: .technical))
        #expect(IdeaWords.isSetAside("deferred") && IdeaWords.isSetAside("rejected") && IdeaWords.isSetAside("abandoned") && !IdeaWords.isSetAside("proposed"))
        #expect(IdeaWords.whyNotTitle("deferred") == IdeaWords.whyNotTitle("proposed"))
        #expect(IdeaWords.whyNotTitle("rejected") != IdeaWords.whyNotTitle("deferred"))
    }

    @Test("the card names its system, drops absent parts, and VoiceOver reads revisit and its caveat")
    func card() {
        let bare = IdeaCardContent.make(idea(), register: .plain)
        #expect(bare.system == nil && bare.revisit == nil && bare.reasoning == nil && bare.source == nil)
        let rich = IdeaCardContent.make(idea(reasoning: "It would help.", revisit: "the API stabilises", system: "Engine Trim"), register: .technical)
        #expect(rich.system == "Engine Trim" && rich.source?.contains("src/ble.go") == true)
        #expect(rich.spoken.contains(rich.revisit?.sentence ?? "?") && rich.spoken.contains(rich.revisit?.help ?? "?"))
        #expect(rich.spoken.hasPrefix("Autotune trim. "))
        #expect(IdeaCardContent.make(idea(basis: .hypothesis), register: .plain).spoken.contains(KnowledgeText.w("idea.spoken.guessed", "Suggested by on-device AI")))
        #expect(IdeaWords.headline(idea("", summary: "Try autotuning. It may help.")) == "Try autotuning.")
    }
}

// MARK: Watches

private func watch(_ id: String, on: Bool = true, source: DecisionWatchSource = .person, hits: [TripwireHit] = []) -> DecisionWatch {
    DecisionWatch(id: id, text: "Mentions \(id)", kind: "phrase", pattern: id, source: source, on: on, hitCount: Int64(hits.count), hits: hits)
}

private let watchLog = Mutex<[ObjectIdentifier: WatchScript]>([:])

private struct WatchScript {
    var failures: [ShellError] = []
    var params: [DecisionsSetWatchParams] = []
}

extension LibraryTestBackend {
    fileprivate func failNextWatch(_ error: ShellError) {
        watchLog.withLock { $0[ObjectIdentifier(self), default: WatchScript()].failures.append(error) }
    }

    fileprivate var watchParams: [DecisionsSetWatchParams] { watchLog.withLock { $0[ObjectIdentifier(self)]?.params ?? [] } }

    func decisionsSetWatch(_ params: DecisionsSetWatchParams) async throws -> DecisionsSetWatchResult {
        let failure: ShellError? = watchLog.withLock { log in
            log[ObjectIdentifier(self), default: WatchScript()].params.append(params)
            let script = log[ObjectIdentifier(self)]
            return script?.failures.isEmpty == false ? log[ObjectIdentifier(self)]?.failures.removeFirst() : nil
        }
        if let failure { throw failure }
        let id = params.watchID ?? "w_new"
        return DecisionsSetWatchResult(judgment: JudgmentResult(judgmentID: "j", applied: []), watch: watch(id, on: params.on, source: params.phrase == nil ? .person : .person))
    }
}

@Suite("Decision watches: the switches")
@MainActor
struct DecisionWatchModelTests {
    private func make(read: @escaping DecisionWatchModel.Read = { _ in throw ShellError.stopped }) -> (DecisionWatchModel, LibraryTestBackend) {
        let backend = LibraryTestBackend()
        return (DecisionWatchModel(repoID: "r_tell", backend: backend, writeMeta: WriteMetaFactory(), read: read), backend)
    }

    @Test("switching a watch on says Checking until the page reads the decision again, then stops")
    func checkingUntilReload() async {
        let (model, backend) = make()
        let base = [watch("w1", on: false), watch("w2")]
        await model.set(key: "D-1", watchID: "w1", on: true, base: base, reloads: 4)
        #expect(model.isChecking("w1") && !model.isBusy("w1"), "checking, and the switch is free again")
        #expect(model.watches(for: "D-1", from: nil)?.map(\.id) == ["w1", "w2"], "same order, w1 replaced in place")
        #expect(model.watches(for: "D-1", from: nil)?.first?.on == true)
        #expect(backend.watchParams.first?.watchID == "w1" && backend.watchParams.first?.on == true)
        model.adopt(reloads: 4)
        #expect(model.isChecking("w1"), "the same reload is not newer than the switch")
        model.adopt(reloads: 5)
        #expect(!model.isChecking("w1") && model.watches(for: "D-1", from: nil) == nil, "the page's own read wins again")
    }

    @Test("switching off does not say Checking")
    func off() async {
        let (model, _) = make()
        await model.set(key: "D-1", watchID: "w2", on: false, base: [watch("w2")], reloads: 1)
        #expect(!model.isChecking("w2") && model.watches(for: "D-1", from: nil)?.first?.on == false)
    }

    @Test("what the page reads right after the change replaces the local copy")
    func rereadAfterChange() async {
        let fresh = [watch("w1", on: true, hits: [TripwireHit(path: "docs/a.md", line: 3)])]
        let (model, _) = make(read: { _ in
            DecisionsGetResult(
                decision: decision(), options: [], assumptions: [], supersedes: [], replacedBy: [], tripwires: [], watches: fresh, meta: LibraryFixtures.meta
            )
        })
        await model.set(key: "D-1", watchID: "w1", on: true, base: [watch("w1", on: false)], reloads: 1)
        #expect(model.watches(for: "D-1", from: nil) == fresh)
    }

    @Test("a failed change keeps the failure for its decision, says why, and Try Again repeats the same write")
    func failureAndRetry() async {
        let (model, backend) = make()
        backend.failNextWatch(.connectionLost)
        await model.set(key: "D-1", watchID: "w1", on: true, base: [watch("w1", on: false)], reloads: 1)
        #expect(model.failure(for: "D-1") != nil && model.failure(for: "D-2") == nil && model.failureText != nil)
        #expect(!model.isChecking("w1") && !model.isBusy("w1"))
        let key = model.failure?.meta.idempotencyKey
        await model.retry(base: [watch("w1", on: false)], reloads: 2)
        #expect(model.failure == nil && model.failureText == nil && model.isChecking("w1"))
        #expect(backend.watchParams.count == 2 && backend.watchParams.last?.meta.idempotencyKey == key, "same idempotency key, so it is not applied twice")
    }

    @Test("a person's own watch needs two to two hundred characters; spaces around it are trimmed; nothing is sent otherwise")
    func addPhrase() async {
        let (model, backend) = make()
        #expect(await model.add(key: "D-1", phrase: " a ", base: [], reloads: 1) == false)
        #expect(await model.add(key: "D-1", phrase: String(repeating: "x", count: 201), base: [], reloads: 1) == false)
        #expect(backend.watchParams.isEmpty)
        #expect(await model.add(key: "D-1", phrase: "  use events ", base: [], reloads: 1))
        #expect(backend.watchParams.first?.phrase == "use events" && backend.watchParams.first?.on == true)
        #expect(model.watches(for: "D-1", from: nil)?.count == 1 && !model.adding.contains("D-1"))
    }

    @Test("limits match the protocol: eight of one's own, a minute of Checking")
    func limits() {
        #expect(DecisionWatchModel.ownLimit == 8 && DecisionWatchModel.phraseRange == 2 ... 200)
        #expect(DecisionWatchModel.checkingLimit == .seconds(60))
    }
}
