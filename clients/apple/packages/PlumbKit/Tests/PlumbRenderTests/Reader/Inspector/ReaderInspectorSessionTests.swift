import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// The session-bound inspector over fixtures-demo: each tab asks only for its own data, when it is shown.
@MainActor
@Suite("ReaderInspector session")
struct ReaderInspectorSessionTests {
    private func host(_ session: ReaderSession, tab: InspectorTab, actions: ReaderInspectorActions = ReaderInspectorActions()) -> NSWindow {
        let view = ReaderInspector(session: session, tab: .constant(tab), actions: actions)
            .environment(\.dsOverrides, DSSnapshotMode.light.overrides)
            .frame(width: 320, height: 600)
        let window = NSWindow(contentRect: CGRect(x: -10000, y: -10000, width: 320, height: 600), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.contentView = NSHostingView(rootView: view)
        window.orderBack(nil)
        return window
    }

    @Test func theAboutTabReadsNothingBeyondTheDocumentDetail() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let window = host(harness.session, tab: .about)
        defer { window.close() }
        try await Task.sleep(for: .milliseconds(200))
        for method in ["documents.connections", "documents.history", "findings.list", "documents.verification"] {
            #expect(await harness.backend.callCount(method) == 0, "\(method)")
        }
    }

    @Test func eachTabLoadsItsOwnPagedDataWhenShown() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let panels = try #require(harness.session.panels)

        let links = host(harness.session, tab: .links)
        defer { links.close() }
        #expect(await waitUntil("connections") { panels.connections().hasLoaded })
        #expect(await harness.backend.callCount("documents.history") == 0)

        let history = host(harness.session, tab: .history)
        defer { history.close() }
        #expect(await waitUntil("history") { panels.history.hasLoaded })

        let findings = host(harness.session, tab: .findings)
        defer { findings.close() }
        #expect(await waitUntil("findings asked") { await harness.backend.callCount("findings.list") >= 1 })

        let lock = host(harness.session, tab: .lock)
        defer { lock.close() }
        #expect(await waitUntil("lock") { panels.verification != nil || panels.verificationError != nil })
    }

    @Test func connectionsOfTheDemoDocumentGroupWithoutLosingAny() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let panels = try #require(harness.session.panels)
        await panels.connections().load()
        let items = panels.connections().items
        let groups = InspectorConnectionGroups(items)
        #expect(groups.directions.reduce(0) { $0 + $1.count } == items.count)
        #expect(groups.directions.flatMap(\.kinds).allSatisfy { !$0.entries.isEmpty })
    }

    @Test func historyAndTheLockfileOfTheDemoDocumentBecomeRows() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let panels = try #require(harness.session.panels)
        await panels.history.load()
        let current = harness.session.detail?.clocks.age.changedCommit
        let rows = panels.history.items.map { InspectorHistoryRow($0, currentCommit: current, format: InspectorFixtures.format) }
        #expect(rows.count == panels.history.items.count)
        #expect(rows.filter(\.isCurrent).count <= 1)
        let info = try #require(await panels.loadVerification())
        if let lock = InspectorLockModel(info, format: InspectorFixtures.format) {
            #expect(lock.entries.count == info.lockfile?.entries.count)
        }
    }

    @Test func theFindingsOfTheRatesDocumentDrawAsCards() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let panels = try #require(harness.session.panels)
        let recorded = try CoreFixtures.decode(FindingDetail.self, "responses/shell/findings.get/\(DemoDocs.ratesFinding).json")
        await harness.backend.on("findings.list", FindingsListParams.self) { _ in
            FindingsListResult(
                findings: [recorded.finding],
                counts: FindingCounts(
                    confirmed: 1, suspected: 0, historical: 0, intentionalException: 0, dismissed: 0, verifiedCorrect: 0, resolved: 0, suppressed: 0
                ),
                nextCursor: nil, meta: recorded.meta
            )
        }
        let window = host(harness.session, tab: .findings)
        defer { window.close() }
        #expect(await waitUntil("findings") { panels.findings.hasLoaded })
        let rows = panels.findings.items
        #expect(rows.contains { $0.findingID == DemoDocs.ratesFinding })
        let models = rows.map { FindingCardModel(row: $0, detail: recorded) }
        #expect(models.allSatisfy { $0.isRenderable })
        #expect(models.first?.description == recorded.description)
    }

    @Test func aSecondDocumentGetsFreshPanelsAndTheTabReloads() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let first = try #require(harness.session.panels)
        await first.history.load()
        await harness.open(DemoDocs.readerElements)
        let second = try #require(harness.session.panels)
        #expect(first !== second)
        #expect(!second.history.hasLoaded)
    }
}
