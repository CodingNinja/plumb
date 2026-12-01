import Foundation
import PlumbClient
import struct PlumbCore.FixedClock
@testable import PlumbShell
import Synchronization
import Testing

private typealias F = MenuBarFixtures
private typealias T = TodayFixtures

private let locale = Locale(identifier: "en_US")

private func text(_ resource: LocalizedStringResource?) -> String {
    guard var resource else { return "<nil>" }
    resource.locale = locale
    return String(localized: resource)
}

@MainActor
private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
    let deadline = ContinuousClock.now + .seconds(30)
    while ContinuousClock.now < deadline {
        if condition() { return true }
        try? await Task.sleep(for: .milliseconds(10))
    }
    return condition()
}

/// An open panel: the repositories, Today's summary and the queue are read before it returns.
@MainActor
private func open(
    queue: [TodayItem], today: TodaySummary = F.today(), repos: [RepoRow] = [F.repo("a")], failQueue: Bool = false
) async throws -> (MenuBarModel, MenuBarTestBackend) {
    let backend = MenuBarTestBackend(repos: repos, today: today)
    backend.setQueue(queue)
    backend.failQueue(failQueue)
    let model = MenuBarModel(
        backend: backend, clock: FixedClock(F.now), writeMeta: WriteMetaFactory(makeID: { "id" }),
        focusedRepoID: nil, locale: locale
    )
    model.start()
    let ready = await eventually { model.reposLoaded && model.today != nil && model.queueState != .loading }
    try #require(ready, "the panel's reads did not finish (a starved main actor, not a product answer)")
    return (model, backend)
}

private func item(_ id: String, kind: TodayItemKind = .finding, severity: Severity? = .medium, title: String? = nil, repo: String = "r_1") -> TodayItem {
    var made = T.item(id, kind: kind, repo: repo, severity: severity)
    if let title { made.title = title }
    return made
}

private func many(_ count: Int) -> [TodayItem] {
    (0 ..< count).map { item("i\($0)", title: "Claim \($0)") }
}

/// pp-14: the panel opens with Today's own sentence and the top of Today's handful, in Today's own order.
@MainActor
@Suite("MenuBar briefing: the sentence and the top items")
struct MenuBarBriefingTests {
    private func opening(_ count: Int) -> String {
        text(BriefingData.opening(
            count: count, place: String(localized: ShellText.briefing("briefing.place.all")), now: F.now, locale: locale, timeZone: .current
        ))
    }

    // MARK: Sentence

    @Test("before Today has answered, the sentence says Plumb is checking and never that nothing needs a look")
    func checking() {
        let before = MenuBarBriefing.build(today: nil, queue: [], state: .loading, now: F.now, locale: locale)
        #expect(before.phase == .checking)
        #expect(text(before.opening) == "Checking your repositories…")
        #expect(before.items.isEmpty)
        let noQueue = MenuBarBriefing.build(today: F.today(), queue: [], state: .loading, now: F.now, locale: locale)
        #expect(noQueue.phase == .checking, "Today's summary alone is not enough: the queue has not been read")
        #expect(!text(noQueue.opening).contains("Nothing needs a look"))
    }

    @Test("a queue that could not be read says so in plain words and offers Try Again")
    func failed() {
        let failed = MenuBarBriefing.build(today: F.today(), queue: [], state: .failed, now: F.now, locale: locale)
        #expect(failed.phase == .failed)
        #expect(text(failed.opening) == "Plumb couldn't read Today just now.")
        #expect(failed.items.isEmpty)
    }

    @Test("while checks run the rows stay, with Today's own note that they are from the last check")
    func settling() {
        var today = F.today()
        today.settling = true
        let briefing = MenuBarBriefing.build(today: today, queue: many(2), state: .ready, now: F.now, locale: locale)
        #expect(briefing.phase == .checking)
        #expect(text(briefing.opening) == "Checking your repositories…")
        #expect(text(briefing.note) == "What's below is from the last check. Today updates once, when the checks finish.")
        #expect(briefing.items.count == 2)
    }

    @Test("an empty queue says nothing needs a look, in the words Today uses")
    func none() {
        let briefing = MenuBarBriefing.build(today: F.today(needs: 0), queue: [], state: .ready, now: F.now, locale: locale)
        #expect(briefing.phase == .ready)
        #expect(text(briefing.opening) == opening(0))
        #expect(text(briefing.opening).hasSuffix("Nothing needs a look right now."))
        #expect(briefing.items.isEmpty)
        #expect(briefing.moreLine == nil)
    }

    @Test("checks that did not finish with nothing to show never say nothing needs a look")
    func incompleteWithNoItems() {
        var today = F.today(needs: 0)
        today.checksIncomplete = [ChecksIncomplete(repoID: "r_1", repoName: "telltale", snapshot: "snap_9", engines: ["links"], reason: "timeout")]
        let briefing = MenuBarBriefing.build(today: today, queue: [], state: .ready, now: F.now, locale: locale)
        #expect(text(briefing.opening) == "Plumb couldn't finish checking snap_9.")
        #expect(!text(briefing.opening).contains("Nothing needs a look"))
        #expect(text(briefing.note) == "Some checks of snap_9 didn't run, so Today may be missing items.")
    }

    @Test("one item and several: the sentence is Today's own for that count")
    func sentenceFollowsCount() {
        let one = MenuBarBriefing.build(today: F.today(), queue: many(1), state: .ready, now: F.now, locale: locale)
        #expect(text(one.opening) == opening(1))
        #expect(text(one.opening).hasSuffix("One thing in your repositories is worth your judgment today."))
        let three = MenuBarBriefing.build(today: F.today(), queue: many(3), state: .ready, now: F.now, locale: locale)
        #expect(text(three.opening) == opening(3))
        #expect(text(three.opening).hasSuffix("Three things in your repositories are worth your judgment today."))
        #expect(three.items.count == 3)
        #expect(three.moreLine == nil)
    }

    // MARK: Rows

    @Test("at most five rows, then 'N more in Today' counts the rest of Today's handful of seven")
    func cap() {
        let five = MenuBarBriefing.build(today: F.today(), queue: many(5), state: .ready, now: F.now, locale: locale)
        #expect(five.items.count == 5)
        #expect(five.moreLine == nil)
        let seven = MenuBarBriefing.build(today: F.today(), queue: many(7), state: .ready, now: F.now, locale: locale)
        #expect(seven.items.count == 5)
        #expect(text(seven.moreLine) == "2 more in Today")
        let twelve = MenuBarBriefing.build(today: F.today(), queue: many(12), state: .ready, now: F.now, locale: locale)
        #expect(twelve.items.count == 5)
        #expect(text(twelve.moreLine) == "2 more in Today", "Today's handful is seven; the rest wait out of sight in Today too")
        #expect(text(twelve.opening) == opening(7), "the sentence counts the handful, as Today does")
    }

    @Test("the rows come in Today's order: severity first, then kind")
    func order() {
        let queue = [
            item("low", severity: .low), item("high", severity: .high), item("conflict", kind: .conflict, severity: .medium),
            item("medium", severity: .medium),
        ]
        let briefing = MenuBarBriefing.build(today: F.today(), queue: queue, state: .ready, now: F.now, locale: locale)
        #expect(briefing.items.map(\.itemID) == BriefingRanker.rank(queue).prefix(5).map { $0.itemIDs[0] })
        #expect(briefing.items.map(\.itemID) == ["high", "conflict", "medium", "low"])
    }

    @Test("a row is the item's title and place, and VoiceOver reads 'title. place.'")
    func rowWords() {
        var one = item("a", title: "ENGINE_ARCH refs deleted code")
        one.subject = DocRef(docUID: "d_1", path: "docs/ENGINE_ARCH.md")
        let briefing = MenuBarBriefing.build(today: F.today(), queue: [one], state: .ready, now: F.now, locale: locale)
        let row = briefing.items[0]
        #expect(row.title == "ENGINE_ARCH refs deleted code")
        #expect(row.place == "docs/ENGINE_ARCH.md")
        #expect(row.label == "ENGINE_ARCH refs deleted code. docs/ENGINE_ARCH.md.")
        #expect(row.repoID == "r_1")
        #expect(!row.isResolved)
        let bare = MenuBarBriefing.build(today: F.today(), queue: [item("b")], state: .ready, now: F.now, locale: locale).items[0]
        #expect(bare.place == "r_1", "no document: the repository is the place")
    }

    @Test("like items are one row that says how many documents, and new documents say how many are new")
    func stacks() {
        let queue = [item("a", title: "Refs deleted code"), item("b", title: "Refs deleted code"), item("c", title: "Refs deleted code")]
        let stacked = MenuBarBriefing.build(today: F.today(), queue: queue, state: .ready, now: F.now, locale: locale)
        #expect(stacked.items.count == 1)
        #expect(stacked.items[0].itemIDs == ["a", "b", "c"])
        #expect(stacked.items[0].itemID == "a", "the row opens the first of the stack")
        #expect(stacked.items[0].title == "Refs deleted code")
        #expect(stacked.items[0].place == "In 3 documents")
        #expect(stacked.items[0].id.hasPrefix("stack:"))

        let docs = [item("n1", kind: .newDocument, title: "A.md"), item("n2", kind: .newDocument, title: "B.md")]
        let newDocs = MenuBarBriefing.build(today: F.today(), queue: docs, state: .ready, now: F.now, locale: locale).items
        #expect(newDocs.count == 1)
        #expect(newDocs[0].title == "2 new documents")
        #expect(newDocs[0].place == "r_1")
    }

    // MARK: Over the model

    @Test("the model reads the queue on open and builds the same briefing")
    func modelBuilds() async throws {
        let (model, backend) = try await open(queue: many(3))
        #expect(model.briefing.phase == .ready)
        #expect(model.briefing.items.count == 3)
        #expect(text(model.briefing.opening) == opening(3))
        #expect(backend.listCalls >= 1)
    }

    @Test("a failed read shows the failed sentence; Try Again reads again and shows the items")
    func modelFailsThenRetries() async throws {
        let (model, backend) = try await open(queue: many(2), failQueue: true)
        #expect(model.briefing.phase == .failed)
        #expect(text(model.briefing.opening) == "Plumb couldn't read Today just now.")
        backend.failQueue(false)
        model.retryBriefing()
        #expect(await eventually { model.briefing.phase == .ready })
        #expect(model.briefing.items.count == 2)
    }

    // MARK: Events and the frozen order

    @Test("an item that arrives while the panel is open is counted, never put among the rows")
    func newIsCounted() async throws {
        let (model, backend) = try await open(queue: many(3))
        let before = model.briefing.items.map(\.id)
        backend.push(.event(.todayItemAddedV1(item("late", severity: .critical, title: "Brand new"))), to: "today")
        #expect(await eventually { model.briefing.newLine != nil })
        #expect(text(model.briefing.newLine) == "1 new. Open Today to see it.")
        #expect(model.briefing.items.map(\.id) == before, "nothing moves under the pointer, even a critical arrival")
        backend.push(.event(.todayItemAddedV1(item("late2", title: "Another"))), to: "today")
        #expect(await eventually { text(model.briefing.newLine) == "2 new. Open Today to see them." })
        #expect(model.briefing.items.map(\.id) == before)
    }

    @Test("an item that left stays where it was, dimmed, and the keyboard skips it")
    func resolvedStaysDimmed() async throws {
        let queue = [item("a", title: "One"), item("b", title: "Two"), item("c", title: "Three")]
        let (model, backend) = try await open(queue: queue)
        let order = model.briefing.items.map(\.itemID)
        backend.push(.event(.todayItemRemovedV1(TodayItemRemoved(itemID: order[1], reason: .judged))), to: "today")
        #expect(await eventually { model.briefing.items.contains { $0.isResolved } })
        #expect(model.briefing.items.map(\.itemID) == order, "same rows, same places")
        #expect(model.briefing.items.map(\.isResolved) == [false, true, false])
        model.moveSelection(1)
        #expect(model.selectedItemID == model.briefing.items[0].id)
        model.moveSelection(1)
        #expect(model.selectedItemID == model.briefing.items[2].id, "the dimmed row is skipped")
    }

    @Test("a change to an item already shown updates nothing the person is looking at; a change to an unknown item is ignored")
    func updatesAndUnknown() async throws {
        let (model, backend) = try await open(queue: many(2))
        let before = model.briefing.items
        backend.push(.event(.todayItemUpdatedV1(item("ghost", title: "Not in the queue"))), to: "today")
        backend.push(.event(.todayItemUpdatedV1(item("i0", title: "Claim 0 reworded"))), to: "today")
        backend.push(.event(.todaySummaryUpdatedV1(F.today(needs: 2))), to: "today")
        try? await Task.sleep(for: .milliseconds(100))
        #expect(model.briefing.items.map(\.id) == before.map(\.id))
        #expect(model.briefing.newLine == nil, "an unknown update is not an arrival")
    }

    @Test("when checks finish the order is fixed again from the new queue, and 'N new' folds in")
    func refreezeAfterChecking() async throws {
        let (model, backend) = try await open(queue: many(2))
        backend.push(.event(.todayItemAddedV1(item("late", severity: .critical, title: "Brand new"))), to: "today")
        #expect(await eventually { model.briefing.newLine != nil })
        var settling = F.today()
        settling.settling = true
        backend.push(.event(.todaySummaryUpdatedV1(settling)), to: "today")
        #expect(await eventually { model.briefing.phase == .checking })
        #expect(model.briefing.newLine == nil)
        backend.push(.event(.todaySummaryUpdatedV1(F.today())), to: "today")
        #expect(await eventually { model.briefing.phase == .ready })
        #expect(model.briefing.items.first?.itemID == "late", "re-ranked: the critical item now leads")
        #expect(model.briefing.newLine == nil)
    }

    @Test("events before the queue was read are ignored; the read itself brings them")
    func eventBeforeRead() {
        let backend = MenuBarTestBackend(repos: [F.repo("a")], today: F.today())
        let model = MenuBarModel(backend: backend, clock: FixedClock(F.now), locale: locale)
        model.applyQueueEvent(.todayItemAddedV1(item("a")))
        #expect(model.queue.isEmpty)
    }

    // MARK: Keyboard

    @Test("arrows walk the items first, then the repositories; Return opens the item in the window, or that repository's Today")
    func keyboardOverItemsThenRepos() async throws {
        let (model, _) = try await open(queue: [item("a", title: "One"), item("b", title: "Two")], repos: [F.repo("r1"), F.repo("r2")])
        let opened = Mutex<[MenuBarRoute]>([])
        let opening = MenuBarOpening { route in opened.withLock { $0.append(route) } }
        model.moveSelection(1)
        let first = model.briefing.items[0]
        #expect(model.selectedItemID == first.id)
        #expect(model.selectedRowID == nil)
        #expect(model.openSelected(using: opening))
        model.moveSelection(1)
        #expect(model.selectedItemID == model.briefing.items[1].id)
        model.moveSelection(1)
        #expect(model.selectedItemID == nil, "past the items the selection moves to the repositories")
        #expect(model.selectedRowID == "r1")
        #expect(model.openSelected(using: opening))
        model.moveSelection(-1)
        #expect(model.selectedItemID == model.briefing.items[1].id)
        #expect(opened.withLock { $0 } == [.item(repoID: "r_1", itemID: first.itemID), .today(.repo(id: "r1"))])
    }

    @Test("with no items the arrows go straight to the repositories")
    func keyboardWithoutItems() async throws {
        let (model, _) = try await open(queue: [], repos: [F.repo("r1")])
        model.moveSelection(1)
        #expect(model.selectedRowID == "r1")
    }

    // MARK: Offline

    @Test("a subscription that ended for good is kept for the panel, which then says Plumb isn't connected; Try Again clears it")
    func subscriptionEnded() async throws {
        let (model, backend) = try await open(queue: many(1))
        #expect(model.subscriptionError == nil)
        backend.finish("today", throwing: ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true))
        #expect(await eventually { model.subscriptionError != nil })
        model.start()
        #expect(model.subscriptionError == nil, "start again is the panel's Try Again")
    }
}
