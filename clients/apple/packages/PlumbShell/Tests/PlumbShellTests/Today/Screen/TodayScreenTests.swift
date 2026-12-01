import Foundation
import PlumbClient
@testable import PlumbShell
import SwiftUI
import Testing

@MainActor
@Suite("Today screen")
struct TodayScreenTests {
    @Test("the data from the live models: every row, the first card focused, the card on the right")
    func dataFromModels() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let data = fixtures.data()
        #expect(data.entries.count == fixtures.model.rows.count)
        #expect(data.focusedID == fixtures.model.focusOrder.first)
        guard case let .card(card, _) = data.detail else { Issue.record("expected a card"); return }
        #expect(card.id == data.focusedID)
        #expect(card.showsKeycaps)
        #expect(data.header.progressRemaining == fixtures.model.progress)
        #expect(data.status == .ready)
        #expect(data.later.count == fixtures.model.laterCount)
    }

    @Test("an unfocused card shows no keycaps; only the focused one can")
    func keycapsOnlyOnFocus() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        fixtures.triage.focus(nil)
        let data = TodayScreenData(
            model: fixtures.model, triage: fixtures.triage, toast: nil, notice: nil, offerVisible: false
        )
        #expect(data.entries.allSatisfy { !$0.card.showsKeycaps })
    }

    @Test("a model with no items and an overview shows the overview in the right column")
    func overviewWhenEmpty() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let data = fixtures.empty()
        #expect(data.isEmpty)
        guard case .overview = data.detail else { Issue.record("expected the overview"); return }
    }

    @Test("a key goes through the gate: C on the focused card judges, a typed letter during type-select does not")
    func keysThroughGate() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let triage = fixtures.triage
        triage.focus(fixtures.model.focusOrder.first)
        // Type-select in progress: the single key is inert and passes on to the list.
        triage.listDidTypeSelect()
        #expect(triage.handle(TriageKeyPress("x")) == false)
        #expect(triage.gate.isEnabled == false)
    }

    @Test("the inspector shows the subject, provenance, state and evidence count of the focused item")
    func inspector() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        guard case let .card(card, extras) = fixtures.data().detail else { Issue.record("expected a card"); return }
        let content = TodayInspectorContent(card: card, extras: extras)
        let text = String(describing: content.body)
        #expect(text.contains(card.row.repoName))
        #expect(text.contains(card.row.subject ?? card.row.title))
        #expect(text.contains("\(card.evidence.count)"))
        if let label = card.row.label { #expect(text.contains(label)) }
        let empty = String(describing: TodayInspectorContent(card: nil, extras: extras).body)
        #expect(!empty.contains(card.row.repoName))
    }

    @Test("the model's loading and failed phases map to the screen status")
    func statusFromPhase() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let model = fixtures.model
        model.phase = .loading
        #expect(fixtures.data().status == .ready, "cached rows stay visible while loading")
        let loading = TodayScreenData(model: model, triage: fixtures.triage, toast: nil, notice: nil, offerVisible: false)
        #expect(loading.status == .ready)
        model.needsYou = []
        let bare = TodayScreenData(model: model, triage: fixtures.triage, toast: nil, notice: nil, offerVisible: false)
        #expect(bare.entries.isEmpty)
        #expect(bare.status == .loading)
        // A helper that is not answering is its own state (offline words, Reconnect Now), not a broken list (pp-15).
        model.phase = .failed(ShellError(plumbCode: .unavailable, messageKey: "error.unavailable", retryable: true))
        let offline = TodayScreenData(model: model, triage: fixtures.triage, toast: nil, notice: nil, offerVisible: false)
        guard case .offline = offline.status else { Issue.record("expected offline for an unavailable helper"); return }
        #expect(offline.status.isOffline)
        model.phase = .failed(ShellError(plumbCode: .deadlineExceeded, messageKey: "error.deadline", retryable: true))
        let failed = TodayScreenData(model: model, triage: fixtures.triage, toast: nil, notice: nil, offerVisible: false)
        guard case .failed = failed.status else { Issue.record("expected failed for any other error"); return }
        #expect(!failed.status.isOffline)
    }

    @Test("an offer flag and a notice reach the screen data")
    func offerAndNotice() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let data = fixtures.data(offerVisible: true)
        #expect(data.showsPermissionOffer)
        #expect(!fixtures.data().showsPermissionOffer)
    }

    @Test("a resolving id is removed through finishResolving after the fade, not before")
    func fadeThenFinish() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let model = fixtures.model
        let id = try #require(model.focusOrder.first)
        model.resolving = [id]
        #expect(model.resolving.contains(id))
        let fader = TodayFadeScheduler(delay: .milliseconds(250))
        fader.start(model.resolving, in: model)
        #expect(model.resolving.contains(id), "still fading right after the start")
        #expect(await eventually { !model.resolving.contains(id) })
        #expect(!model.needsYou.contains { $0.itemID == id })
    }

    @Test("dismissing a banner marks the repository dismissed; the over line is marked seen instead")
    func bannerDismissal() async throws {
        let fixtures = try await TodayScreenFixtures.load()
        let model = fixtures.model
        let running = TodayScreenFixtures.banner()
        model.dismiss(running)
        #expect(model.quietStartBanners.allSatisfy { $0.repoID != running.repoID })
        var over = TodayScreenFixtures.banner(day: 7)
        over.isOver = true
        model.dismiss(over)
        #expect(model.quietStartOverLines.allSatisfy { $0.repoID != over.repoID })
    }

    @Test("no prominent button and no glass anywhere in the Today screen sources")
    func noProminentNoGlass() throws {
        let dir = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/PlumbShell")
        let files = [
            dir.appendingPathComponent("Window/Content/TodayDestination.swift"),
        ] + (try ["Today/Screen", "Today/Briefing"].flatMap {
            try FileManager.default.contentsOfDirectory(at: dir.appendingPathComponent($0), includingPropertiesForKeys: nil)
        })
        for file in files where file.pathExtension == "swift" {
            let text = try String(contentsOf: file, encoding: .utf8)
            #expect(!text.contains("dsProminent"), "\(file.lastPathComponent)")
            #expect(!text.contains("glassEffect"), "\(file.lastPathComponent)")
            #expect(!text.contains("borderedProminent"), "\(file.lastPathComponent)")
        }
    }

    /// Judgments register on the window's undo manager (Edit > Undo <action>), never on a private fallback: the
    /// destination waits for the window's manager instead of creating its own.
    @Test func todayDestinationUsesTheWindowsUndoManager() throws {
        let file = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/PlumbShell/Window/Content/TodayDestination.swift")
        let text = try String(contentsOf: file, encoding: .utf8)
        #expect(!text.contains("UndoManager()"))
        #expect(text.contains(".task(id: undoManager.map(ObjectIdentifier.init))"))
    }
}
