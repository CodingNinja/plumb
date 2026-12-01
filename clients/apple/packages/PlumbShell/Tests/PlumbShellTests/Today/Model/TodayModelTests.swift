import Foundation
import PlumbClient
import PlumbCore
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

private typealias F = TodayFixtures

private func suite(_ name: String = UUID().uuidString) -> UserDefaults {
    UserDefaults(suiteName: "plumb.test.\(name)") ?? .standard
}

private final class SteppingClock: PlumbClock, @unchecked Sendable {
    private let lock = NSLock()
    private var instant: Date
    init(_ instant: Date) { self.instant = instant }
    func now() -> Date { lock.withLock { instant } }
    func advance(by seconds: TimeInterval) { lock.withLock { instant = instant.addingTimeInterval(seconds) } }
}

@MainActor
private func makeModel(
    _ backend: ScriptedTodayBackend,
    defaults: UserDefaults? = nil,
    clock: any PlumbClock = FixedClock(F.day),
    timeout: any Clock<Duration> = ManualClock()
) -> TodayModel {
    TodayModel(repoID: "r_1", backend: backend, clock: clock, defaults: defaults ?? suite(), timeoutClock: timeout)
}

@MainActor
private func started(_ model: TodayModel, _ backend: ScriptedTodayBackend) async -> Bool {
    model.start()
    return await eventually { model.phase == .ready && backend.isSubscribed(.today) }
}

private let catalogCompiled = ConditionTrait.enabled(if: ShellText.isCompiled(table: "Today"), "catalogs are compiled by make test-shell")

@Suite("Headline formatter")
struct HeadlineFormatterTests {
    private func render(_ headline: TodayHeadline, sinceAway: SinceAway? = nil) -> String {
        HeadlineFormatter.text(headline, sinceAway: sinceAway, locale: Locale(identifier: "en_US"))
    }

    private func headline(_ template: HeadlineTemplate, _ counts: [String: Int64]) -> TodayHeadline {
        TodayHeadline(template: template, text: "wire fallback", counts: counts)
    }

    @Test("every template renders from its counts, with plural forms", catalogCompiled)
    func templates() {
        #expect(render(headline(.allQuiet, [:])) == "Nothing needs a look today.")
        #expect(render(headline(.mostlyInPlumb, ["needs_you": 1])) == "1 thing needs a look.")
        #expect(render(headline(.mostlyInPlumb, ["needs_you": 3])) == "3 things need a look.")
        #expect(render(headline(.drifting, ["drifting": 1, "needs_you": 17])) == "1 key document may be out of date: it mentions code that was deleted.")
        #expect(render(headline(.drifting, ["drifting": 2])) == "2 key documents may be out of date: they mention code that was deleted.")
        let away = SinceAway(days: 5, text: "paragraph")
        #expect(render(headline(.sinceAway, [:]), sinceAway: away) == "Since you were away (5 days)")
        #expect(render(headline(.sinceAway, [:]), sinceAway: SinceAway(days: 1, text: "p")) == "Since you were away (1 day)")
    }

    @Test("an unknown template shows the wire text as the English fallback", catalogCompiled)
    func fallback() {
        #expect(render(headline(HeadlineTemplate(rawValue: "future"), [:])) == "wire fallback")
    }

    @Test("the overnight sentence is its own resource", catalogCompiled)
    func overnight() throws {
        #expect(HeadlineFormatter.overnight(headline(.allQuiet, [:])) == nil)
        var resource = try #require(HeadlineFormatter.overnight(headline(.allQuiet, ["resolved_overnight": 9])))
        resource.locale = Locale(identifier: "en_US")
        #expect(String(localized: resource) == "9 things that needed a look fixed themselves overnight.")
    }

    @Test("the date line is 'Today · Fri 14 Nov' from the given instant", catalogCompiled)
    func dateLine() {
        let friday = Date(timeIntervalSince1970: 1_763_121_600)
        let line = HeadlineFormatter.dateLine(now: friday, locale: Locale(identifier: "en_GB"), timeZone: TimeZone(identifier: "UTC") ?? .gmt)
        #expect(String(localized: line) == "Today · Fri 14 Nov")
    }
}

@Suite("Morning Review grouping")
struct TodayRowsTests {
    @Test("a receipt is a header, its items follow in queue order, the rest keep their place")
    func grouping() {
        let queue = [
            F.item("a"),
            F.item("c2"),
            F.item("r1", kind: .sessionReceipt, severity: nil, children: ["c1", "c2", "missing"]),
            F.item("b"),
            F.item("c1"),
            F.item("r2", kind: .sessionReceipt, severity: nil),
        ]
        let rows = TodayRow.build(from: queue)
        #expect(rows.map(\.id) == ["a", "r1", "c2", "c1", "b", "r2"])
        #expect(rows[1].role == .groupHeader(childCount: 2))
        #expect(rows[2].role == .groupChild(headerID: "r1"))
        #expect(rows[4].role == .ungrouped)
        #expect(rows[5].role == .ungrouped, "a receipt with no listed items is a plain row")
    }

    @Test("an item two receipts name belongs to the first; a receipt never nests in another")
    func overlap() {
        let queue = [
            F.item("r1", kind: .sessionReceipt, severity: nil, children: ["x", "r2"]),
            F.item("r2", kind: .sessionReceipt, severity: nil, children: ["x"]),
            F.item("x"),
        ]
        let rows = TodayRow.build(from: queue)
        #expect(rows.map(\.id) == ["r1", "x", "r2"])
        #expect(rows[0].role == .groupHeader(childCount: 1))
        #expect(rows[2].role == .ungrouped)
    }
}

@MainActor
@Suite("TodayModel")
struct TodayModelTests {
    @Test("loads the summary and every NEEDS YOU page, then follows the topic")
    func loads() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 2, later: 4), needsYou: [F.item("a"), F.item("b")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.needsYou.map(\.itemID) == ["a", "b"])
        #expect(model.progress == 2)
        #expect(model.laterCount == 4)
        #expect(model.later.items.isEmpty, "LATER items load only when expanded")
        #expect(backend.listCalls.allSatisfy { $0.section == .needsYou && $0.limit == 50 })
        model.stop()
    }

    @Test("LATER and RESOLVED items load on expand, with chips applied")
    func expand() async {
        let backend = ScriptedTodayBackend(
            summary: F.summary(needs: 1, later: 2, resolved: ResolvedCount(total: 3, automatic: 2)),
            needsYou: [F.item("a")], later: [F.item("l1"), F.item("l2")], resolved: [F.item("z1")]
        )
        let model = makeModel(backend)
        #expect(await started(model, backend))
        await model.expandLater()
        #expect(model.later.items.map(\.itemID) == ["l1", "l2"])
        await model.expandResolved()
        #expect(model.resolved.items.map(\.itemID) == ["z1"])
        #expect(model.resolved.isExpanded)
        model.collapseLater()
        #expect(!model.later.isExpanded)
        model.stop()
    }

    @Test("a selected chip refetches today.list with the chip")
    func chips() async {
        let backend = ScriptedTodayBackend(
            summary: F.summary(needs: 3),
            needsYou: [F.item("a"), F.item("r", kind: .sessionReceipt, severity: nil), F.item("c", kind: .conflict)]
        )
        let model = makeModel(backend)
        #expect(await started(model, backend))
        await model.toggleChip(.sessions)
        #expect(backend.listCalls.last?.chips == [.sessions])
        #expect(model.needsYou.map(\.itemID) == ["r"])
        #expect(model.progress == 3, "the progress is the daemon's count, whatever the filter shows")
        await model.toggleChip(.sessions)
        #expect(backend.listCalls.last?.chips == nil)
        #expect(model.needsYou.count == 3)
        model.stop()
    }

    @Test("a judgment removes its card and advances the progress; the summary then confirms it")
    func judged() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 3), needsYou: [F.item("a"), F.item("b"), F.item("c")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.progressStart == 3)
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .judged)))
        #expect(await eventually { model.needsYou.map(\.itemID) == ["b", "c"] })
        #expect(model.progress == 2)
        backend.event(.todaySummaryUpdatedV1(F.summary(needs: 2)))
        #expect(await eventually { model.summary?.needsYouCount == 2 })
        #expect(model.progress == 2)
        #expect(model.progressStart == 3)
        model.stop()
    }

    @Test("acknowledged and snoozed leave like judged; held moves the count to LATER")
    func otherRemovals() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 4, later: 1), needsYou: ["a", "b", "c", "d"].map { F.item($0) })
        let model = makeModel(backend)
        #expect(await started(model, backend))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .acknowledged)))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "b", reason: .snoozed)))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "c", reason: .held)))
        #expect(await eventually { model.needsYou.map(\.itemID) == ["d"] })
        #expect(model.progress == 1)
        #expect(model.laterCount == 2)
        model.stop()
    }

    @Test("an auto-resolved item strikes through in place, then leaves and counts as resolved")
    func resolving() async {
        let timeout = ManualClock()
        let backend = ScriptedTodayBackend(
            summary: F.summary(needs: 2, resolved: ResolvedCount(total: 21, automatic: 17)),
            needsYou: [F.item("a"), F.item("b")]
        )
        let model = makeModel(backend, timeout: timeout)
        #expect(await started(model, backend))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .resolvedAuto)))
        #expect(await eventually { model.resolving == ["a"] })
        #expect(model.needsYou.map(\.itemID) == ["a", "b"], "the card stays in place while it fades")
        #expect(model.progress == 1)
        #expect(model.focusOrder == ["b"], "triage skips the card that is striking through")
        #expect(model.summary?.resolvedWeek == ResolvedCount(total: 22, automatic: 18))
        model.finishResolving("a")
        #expect(model.needsYou.map(\.itemID) == ["b"])
        #expect(model.resolving.isEmpty)
        model.stop()
    }

    @Test("a resolving item the view never finishes is removed by the clock timeout")
    func resolvingTimeout() async {
        let timeout = ManualClock()
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 1), needsYou: [F.item("a")])
        let model = makeModel(backend, timeout: timeout)
        #expect(await started(model, backend))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .resolvedAuto)))
        #expect(await eventually { timeout.sleepers == 1 })
        timeout.advance(by: TodayModel.resolvingTimeout)
        #expect(await eventually { model.needsYou.isEmpty && model.resolving.isEmpty })
        model.stop()
    }

    @Test("arrivals append at the end of their section and never above the focused card")
    func staging() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 3), needsYou: [F.item("a"), F.item("b"), F.item("c")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        model.setFocus("b")
        backend.event(.todayItemAddedV1(F.item("n1")))
        #expect(await eventually { model.progress == 4 })
        #expect(model.needsYou.map(\.itemID) == ["a", "b", "c", "n1"], "below the focus the end of the section is safe")
        #expect(model.staged.isEmpty)
        #expect(model.focusOrder.firstIndex(of: "b") == 1)
        model.stop()
    }

    @Test("a new item for a group above the focused card waits until focus moves")
    func stagingInsideGroup() async {
        let backend = ScriptedTodayBackend(
            summary: F.summary(needs: 3),
            needsYou: [F.item("r", kind: .sessionReceipt, severity: nil, children: ["c1", "c2"]), F.item("c1"), F.item("x")]
        )
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.focusOrder == ["r", "c1", "x"])
        model.setFocus("x")
        var late = F.item("c2")
        late.title = "late child"
        backend.event(.todayItemAddedV1(late))
        #expect(await eventually { model.staged.map(\.itemID) == ["c2"] })
        #expect(model.focusOrder == ["r", "c1", "x"], "nothing moved under the focus")
        model.setFocus("r")
        #expect(model.staged.isEmpty)
        #expect(model.focusOrder == ["r", "c1", "c2", "x"], "it joined the end of its group once focus is above it")
        model.stop()
    }

    @Test("an update changes the card in place, also under focus")
    func updatedInPlace() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 2), needsYou: [F.item("a"), F.item("b")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        model.setFocus("a")
        var changed = F.item("a")
        changed.title = "changed"
        backend.event(.todayItemUpdatedV1(changed))
        #expect(await eventually { model.needsYou.first?.title == "changed" })
        #expect(model.needsYou.map(\.itemID) == ["a", "b"])
        model.stop()
    }

    @Test("an item re-added after an undo returns to the position it had, even above the focus")
    func undoReturnsToPlace() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 3), needsYou: [F.item("a"), F.item("b"), F.item("c")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        model.setFocus("c")
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .judged)))
        #expect(await eventually { model.needsYou.map(\.itemID) == ["b", "c"] })
        backend.event(.todayItemAddedV1(F.item("a")))
        #expect(await eventually { model.needsYou.map(\.itemID) == ["a", "b", "c"] })
        #expect(model.progress == 3)
        model.stop()
    }

    @Test("a removed position is forgotten after the window, so a later ordinary add appends at the end")
    func staleRememberedPosition() async {
        let clock = SteppingClock(F.day)
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 3), needsYou: [F.item("a"), F.item("b"), F.item("c")])
        let model = makeModel(backend, clock: clock)
        #expect(await started(model, backend))
        model.setFocus("c")
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .snoozed)))
        #expect(await eventually { model.needsYou.map(\.itemID) == ["b", "c"] })
        clock.advance(by: TodayModel.rememberedWindow + 1)
        backend.event(.todayItemAddedV1(F.item("a")))
        #expect(await eventually { model.progress == 3 })
        #expect(model.needsYou.map(\.itemID) == ["b", "c", "a"], "the stale index is not reused")
        #expect(model.focusOrder.firstIndex(of: "c") == 1, "the focused card did not move")
        model.stop()
    }

    @Test("a reset keeps what is shown, drops events until the snapshot, then replaces everything")
    func reset() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 2), needsYou: [F.item("a"), F.item("b")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        model.setFocus("a")
        backend.push(.reset(SubResetReason(rawValue: "gap")))
        #expect(await eventually { model.isStale })
        #expect(model.needsYou.count == 2, "stale rows stay visible")
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .judged)))
        backend.setList(.needsYou, [F.item("z")])
        var fresh = F.summary(needs: 1)
        fresh.meta = F.meta("snap_2")
        backend.push(.snapshot(.today(fresh)))
        #expect(await eventually { !model.isStale && model.needsYou.map(\.itemID) == ["z"] })
        #expect(model.progress == 1)
        model.stop()
    }

    @Test("an auto-resolve is undone when the item comes back before it faded")
    func resolveComesBack() async {
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 1), needsYou: [F.item("a")])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        backend.event(.todayItemRemovedV1(TodayItemRemoved(itemID: "a", reason: .resolvedAuto)))
        #expect(await eventually { model.resolving == ["a"] })
        backend.event(.todayItemAddedV1(F.item("a")))
        #expect(await eventually { model.resolving.isEmpty })
        #expect(model.needsYou.map(\.itemID) == ["a"])
        #expect(model.progress == 1)
        #expect(model.summary?.resolvedWeek.total == 0)
        model.stop()
    }

    // MARK: Banners and availability

    @Test("one quiet-start banner per quiet-start repository, each with its held count")
    func quietStartBanners() async {
        let quiet = [F.quiet("helm", day: 2, held: 58), F.quiet("notes", day: 1, held: 0)]
        let backend = ScriptedTodayBackend(summary: F.summary(quietStart: quiet))
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.quietStartBanners.map(\.repoID) == ["helm", "notes"])
        #expect(model.quietStartBanners.map(\.heldCount) == [58, 0])
        #expect(model.quietStartBanners.allSatisfy { $0.days == 7 && $0.dailyLimit == 5 })
        model.stop()
    }

    @Test("dismissing a banner is per repository and survives a new model on the same defaults")
    func quietStartDismissal() async {
        let defaults = suite()
        let quiet = [F.quiet("helm"), F.quiet("notes")]
        let backend = ScriptedTodayBackend(summary: F.summary(quietStart: quiet))
        let model = makeModel(backend, defaults: defaults)
        #expect(await started(model, backend))
        model.dismissQuietStart(repoID: "helm")
        #expect(model.quietStartBanners.map(\.repoID) == ["notes"])
        model.stop()
        let again = makeModel(backend, defaults: defaults)
        #expect(await started(again, backend))
        #expect(again.quietStartBanners.map(\.repoID) == ["notes"])
        again.stop()
    }

    @Test("the day-7 line shows once per repository")
    func quietStartOver() async {
        let defaults = suite()
        let backend = ScriptedTodayBackend(summary: F.summary(quietStart: [F.quiet("helm", day: 7, held: 3, ended: true)]))
        let model = makeModel(backend, defaults: defaults)
        #expect(await started(model, backend))
        #expect(model.quietStartBanners.isEmpty)
        #expect(model.quietStartOverLines.map(\.repoID) == ["helm"])
        model.markQuietStartOverSeen(repoID: "helm")
        #expect(model.quietStartOverLines.isEmpty)
        model.stop()
        let again = makeModel(backend, defaults: defaults)
        #expect(await started(again, backend))
        #expect(again.quietStartOverLines.isEmpty)
        again.stop()
    }

    @Test("hypothesis lines need AI available and the window's Show Hypotheses")
    func hypotheses() async throws {
        let line = try F.hypothesis()
        let card = F.item("a", hypothesis: line)
        let pending = F.item("p", aiPending: true)
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 2), needsYou: [card, pending])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.hypothesis(for: card) == line)
        #expect(model.isThinking(pending))
        #expect(model.isThinking(card) == false)
        #expect(model.aiFootnoteKey == nil)
        model.showsHypotheses = false
        #expect(model.hypothesis(for: card) == nil)
        #expect(!model.isThinking(pending))
        model.stop()
    }

    @Test("AI off exposes the footnote reason and hides every AI line")
    func aiOff() async throws {
        let line = try F.hypothesis()
        let reasons: [(AIUnavailableReason, String)] = [
            (.unsupportedDevice, "today.ai_off.unsupported_device"), (.disabled, "today.ai_off.disabled"),
            (.modelNotReady, "today.ai_off.model_not_ready"), (.onDeviceOnly, "today.ai_off.on_device_only"),
            (AIUnavailableReason(rawValue: "future"), "today.ai_off.unknown"),
        ]
        for (reason, key) in reasons {
            let card = F.item("a", hypothesis: line, aiPending: true)
            let backend = ScriptedTodayBackend(
                summary: F.summary(needs: 1, ai: AIAvailability(available: false, reason: reason)), needsYou: [card]
            )
            let model = makeModel(backend)
            #expect(await started(model, backend))
            #expect(model.aiFootnoteKey == key)
            #expect(model.aiFootnote != nil)
            #expect(model.hypothesis(for: card) == nil)
            #expect(!model.isThinking(card))
            model.stop()
        }
    }

    @Test("quick actions are exactly the wire's")
    func quickActions() async {
        let card = F.item("a", actions: [.keep, .markWorkingNotes])
        let backend = ScriptedTodayBackend(summary: F.summary(needs: 1), needsYou: [card])
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.actions(for: card) == [.keep, .markWorkingNotes])
        model.stop()
    }

    @Test("overview modules show only when NEEDS YOU is empty")
    func overview() async {
        let modules = TodayOverview(sourcesOfTruth: [], knowledgeChanges: [], systems: [])
        let empty = ScriptedTodayBackend(summary: F.summary(needs: 0, template: .allQuiet, overview: modules))
        let quiet = makeModel(empty)
        #expect(await started(quiet, empty))
        #expect(quiet.overview != nil)
        quiet.stop()
        let busy = ScriptedTodayBackend(summary: F.summary(needs: 1, overview: modules), needsYou: [F.item("a")])
        let model = makeModel(busy)
        #expect(await started(model, busy))
        #expect(model.overview == nil)
        model.stop()
    }

    @Test("since away exposes the paragraph as sent")
    func sinceAway() async {
        let away = SinceAway(days: 5, text: "Since Monday: 3 docs changed.")
        let backend = ScriptedTodayBackend(summary: F.summary(template: .sinceAway, sinceAway: away))
        let model = makeModel(backend)
        #expect(await started(model, backend))
        #expect(model.sinceAwayParagraph == "Since Monday: 3 docs changed.")
        model.stop()
    }

    @Test("repo rows for a missing folder or lost access, with the snapshot age from the clock", catalogCompiled)
    func missingRows() async throws {
        let indexed = F.day.addingTimeInterval(-2 * 86400)
        func row(_ id: String, _ health: RepoHealth, _ state: RepoState) -> RepoRow {
            RepoRow(repoID: id, name: id, health: health, state: state, needsYouCount: 0, lastIndexedAt: indexed)
        }
        let list = ReposListResult(
            repos: [row("ok", .calm, .ready), row("moved", .calm, .missing), row("locked", .lostAccess, .ready)],
            meta: F.meta()
        )
        let backend = ScriptedTodayBackend(summary: F.summary(), repos: list)
        let model = TodayModel(repoID: nil, backend: backend, clock: FixedClock(F.day), defaults: suite())
        model.start()
        #expect(await eventually { model.missingRepos.count == 2 })
        #expect(model.missingRepos.map(\.repoID) == ["locked", "moved"])
        let caption = try #require(model.snapshotCaption(model.missingRepos[0], locale: Locale(identifier: "en_US")))
        #expect(String(localized: caption) == "As of 2 days ago")
        backend.push(.event(.repoUpdatedV1(row("moved", .calm, .ready))), to: .repos)
        #expect(await eventually { model.missingRepos.map(\.repoID) == ["locked"] })
        model.stop()
    }

    @Test("a model for one repository ignores other repositories' missing rows")
    func missingRowsScoped() async {
        let list = ReposListResult(
            repos: [
                RepoRow(repoID: "r_1", name: "one", health: .calm, state: .missing, needsYouCount: 0),
                RepoRow(repoID: "r_2", name: "two", health: .calm, state: .missing, needsYouCount: 0),
            ],
            meta: F.meta()
        )
        let backend = ScriptedTodayBackend(summary: F.summary(), repos: list)
        let model = makeModel(backend)
        model.start()
        #expect(await eventually { !model.missingRepos.isEmpty })
        #expect(model.missingRepos.map(\.repoID) == ["r_1"])
        #expect(model.missingRepos.first?.snapshotDate == F.day, "the topic's indexed_at is the fallback")
        model.stop()
    }

    @Test("quiet-start and AI copy come from the catalog", catalogCompiled)
    func copy() async throws {
        let backend = ScriptedTodayBackend(summary: F.summary(
            ai: AIAvailability(available: false, reason: .unsupportedDevice), quietStart: [F.quiet("helm", day: 2, held: 184)]
        ))
        let model = makeModel(backend)
        #expect(await started(model, backend))
        var banner = model.bannerText(model.quietStartBanners[0])
        banner.locale = Locale(identifier: "en_US")
        #expect(String(localized: banner) == "Quiet start · day 2 of 7 · 184 findings are waiting in Findings and will arrive here gradually.")
        var foot = try #require(model.aiFootnote)
        foot.locale = Locale(identifier: "en_US")
        #expect(String(localized: foot) == "AI hypotheses off: Apple Intelligence is unavailable on this Mac.")
        var over = model.overText(F.quiet("telltale", day: 7, held: 0, ended: true))
        over.locale = Locale(identifier: "en_US")
        #expect(String(localized: over) == "Quiet start is over for telltale: up to 5 new items a day will appear here.")
        var resolved = model.resolvedSummary
        resolved.locale = Locale(identifier: "en_US")
        #expect(String(localized: resolved) == "0 (0 automatically)")
        model.stop()
    }
}
