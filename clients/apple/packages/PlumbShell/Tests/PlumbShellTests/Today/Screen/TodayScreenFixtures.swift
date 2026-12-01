import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport

/// The Today screen's data from the committed demo exports: the real `TodayModel` and `TriageController` over the
/// fixture backend (telltale has every item kind, 13 in NEEDS YOU), then the states of the design as edits of it.
@MainActor
struct TodayScreenFixtures {
    let model: TodayModel
    let triage: TriageController

    static func load(repoID: String? = TodayFixtureViewData.telltale) async throws -> TodayScreenFixtures {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), scripts: [:])
        let defaults = UserDefaults(suiteName: "plumb.test.\(UUID().uuidString)") ?? .standard
        let model = TodayModel(repoID: repoID, backend: backend, clock: ShellSnapshot.clock, defaults: defaults)
        model.start()
        let ready = await eventually { model.phase == .ready }
        guard ready else { throw FixtureLoadFailure() }
        model.stop()
        let triage = TriageController(model: model, backend: backend, clock: ShellSnapshot.clock)
        return TodayScreenFixtures(model: model, triage: triage)
    }

    struct FixtureLoadFailure: Error {}

    /// The screen as the live host builds it, with the first card focused and keycaps shown.
    func data(
        toast: UndoToast? = nil,
        notice: LocalizedStringResource? = nil,
        offerVisible: Bool = false
    ) -> TodayScreenData {
        triage.focus(model.focusOrder.first)
        var data = TodayScreenData(
            model: model, triage: triage, toast: toast, notice: notice, offerVisible: offerVisible,
            locale: ShellSnapshot.locale, timeZone: ShellSnapshot.timeZone
        )
        if case .card(var card, let extras) = data.detail {
            card.showsKeycaps = true
            data.detail = .card(card, extras)
        }
        return data
    }

    /// NEEDS YOU empty: no rows, the overview modules on the right, "3 → 0" at zero.
    func empty() -> TodayScreenData {
        var data = data()
        data.entries = []
        data.focusedID = nil
        data.detail = .overview(Self.overview)
        data.header.progressRemaining = 0
        data.later.count = 12
        return data
    }

    static let overview = OverviewData(
        sourcesOfTruth: [
            .init(area: "Architecture", document: DocumentData(docUID: "d1", path: "ENGINE_ARCHITECTURE.md", title: nil, authority: .sourceOfTruth), health: .ok, detail: ""),
            .init(area: "CAN protocol", document: DocumentData(docUID: "d2", path: "CAN_PROTOCOL.md", title: nil, authority: .current), health: .drifting, detail: ""),
            .init(area: "Setup", document: nil, health: .competing, detail: "3 competing guides"),
            .init(area: "Agent files", document: DocumentData(docUID: "d3", path: "AGENTS.md", title: nil, authority: .current), health: .conflict, detail: "AGENTS.md and CLAUDE.md"),
        ],
        knowledgeChanges: [
            .init(at: Date(timeIntervalSince1970: 1_761_120_000), document: DocumentData(docUID: "d1", path: "ENGINE_ARCHITECTURE.md", title: nil, authority: nil), line: EvidenceLineData(basis: .observed, text: "polling to events")),
            .init(at: Date(timeIntervalSince1970: 1_761_033_600), document: DocumentData(docUID: "d4", path: "SMARTCRAFT.md", title: nil, authority: nil), line: EvidenceLineData(basis: .attested, text: "created by Codex")),
            .init(at: Date(timeIntervalSince1970: 1_760_947_200), document: DocumentData(docUID: "d5", path: "ADR-004-sqlite.md", title: nil, authority: nil), line: EvidenceLineData(basis: .attested, text: "decision recorded")),
        ],
        systems: [
            .init(name: "Engine", coverage: 0.82, freshness: .fresh),
            .init(name: "CAN bus", coverage: 0.64, freshness: .drifting),
            .init(name: "Dashboard", coverage: 0.31, freshness: .stale),
        ]
    )

    static func banner(day: Int = 2, held: Int = 184) -> QuietStartBannerData {
        QuietStartBannerData(
            repoID: TodayFixtureViewData.telltale, repoName: "telltale", day: day, days: 7, heldCount: held, isOver: false,
            text: ShellText.today("today.quiet_start.banner \(held) \(day) \(7)")
        )
    }
}
