import Foundation
import PlumbClient
import PlumbRender
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// Every key and quick action against the exact op it sends (FixtureShellBackend's recorded writes).
@MainActor
@Suite("TriageController", .timeLimit(.minutes(5)))
struct TriageControllerTests {
    private static let ids = TriageFixtureIDs.findings

    private func findings(_ count: Int = 3) -> [TodayItem] {
        (0 ..< count).map { TodayFixtures.finding("i_\($0)", findingID: Self.ids[$0], doc: "d_\($0)") }
    }

    // MARK: Keys to findings.setState

    @Test("C V H X ⌫ S send findings.setState with the matching state, extent item and a fresh key", arguments: [
        (TriageKeyPress("c"), FindingJudgment.confirmed),
        (TriageKeyPress("v"), .verifiedCorrect),
        (TriageKeyPress("h"), .historical),
        (TriageKeyPress("x"), .dismissed),
        (TriageKeyPress(.deleteBackward), .dismissed),
        (TriageKeyPress("s"), .suspected),
    ])
    func stateKeys(_ press: TriageKeyPress, _ state: FindingJudgment) async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_0")
        #expect(await harness.press(press) == [true])
        let sent = try #require(harness.setStates.first)
        #expect(harness.setStates.count == 1)
        #expect(sent.findingIds == [Self.ids[0]])
        #expect(sent.state == state)
        #expect(sent.extent == .item)
        #expect(sent.reason == nil)
        #expect(sent.expectedEvidenceHash == nil, "no detail loaded: no hash to send")
        #expect(sent.meta.repoID == "r_1")
        #expect(sent.meta.idempotencyKey.hasPrefix("ik-"))
    }

    @Test("⌥E and ⇧⌥E judge at once with extent document and docs_like_this")
    func extents() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_0")
        await harness.press(TriageKeyPress("e", modifiers: .option))
        harness.controller.focus("i_1")
        await harness.press(TriageKeyPress("e", modifiers: [.shift, .option]))
        #expect(harness.setStates.map(\.extent) == [.document, .docsLikeThis])
        #expect(harness.setStates.map(\.state) == [.intentionalException, .intentionalException])
        #expect(harness.setStates.map(\.findingIds) == [[Self.ids[0]], [Self.ids[1]]])
        #expect(Set(harness.setStates.map(\.meta.idempotencyKey)).count == 2, "every write has its own key")
    }

    @Test("E opens the reason field (keys inert while it has focus); ↩ saves the reason, an empty one sends none")
    func reason() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("e"))
        #expect(controller.reasonPrompt?.itemIDs == ["i_0"])
        #expect(harness.backend.writes.isEmpty)
        #expect(controller.textInputActive)
        #expect(!controller.gate.isEnabled)
        #expect(await harness.press(TriageKeyPress("x")) == [false], "typing in the field never judges")
        controller.reasonPrompt?.reason = "  duplicate for offline use "
        controller.saveReason()
        await controller.idle()
        #expect(harness.setStates.first?.reason == "duplicate for offline use")
        #expect(harness.setStates.first?.extent == .item)
        #expect(harness.setStates.first?.state == .intentionalException)
        #expect(controller.focusedItemID == "i_1")

        await harness.press(TriageKeyPress("e"))
        controller.saveReason()
        await controller.idle()
        #expect(harness.setStates.count == 2)
        #expect(harness.setStates.last?.reason == nil)
        await harness.press(TriageKeyPress("e"))
        controller.cancelReason()
        await controller.idle()
        #expect(harness.setStates.count == 2, "Escape judges nothing")
    }

    @Test("after ? loads findings.get, the write carries expected_evidence_hash; the detail is cached")
    func evidenceHash() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_0")
        await harness.press(TriageKeyPress("?"))
        #expect(harness.controller.layer(of: "i_0") == .why)
        await harness.press(TriageKeyPress("?"))
        #expect(harness.controller.layer(of: "i_0") == .card)
        await harness.press(TriageKeyPress("?"))
        #expect(harness.backend.detailReads == [Self.ids[0]], "cached per item")
        await harness.press(TriageKeyPress("c"))
        let hash = try #require(harness.controller.details[Self.ids[0]]?.evidenceHash)
        #expect(harness.setStates.first?.expectedEvidenceHash == [Self.ids[0]: hash])
    }

    @Test("only actions in quick_actions act; an unlisted key is passed on")
    func onlyListedActions() async throws {
        let item = TodayFixtures.finding("i_0", findingID: Self.ids[0], actions: [.confirm, .dismiss])
        let harness = try await TriageHarness(items: [item, TodayFixtures.finding("i_1", findingID: Self.ids[1])])
        harness.controller.focus("i_0")
        #expect(await harness.press(TriageKeyPress("h"), TriageKeyPress("s"), TriageKeyPress("p")) == [false, false, false])
        #expect(harness.backend.writes.isEmpty)
        #expect(harness.controller.availableActions == [.confirm, .dismiss])
    }

    // MARK: Inertness

    @Test("no focus, VoiceOver quick nav, type-select and a text field make every single key inert")
    func inert() async throws {
        let accessibility = AccessibilityState()
        let harness = try await TriageHarness(items: findings(), accessibility: accessibility)
        let controller = harness.controller
        #expect(await harness.press(TriageKeyPress("c")) == [false], "no card focused")
        controller.focus("i_0")
        accessibility.voiceOverRunning = true
        #expect(await harness.press(TriageKeyPress("c"), TriageKeyPress(.space)) == [false, false])
        #expect(!controller.showsKeycaps(for: "i_0"))
        #expect(await harness.press(TriageKeyPress(.downArrow)) == [true], "arrows still move under VoiceOver")
        #expect(controller.focusedItemID == "i_1")
        #expect(controller.availableActions.contains(.confirm), "the same actions stay reachable through the Judge menu")
        accessibility.voiceOverRunning = false
        controller.listDidTypeSelect()
        #expect(await harness.press(TriageKeyPress("c")) == [false])
        harness.clock.advance(1)
        controller.externalTextInputActive = true
        #expect(await harness.press(TriageKeyPress("c")) == [false])
        controller.externalTextInputActive = false
        #expect(controller.showsKeycaps(for: "i_1"))
        #expect(!controller.showsKeycaps(for: "i_0"), "keycaps only on the focused card")
        #expect(harness.backend.writes.isEmpty)
        harness.clock.advance(2)
        #expect(await harness.press(TriageKeyPress("c")) == [true])
        #expect(harness.setStates.count == 1)
    }

    @Test("-PlumbSimulateQuickNav forces quick nav on")
    func simulatedQuickNav() async throws {
        let harness = try await TriageHarness(items: findings(), accessibility: AccessibilityState(simulateQuickNav: true))
        harness.controller.focus("i_0")
        #expect(await harness.press(TriageKeyPress("c")) == [false])
        #expect(harness.backend.writes.isEmpty)
    }

    @Test("two letters typed into the list within a second start type-select: triage keys go inert")
    func typedLetters() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_0")
        #expect(await harness.press(TriageKeyPress("a"), TriageKeyPress("b"), TriageKeyPress("c")) == [false, false, false])
        #expect(harness.backend.writes.isEmpty)
        harness.clock.advance(1.5)
        #expect(await harness.press(TriageKeyPress("c")) == [true])
    }

    @Test("a triage letter that continues a typed prefix is inert: a then x within the window dismisses nothing")
    func prefixContinuation() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_0")
        #expect(await harness.press(TriageKeyPress("a"), TriageKeyPress("x")) == [false, false])
        #expect(harness.backend.writes.isEmpty)
    }

    // MARK: Focus

    @Test("after a key the next card takes focus; after the last card, the previous one")
    func focusAdvance() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("c"))
        #expect(controller.focusedItemID == "i_1")
        #expect(harness.model.focusedItemID == "i_1", "the model's staging follows the focus")
        await harness.removeFromToday(["i_0"])
        controller.focus("i_2")
        await harness.press(TriageKeyPress("x"))
        #expect(controller.focusedItemID == "i_1")
        await harness.press(TriageKeyPress(.upArrow), TriageKeyPress("k"))
        #expect(controller.focusedItemID == "i_1", "↑ at the top stays")
        await harness.press(TriageKeyPress("j"))
        #expect(controller.focusedItemID == "i_2")
    }

    @Test("a key that arrives before the focus moved off a card that left only consumes and moves focus; the next key judges")
    func reconcile() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_1")
        // The card leaves and the key arrives in the same main-actor turn, before the order observer runs, so the
        // key's own reconcile is what moves focus (a removal event would race the observer; see reconcileWithoutKey).
        harness.model.needsYou.removeAll { $0.itemID == "i_1" }
        #expect(harness.controller.handle(TriageKeyPress("c")))
        await harness.controller.idle()
        #expect(harness.setStates.isEmpty, "the card that took focus was never seen focused")
        #expect(harness.controller.focusedItemID == "i_2")
        await harness.press(TriageKeyPress("c"))
        #expect(harness.setStates.first?.findingIds == [Self.ids[2]])
    }

    @Test("when cards above the focused one left after judgments, the focused card leaving moves focus to the card right after it")
    func reconcileAfterEarlierRemovals() async throws {
        let harness = try await TriageHarness(items: findings(5))
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("c"), TriageKeyPress("c"))
        #expect(controller.focusedItemID == "i_2")
        await harness.removeFromToday(["i_0", "i_1"])
        _ = await eventually(3) { controller.lastFocusIndex == 0 }
        await harness.removeFromToday(["i_2"])
        let moved = await eventually(3) { controller.focusedItemID == "i_3" }
        #expect(moved, "the card that took the focused card's place, not one further down")
    }

    @Test("a key that is not a triage command is passed on even right after the focused card left")
    func reconcilePassesOtherKeys() async throws {
        let accessibility = AccessibilityState()
        let harness = try await TriageHarness(items: findings(), accessibility: accessibility)
        harness.controller.focus("i_1")
        harness.model.needsYou.removeAll { $0.itemID == "i_1" }
        #expect(!harness.controller.handle(TriageKeyPress("q")), "no triage meaning: not consumed")
        harness.controller.focus("i_0")
        harness.model.needsYou.removeAll { $0.itemID == "i_0" }
        accessibility.voiceOverRunning = true
        #expect(!harness.controller.handle(TriageKeyPress("c")), "quick nav: single keys stay inert")
        #expect(harness.setStates.isEmpty)
    }

    @Test("while the E reason field is open another judgment is refused, so ↩ sends exactly one write")
    func promptBlocksActions() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("e"))
        #expect(controller.availableActions.isEmpty)
        controller.perform(.dismiss, extent: .item)
        controller.saveReason()
        await controller.idle()
        #expect(harness.setStates.count == 1)
        #expect(harness.setStates.first?.state == .intentionalException)
    }

    @Test("focus moves without any key when the focused card leaves")
    func reconcileWithoutKey() async throws {
        let harness = try await TriageHarness(items: findings())
        harness.controller.focus("i_1")
        await harness.removeFromToday(["i_1"])
        let moved = await eventually(3) { harness.controller.focusedItemID == "i_2" }
        #expect(moved)
        #expect(harness.setStates.isEmpty)
    }

    // MARK: Batch

    @Test("⇧↓ extends across items of the same kind only; one key judges the batch in one call")
    func batch() async throws {
        let items = [
            TodayFixtures.finding("i_0", findingID: Self.ids[0]),
            TodayFixtures.doc("n_0", kind: .newDocument, actions: [.keep]),
            TodayFixtures.finding("i_1", findingID: Self.ids[1]),
            TodayFixtures.finding("i_2", findingID: Self.ids[2]),
            TodayFixtures.finding("i_3", findingID: Self.ids[3]),
        ]
        let harness = try await TriageHarness(items: items)
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress(.downArrow, modifiers: .shift), TriageKeyPress(.downArrow, modifiers: .shift))
        #expect(controller.selection == ["i_0", "i_1", "i_2"], "the new document is skipped")
        await harness.press(TriageKeyPress(.upArrow, modifiers: .shift))
        #expect(controller.selection == ["i_0", "i_1"])
        await harness.press(TriageKeyPress("x"))
        #expect(harness.setStates.count == 1)
        #expect(harness.setStates.first?.findingIds == [Self.ids[0], Self.ids[1]])
        #expect(controller.selection.isEmpty)
        #expect(controller.focusedItemID == "i_2", "the next card after the batch's last")
        #expect(controller.judgedCount == 2)
    }

    @Test("a batch over 200 findings is sent in calls of at most 200, each with its own key")
    func batchLimit() async throws {
        let items = (0 ..< 250).map { TodayFixtures.finding("i_\($0)", findingID: "f_\($0)") }
        let harness = try await TriageHarness(items: items)
        let controller = harness.controller
        controller.focus("i_0")
        for _ in 0 ..< 249 {
            controller.handle(TriageKeyPress(.downArrow, modifiers: .shift))
        }
        #expect(controller.selection.count == 250)
        await harness.press(TriageKeyPress("c"))
        #expect(harness.setStates.map(\.findingIds.count) == [200, 50])
        #expect(Set(harness.setStates.map(\.meta.idempotencyKey)).count == 2)
        #expect(controller.judgedCount == 250)
    }

    @Test("a batch across repositories is sent as one call per repository, each with its own repo_id")
    func batchAcrossRepos() async throws {
        var items = [
            TodayFixtures.finding("i_0", findingID: Self.ids[0]),
            TodayFixtures.finding("i_1", findingID: Self.ids[1]),
            TodayFixtures.finding("i_2", findingID: Self.ids[2]),
        ]
        items[1].repoID = "r_2"
        let harness = try await TriageHarness(items: items)
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress(.downArrow, modifiers: .shift), TriageKeyPress(.downArrow, modifiers: .shift))
        await harness.press(TriageKeyPress("x"))
        #expect(harness.setStates.map(\.findingIds) == [[Self.ids[0], Self.ids[2]], [Self.ids[1]]])
        #expect(harness.setStates.map(\.meta.repoID) == ["r_1", "r_2"])
    }

    @Test("? flips layer 2 at once on the card it was pressed on, even when another key follows before idle")
    func whyBindsToItsCard() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        controller.handle(TriageKeyPress("?"))
        controller.handle(TriageKeyPress("c"))
        #expect(controller.layer(of: "i_0") == .why)
        await controller.idle()
        #expect(controller.layer(of: "i_1") == .card)
        #expect(harness.backend.detailReads == [Self.ids[0]])
    }

    @Test("a reason over 500 characters is refused, the prompt stays open, nothing is sent")
    func reasonTooLong() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("e"))
        controller.reasonPrompt?.reason = String(repeating: "a", count: 501)
        controller.saveReason()
        await controller.idle()
        #expect(controller.reasonPrompt != nil)
        #expect(controller.notice == .reasonTooLong)
        #expect(harness.backend.writes.isEmpty)
        #expect(controller.focusedItemID == "i_0")
        controller.reasonPrompt?.reason = String(repeating: "a", count: 500)
        controller.saveReason()
        await controller.idle()
        #expect(harness.setStates.first?.reason?.count == 500)
    }

    @Test("? opens layer 2 on a card without a finding, with no findings.get read")
    func whyWithoutFinding() async throws {
        let harness = try await TriageHarness(items: [TodayFixtures.doc("n_0", kind: .newDocument, actions: [.keep])])
        harness.controller.focus("n_0")
        #expect(await harness.press(TriageKeyPress("?")) == [true])
        #expect(harness.controller.layer(of: "n_0") == .why)
        #expect(harness.backend.detailReads.isEmpty)
    }

    // MARK: Conflict

    @Test("a conflict refetches the finding, shows Evidence changed, changes nothing and keeps focus on the card")
    func conflict() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        let collector = RecordCollector(controller)
        harness.backend.failNextSetStateWithConflict()
        controller.focus("i_0")
        await harness.press(TriageKeyPress("c"))
        #expect(controller.notice == .evidenceChanged(itemIDs: ["i_0"]))
        #expect(harness.backend.detailReads == [Self.ids[0]], "the item's finding is fetched again")
        #expect(controller.focusedItemID == "i_0")
        #expect(controller.judgedCount == 0)
        #expect(harness.setStates.isEmpty, "the daemon applied nothing")
        await harness.press(TriageKeyPress("c"))
        let hash = try #require(controller.details[Self.ids[0]]?.evidenceHash)
        #expect(harness.setStates.first?.expectedEvidenceHash == [Self.ids[0]: hash], "the retry sends the fresh hash")
        _ = await eventually { collector.records.count == 1 }
        collector.cancel()
        #expect(collector.records.first?.itemIDs == ["i_0"])
    }

    // MARK: Results and done

    @Test("every JudgmentResult is emitted with its op; the done line counts the run from its first judgment")
    func recordsAndDone() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        let collector = RecordCollector(controller)
        #expect(controller.doneLine == nil)
        controller.focus("i_0")
        harness.clock.advance(30)
        await harness.press(TriageKeyPress("c"))
        harness.clock.advance(20)
        await harness.press(TriageKeyPress("x"))
        harness.clock.advance(28)
        await harness.press(TriageKeyPress("h"))
        #expect(controller.judgedCount == 3)
        #expect(controller.elapsedSeconds == 48)
        #expect(!controller.isDone)
        await harness.removeFromToday(["i_0", "i_1", "i_2"])
        #expect(controller.isDone)
        _ = await eventually { collector.records.count == 3 }
        collector.cancel()
        let records = collector.records
        let states: [FindingJudgment] = records.compactMap {
            if case let .setState(params) = $0.op {
                params.state
            } else {
                nil
            }
        }
        #expect(states == [.confirmed, .dismissed, .historical])
        #expect(records.map(\.result.judgmentID) == ["j_1", "j_1", "j_1"])
        if ShellText.isCompiled(table: "Triage"), let line = controller.doneLine {
            #expect(String(localized: line) == "All done. 3 judged in 48 seconds.")
        }
    }

    // MARK: H and the doc

    @Test("H offers Mark the doc Historical: documents.annotate mark_authority historical on the subject")
    func docHistorical() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("h"))
        #expect(controller.docHistoricalOffer?.doc.docUID == "d_0")
        controller.acceptDocHistorical()
        await controller.idle()
        let annotate = try #require(harness.annotations.first)
        #expect(annotate.docUID == "d_0")
        #expect(annotate.action == .markAuthority)
        #expect(annotate.authority == .historical)
        #expect(annotate.itemID == nil, "the item already left with the finding")
        #expect(controller.docHistoricalOffer == nil)
        #expect(controller.judgedCount == 1, "the doc override judges no further item")
    }

    // MARK: Non-finding actions

    @Test("quick actions on non-finding cards map to documents.annotate and today.ack")
    func nonFindingActions() async throws {
        let items = [
            TodayFixtures.doc("n_keep", kind: .newDocument, actions: [.keep], doc: "d_a"),
            TodayFixtures.doc("n_notes", kind: .newDocument, actions: [.markWorkingNotes], doc: "d_b"),
            TodayFixtures.doc("n_archive", kind: .newDocument, actions: [.archiveCandidate], doc: "d_c"),
            TodayFixtures.doc("p_doc", kind: .confirmFromPhone, actions: [.markDocHistorical, .findingOnly], doc: "d_d"),
            TodayFixtures.doc("p_only", kind: .confirmFromPhone, actions: [.markDocHistorical, .findingOnly], doc: "d_e"),
            TodayFixtures.doc("s_rev", kind: .sessionReceipt, actions: [.markSessionReviewed]),
            TodayFixtures.doc("c_done", kind: .significantChange, actions: [.done, .snooze]),
            TodayFixtures.doc("c_snooze", kind: .significantChange, actions: [.done, .snooze]),
        ]
        let harness = try await TriageHarness(items: items)
        let controller = harness.controller
        let plan: [(String, TodayAction)] = [
            ("n_keep", .keep), ("n_notes", .markWorkingNotes), ("n_archive", .archiveCandidate), ("p_doc", .markDocHistorical),
            ("p_only", .findingOnly), ("s_rev", .markSessionReviewed), ("c_done", .done), ("c_snooze", .snooze),
        ]
        for (id, action) in plan {
            controller.focus(id)
            controller.perform(action, extent: .item)
        }
        await controller.idle()
        let annotations = harness.annotations
        #expect(annotations.map(\.action) == [.keepClassification, .markAuthority, .archiveCandidate, .markAuthority])
        #expect(annotations.map(\.authority) == [nil, .workingNotes, nil, .historical])
        #expect(annotations.map(\.docUID) == ["d_a", "d_b", "d_c", "d_d"])
        #expect(annotations.map(\.itemID) == ["n_keep", "n_notes", "n_archive", "p_doc"])
        let acks = harness.acks
        #expect(acks.map(\.itemIds) == [["p_only"], ["s_rev"], ["c_done"], ["c_snooze"]])
        #expect(acks.map(\.mode) == [.done, .sessionReviewed, .done, .snooze])
        // TodayFixtures.day is 2025-10-23 08:50 UTC: the next 9:00 is ten minutes later.
        #expect(acks.last?.until == TodayFixtures.day.addingTimeInterval(600))
        #expect(acks.dropLast().allSatisfy { $0.until == nil })
        #expect(Set(harness.backend.writes.map(\.meta)).count == 8)
    }

    @Test("snooze after 9:00 ends at 9:00 the next day")
    func snoozeTomorrow() async throws {
        let harness = try await TriageHarness(items: [TodayFixtures.doc("c", kind: .proposal, actions: [.snooze])])
        harness.clock.advance(3600)
        harness.controller.focus("c")
        harness.controller.perform(.snooze, extent: .item)
        await harness.controller.idle()
        #expect(harness.acks.first?.until == TodayFixtures.day.addingTimeInterval(600 + 86400))
    }

    @Test("Mark superseded by… offers only the documents the item names, then annotates with the choice")
    func supersede() async throws {
        let harness = try await TriageHarness(items: [TodayFixtures.doc("n", kind: .newDocument, actions: [.markSupersededBy], doc: "d_n")])
        let controller = harness.controller
        controller.focus("n")
        controller.perform(.markSupersededBy, extent: .item)
        let picker = try #require(controller.supersedePicker)
        #expect(picker.candidates.map(\.docUID) == ["d_next"], "the peek's document; never the document itself")
        #expect(harness.backend.writes.isEmpty)
        controller.chooseSuccessor(picker.candidates[0])
        await controller.idle()
        let sent = try #require(harness.annotations.first)
        #expect(sent.action == .markSupersededBy)
        #expect(sent.docUID == "d_n")
        #expect(sent.supersededBy == "d_next")
        #expect(sent.itemID == "n")
    }

    @Test("Mark superseded by… is absent when the item names no other document")
    func supersedeAbsent() async throws {
        var item = TodayFixtures.doc("n", kind: .newDocument, actions: [.keep, .markSupersededBy])
        item.peeks = []
        let harness = try await TriageHarness(items: [item])
        harness.controller.focus("n")
        #expect(harness.controller.availableActions == [.keep])
    }

    // MARK: V on a doc-level item, P, openers

    @Test("V on a doc-level item opens the reader's Verify; without a reader it is absent")
    func docLevelVerify() async throws {
        let item = TodayFixtures.finding("d", findingID: nil, kind: .significantChange, doc: "d_v", actions: [.verifiedCorrect])
        let harness = try await TriageHarness(items: [item])
        harness.controller.focus("d")
        #expect(await harness.press(TriageKeyPress("v")) == [true])
        #expect(harness.opened.values == [DocumentOpening.Request(repoID: "r_1", docUID: "d_v", path: "docs/d_v.md", intent: .verify)])
        #expect(harness.backend.writes.isEmpty)

        let bare = try await TriageHarness(items: [item], withOpeners: false)
        bare.controller.focus("d")
        #expect(bare.controller.availableActions.isEmpty)
        #expect(await bare.press(TriageKeyPress("v"), TriageKeyPress(.returnKey), TriageKeyPress("e", modifiers: .command)) == [false, false, false])
    }

    @Test("P copies the fix prompt from findings.get; it is absent once the prompt is known to be empty")
    func fixPrompt() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        controller.focus("i_0")
        await harness.press(TriageKeyPress("p"))
        let prompt = try #require(controller.details[Self.ids[0]]?.fixPrompt)
        #expect(!prompt.isEmpty)
        #expect(harness.copies.values == [prompt])
        #expect(controller.notice == .fixPromptCopied)
        #expect(controller.focusedItemID == "i_0", "P does not advance")
        #expect(harness.backend.writes.isEmpty)

        var empty = try await harness.backend.fixture.findingsGet(FindingsGetParams(findingID: Self.ids[1]))
        empty.fixPrompt = ""
        harness.backend.setDetail(empty)
        controller.focus("i_1")
        await harness.press(TriageKeyPress("?"))
        #expect(!controller.availableActions.contains(.fixPrompt))
        #expect(await harness.press(TriageKeyPress("p")) == [false])
        #expect(harness.copies.count == 1)
    }

    @Test("↩ opens the document, ⌘E opens the subject at the evidence line, ␣ toggles the peek layer")
    func openers() async throws {
        var item = TodayFixtures.finding("i_0", findingID: Self.ids[0], doc: "d_0")
        item.peeks = [PeekExcerpt(label: "v2", path: "docs/v2.md", docUID: "d_v2", startLine: 3, lines: ["a"])]
        let harness = try await TriageHarness(items: [item])
        let controller = harness.controller
        controller.focus("i_0")
        #expect(await harness.press(TriageKeyPress(.returnKey), TriageKeyPress("e", modifiers: .command), TriageKeyPress(.space)) == [true, true, true])
        #expect(harness.opened.values == [
            DocumentOpening.Request(repoID: "r_1", docUID: "d_0", path: "docs/d_0.md", evidence: EvidenceTarget(findingID: Self.ids[0], lineStart: 14))
        ])
        #expect(harness.edited.values == [EditorOpening.Request(repoID: "r_1", path: "docs/d_0.md", line: 14)])
        #expect(controller.layer(of: "i_0") == .peek)
        #expect(controller.quickLookURL(for: item) == nil, "no local_root without the repository row")
        await harness.press(TriageKeyPress(.space))
        #expect(controller.layer(of: "i_0") == .card)
        #expect(harness.backend.writes.isEmpty)
    }

    @Test("opening a finding carries the lines that caused it; Verify and non-findings open the document alone")
    func openCarriesEvidence() async throws {
        var ranged = TodayFixtures.finding("i_0", findingID: Self.ids[0], doc: "d_0")
        ranged.strongestEvidence = EvidenceLine(
            basis: .observed, text: "range",
            evidence: [EvidenceRef(kind: .file, label: "x", basis: .observed, path: "docs/d_0.md", lineStart: 20, lineEnd: 22)]
        )
        let change = TodayFixtures.doc("i_1", kind: .significantChange, actions: [.verifiedCorrect])
        let harness = try await TriageHarness(items: [ranged, change])
        let controller = harness.controller
        #expect(controller.openRequest(for: ranged, intent: .open)?.evidence == EvidenceTarget(findingID: Self.ids[0], lineStart: 20, lineEnd: 22))
        #expect(controller.openRequest(for: ranged, intent: .verify)?.evidence == nil)
        #expect(controller.openRequest(for: change, intent: .open)?.evidence == nil)
        var noLine = ranged
        noLine.strongestEvidence = EvidenceLine(
            basis: .observed, text: "elsewhere", evidence: [EvidenceRef(kind: .file, label: "x", basis: .observed, path: "src/x.go", lineStart: 3)]
        )
        #expect(controller.openRequest(for: noLine, intent: .open)?.evidence == nil, "no line in the subject: the document opens as before")
    }

    @Test("the Judge menu target lists the focused item's actions and performs them with an extent")
    func judgeMenu() async throws {
        let harness = try await TriageHarness(items: findings())
        let controller = harness.controller
        let target: any TriageTarget = controller
        #expect(target.availableActions.isEmpty, "nothing focused: every Judge item disabled")
        controller.focus("i_0")
        #expect(target.availableActions == TodayFixtures.findingActions)
        target.perform(.intentional, extent: .docsLikeThis)
        await controller.idle()
        #expect(harness.setStates.first?.extent == .docsLikeThis)
        #expect(TriageActionText.title(.confirm) != nil)
        #expect(TriageActionText.title(.intentional, extent: .document) != TriageActionText.title(.intentional))
    }
}

private extension RecordedWrite {
    var meta: WriteMeta? {
        switch self {
        case let .findingsSetState(params): params.meta
        case let .todayAck(params): params.meta
        case let .documentsAnnotate(params): params.meta
        default: nil
        }
    }
}
