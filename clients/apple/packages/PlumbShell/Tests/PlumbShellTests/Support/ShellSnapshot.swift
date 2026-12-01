import Foundation
import PlumbClient
import PlumbCore
import PlumbDesign
@testable import PlumbShell
import PlumbShellTestSupport
import PlumbSnapshotSupport
import SwiftUI

/// The shared snapshot helper of PlumbShell's view tests (M7a2): PlumbKit's `assertDSSnapshot` (4 modes, en_US_POSIX,
/// UTC, perceptual 0.98, record only with SNAPSHOT_TESTING_RECORD=missing; decisions/m6b-01-snapshot-policy.md) with
/// the fixed clock, plus Today view data built from the committed fixtures-demo answers through FixtureShellBackend.
/// Never copy PlumbSnapshotSupport's helper: wrap it here.
enum ShellSnapshot {
    /// fixtures-demo's `as_of` (2026-10-23T09:00:00Z): relative ages and "Today · Fri 23 Oct" read from it.
    static let now = DSSnapshotEnvironment.now
    static let clock = FixedClock(now)
    static let locale = DSSnapshotEnvironment.locale
    static let timeZone = DSSnapshotEnvironment.timeZone

    /// Snapshots `view` in the four appearance modes; references land in `__Snapshots__` next to the calling test.
    @MainActor
    static func assert(
        _ view: some View,
        named name: String,
        size: CGSize,
        modes: [DSSnapshotMode] = DSSnapshotMode.allCases,
        fileID: StaticString = #fileID,
        filePath: StaticString = #filePath,
        testName: String = #function,
        line: UInt = #line,
        column: UInt = #column
    ) {
        assertDSSnapshot(
            of: view, named: name, size: size, modes: modes,
            fileID: fileID, filePath: filePath, testName: testName, line: line, column: column
        )
    }
}

/// Today view data of one demo repository, built from the committed `today.get` and `today.list` answers.
struct TodayFixtureViewData {
    static let telltale = "r_9776797959db"

    var summary: TodaySummary
    var items: [TodayItem]
    var context: TodayViewDataBuilder.Context

    /// NEEDS YOU of `repoID` (default telltale, the richest export: every item kind) as the fixtures recorded it.
    static func load(repoID: String = telltale, hypothesesVisible: Bool? = nil) async throws -> TodayFixtureViewData {
        let backend = try FixtureShellBackend(fixtures: DemoFixtures.locate(), scripts: [:])
        let summary = try await backend.todayGet(TodayGetParams(repoID: repoID))
        let page = try await backend.todayList(TodayListParams(repoID: repoID, section: .needsYou, limit: TodayModel.pageLimit))
        let visible = hypothesesVisible ?? summary.ai.available
        return TodayFixtureViewData(summary: summary, items: page.items, context: TodayViewDataBuilder.Context(hypothesesVisible: visible))
    }

    var rows: [TodayRow] { TodayRow.build(from: items) }
    var rowData: [TodayRowData] { TodayViewDataBuilder.rows(rows, context: context) }

    func item(kind: TodayItemKind) -> TodayItem? {
        items.first { $0.kind == kind }
    }

    /// The card of an item at `layer`, with the daemon's actions and no findings.get answer.
    func card(_ item: TodayItem, layer: TriageLayer = .card, showsKeycaps: Bool = false) -> TodayCardData {
        TodayViewDataBuilder.card(item, layer: layer, actions: item.quickActions, detail: nil, showsKeycaps: showsKeycaps, context: context)
    }
}
