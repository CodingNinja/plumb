import Foundation
import PlumbClient
import PlumbCore
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// Today view data built from the committed fixtures-demo answers (responses/shell/today.get, today.list).
@Suite("Today view data on fixtures")
struct TodayViewDataTests {
    @Test("rows: one per NEEDS YOU item in queue order, with the item's own lines and DS values")
    func rows() async throws {
        let data = try await TodayFixtureViewData.load()
        let rows = data.rowData
        #expect(rows.count == 13)
        #expect(rows.map(\.id) == data.items.map(\.itemID))
        #expect(rows.allSatisfy { $0.repoName == "telltale" && $0.strongestEvidence != nil })
        #expect(rows.allSatisfy { $0.role == .ungrouped }, "no receipt in the export names its items")
        let kinds = Set(rows.map(\.kind))
        #expect(kinds == Set(TodayItemKindPresentation.allCases).subtracting([.other]), "telltale's queue has every kind")

        let critical = try #require(rows.first { $0.severity == .critical })
        #expect(critical.kind == .finding)
        #expect(critical.label == "Checked")
        #expect(rows.first { $0.kind == .confirmFromPhone }?.document?.authority == .historical)
        #expect(rows.contains { $0.document?.authority == .superseded })
        let receipt = try #require(rows.first)
        #expect(receipt.kind == .sessionReceipt)
        #expect(receipt.title == "Claude Code is working on feature/can-decoder")
        #expect(receipt.subject == "docs/can/bring-up-notes.md")
        #expect(receipt.strongestEvidence == EvidenceLineData(basis: .observed, text: "live session: 3 docs touched, started 08:18"))
    }

    @Test("Thinking shows only while hypotheses are visible; resolving rows are marked")
    func thinkingAndResolving() async throws {
        let data = try await TodayFixtureViewData.load()
        let pending = try #require(data.item(kind: .flaggedFromPhone))
        #expect(pending.aiPending)
        let visible = TodayViewDataBuilder.row(pending, context: .init(hypothesesVisible: true, resolving: [pending.itemID]))
        #expect(visible.isThinking)
        #expect(visible.isResolving)
        let hidden = TodayViewDataBuilder.row(pending, context: .init(hypothesesVisible: false))
        #expect(!hidden.isThinking)
        #expect(!hidden.isResolving)
    }

    @Test("cards: layer 1 suggestion and phone request, layer 2 evidence and AI line, the daemon's actions with keycaps")
    func cards() async throws {
        let data = try await TodayFixtureViewData.load()
        let phone = try data.card(#require(data.item(kind: .flaggedFromPhone)), layer: .why, showsKeycaps: true)
        #expect(phone.layer == .why)
        #expect(phone.suggestion == EvidenceLineData(basis: .inferred, text: "Use can-gateway.md#sampling-rate"))
        #expect(phone.phone == PhoneRequestData(device: "Theo's iPhone", text: "Flagged from iPhone: telemetry-pipeline.md links to a section that doesn't exist: can-gateway.md#sampling-rates"))
        #expect(phone.evidence.count == 2)
        #expect(phone.actions.map(\.kind) == [.confirm, .verifiedCorrect, .intentional, .dismiss, .historical, .fixPrompt])
        #expect(phone.actions.map(\.keycap) == ["C", "V", "E", "X", "H", "P"])
        #expect(phone.showsKeycaps)
        #expect(phone.detail == nil && phone.findingState == nil)

        let newDoc = try #require(data.item(kind: .newDocument))
        let shown = data.card(newDoc)
        #expect(shown.hypothesis?.model == "apple-foundation-on-device")
        #expect(shown.actions.map(\.kind) == [.keep, .markWorkingNotes, .markSupersededBy, .archiveCandidate])
        #expect(shown.actions.allSatisfy { $0.keycap == nil })
        let aiOff = TodayViewDataBuilder.card(
            newDoc,
            layer: .card,
            actions: newDoc.quickActions,
            detail: nil,
            showsKeycaps: false,
            context: .init(hypothesesVisible: false)
        )
        #expect(aiOff.hypothesis == nil, "no AI line when AI is off or hidden")

        let unknown = TodayViewDataBuilder.actions([.confirm, TodayAction(rawValue: "from_a_newer_daemon"), .snooze])
        #expect(unknown.map(\.kind) == [.confirm, .snooze], "an action this client cannot carry out is not offered")
    }

    @Test("a card with findings.get's answer shows its description, state, evidence and peeks")
    func cardWithDetail() async throws {
        let data = try await TodayFixtureViewData.load()
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), scripts: [:])
        let item = try #require(data.items.first { item in
            guard let id = item.findingID else { return false }
            return backend.calls.contains { $0.method == "findings.get" && $0.file.contains(id) }
        })
        let detail = try await backend.findingsGet(FindingsGetParams(findingID: #require(item.findingID)))
        let card = TodayViewDataBuilder.card(item, layer: .peek, actions: item.quickActions, detail: detail, showsKeycaps: false, context: data.context)
        #expect(card.detail == detail.description)
        #expect(card.findingState == FindingCardState(detail.finding.state))
        #expect(card.evidence == detail.evidence.map(TodayViewDataBuilder.evidence))
        #expect(card.peeks.count == (detail.peeks.isEmpty ? item.peeks.count : detail.peeks.count))
    }

    @Test("peeks keep the file's line numbers; an inverted highlight is dropped")
    func peeks() {
        let excerpt = PeekExcerpt(label: "CLAUDE.md", path: "CLAUDE.md", startLine: 12, lines: ["a", "b", "c"], highlight: LineRange(start: 13, end: 14))
        #expect(TodayViewDataBuilder.peek(excerpt) == PeekData(
            label: "CLAUDE.md",
            path: "CLAUDE.md",
            startLine: 12,
            lines: ["a", "b", "c"],
            highlight: 13 ... 14
        ))
        var inverted = excerpt
        inverted.highlight = LineRange(start: 14, end: 13)
        #expect(TodayViewDataBuilder.peek(inverted).highlight == nil)
    }

    @Test("chips carry the daemon's counts in catalogue order and the selection")
    func chips() async throws {
        let data = try await TodayFixtureViewData.load()
        let chips = TodayViewDataBuilder.chips(data.summary.chips, selected: [.findings])
        #expect(chips.map(\.kind) == [.sessions, .findings, .newDocs, .proposals, .conflicts])
        #expect(chips.map(\.count) == [2, 2, 1, 1, 2])
        #expect(chips.filter(\.isSelected).map(\.kind) == [.findings])
        #expect(TodayViewDataBuilder.chips(nil, selected: []).isEmpty)
    }
}

/// The same view data read from TodayModel and TriageController state over the fixture backend.
@MainActor
@Suite("Today view data from the models")
struct TodayViewDataModelTests {
    private func makeModel(repoID: String) throws -> TodayModel {
        let backend = try FixtureShellBackend(
            fixtures: DemoFixtures.locate(), clock: ManualClock(), eventInterval: .seconds(2),
            scripts: [Topic.today.rawValue: "today/triage.jsonl"]
        )
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        return TodayModel(repoID: repoID, backend: backend, clock: ShellSnapshot.clock, defaults: defaults)
    }

    @Test("telltale: rows, header and cards match the pure builders")
    func telltale() async throws {
        let model = try makeModel(repoID: TodayFixtureViewData.telltale)
        model.start()
        defer { model.stop() }
        #expect(await eventually(30) { model.phase == .ready })
        let fixture = try await TodayFixtureViewData.load()
        #expect(model.rowData == fixture.rowData)
        let header = model.headlineData(locale: ShellSnapshot.locale, timeZone: ShellSnapshot.timeZone)
        #expect(header.progressRemaining == 13)
        #expect(header.progressStart == 13)
        #expect(header.chips.map(\.count) == [2, 2, 1, 1, 2])
        #expect(header.aiFootnote == nil)
        #expect(header.headline == model.headline)
        #expect(header.sinceAway == nil)
        #expect(model.quietStartBannerData.isEmpty)
        #expect(model.overviewData == nil)

        let controller = TriageController(model: model, backend: model.backend, clock: ShellSnapshot.clock, pasteboard: TriagePasteboard { _ in })
        let row = try #require(model.rows.first { $0.item.kind == .finding })
        controller.focus(row.id)
        let card = controller.cardData(for: row)
        #expect(card.id == row.id)
        #expect(card.layer == .card)
        #expect(card.actions.map(\.kind).map(\.wire) == controller.actions(for: row.item))
        #expect(card.showsKeycaps == controller.showsKeycaps(for: row.id))
    }

    @Test("empty-notes: the quiet-start banner (day 1 of 7, none held) and the overview modules")
    func emptyRepo() async throws {
        let model = try makeModel(repoID: "r_fdde05ab68e7")
        model.start()
        defer { model.stop() }
        #expect(await eventually(30) { model.phase == .ready })
        let banners = model.quietStartBannerData
        #expect(banners.map(\.repoName) == ["empty-notes"])
        #expect(banners.first?.day == 1)
        #expect(banners.first?.days == 7)
        #expect(banners.first?.heldCount == 0)
        #expect(banners.first?.isOver == false)
        #expect(model.rowData.isEmpty)
        #expect(model.overviewData == OverviewData(sourcesOfTruth: [], knowledgeChanges: [], systems: []))
    }
}
