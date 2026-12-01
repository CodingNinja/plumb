import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Each tab, with fixtures, in the four appearance modes; empty and loading variants too.
@MainActor
@Suite("Inspector snapshots")
struct InspectorSnapshotTests {
    private static let width: CGFloat = 320
    private let format = InspectorFixtures.format

    private func pane(@ViewBuilder _ content: () -> some View) -> some View {
        content()
            .padding(DS.Space.m)
            .frame(width: Self.width, alignment: .topLeading)
            .frame(maxHeight: .infinity, alignment: .topLeading)
            .background(Color.ds.bgContent)
    }

    /// One mode at a time with a yield between, so a long suite does not hold the main actor for the whole run
    /// (other suites' waits share it).
    private func snapshot(_ view: some View, named name: String, size: CGSize, testName: String = #function, line: UInt = #line) async {
        for mode in DSSnapshotMode.allCases {
            assertDSSnapshot(of: view, named: name, size: size, modes: [mode], testName: testName, line: line)
            await Task.yield()
        }
    }

    @Test func aboutWithEverySection() async {
        let model = InspectorAboutModel(detail: InspectorFixtures.richDetail, overlays: InspectorFixtures.overlays, format: format)
        await snapshot(
            pane { InspectorAboutView(model: model, actions: InspectorAboutActions(openDocument: { _ in }, showImplementation: {}), animatesRing: false) },
            named: "about-full", size: CGSize(width: Self.width, height: 880)
        )
    }

    @Test func aboutOfABareDocument() async {
        let model = InspectorAboutModel(detail: InspectorFixtures.bareDetail, overlays: [], format: format)
        await snapshot(
            pane { InspectorAboutView(model: model, animatesRing: false) },
            named: "about-bare", size: CGSize(width: Self.width, height: 260)
        )
    }

    @Test func linksOutline() async {
        await snapshot(
            pane { InspectorLinksView(state: .loaded(InspectorFixtures.connections), openDocument: { _ in }, loadMore: {}, retry: {}) },
            named: "links-full", size: CGSize(width: Self.width, height: 580)
        )
    }

    @Test func linksEmptyLoadingAndFailed() async {
        let failed = InspectorListState<Connection>(phase: .failed(ReaderError(kind: .connectionLost, retryable: true)))
        await snapshot(
            pane {
                VStack(alignment: .leading, spacing: DS.Space.l) {
                    InspectorLinksView(state: .loaded([]), loadMore: {}, retry: {})
                    InspectorLinksView(state: .loading, loadMore: {}, retry: {})
                    InspectorLinksView(state: failed, loadMore: {}, retry: {})
                }
            },
            named: "links-states", size: CGSize(width: Self.width, height: 460)
        )
    }

    @Test func historyList() async {
        await snapshot(
            pane { InspectorHistoryView(state: .loaded(InspectorFixtures.commits(), hasMore: true), viewAtCommit: { _ in }, loadMore: {}, retry: {}) },
            named: "history-full", size: CGSize(width: Self.width, height: 320)
        )
    }

    @Test func historyEmptyAndLoading() async {
        await snapshot(
            pane {
                VStack(alignment: .leading, spacing: DS.Space.l) {
                    InspectorHistoryView(state: .loaded([]), loadMore: {}, retry: {})
                    InspectorHistoryView(state: .loading, loadMore: {}, retry: {})
                }
            },
            named: "history-states", size: CGSize(width: Self.width, height: 340)
        )
    }

    @Test func findingsWithDismissedShown() async {
        await snapshot(
            pane {
                InspectorFindingsView(
                    state: .loaded(InspectorFixtures.findings), selectedID: "f1", available: [.stillTrue, .wrongNow, .describesPast],
                    actions: InspectorFindingActions(open: { _ in }, copyFixPrompt: { _ in }, judge: { _, _ in }), now: InspectorFixtures.now,
                    loadMore: {}, retry: {}
                )
            },
            named: "findings-full", size: CGSize(width: Self.width, height: 420)
        )
    }

    @Test func findingsEmptyAndLoading() async {
        await snapshot(
            pane {
                VStack(alignment: .leading, spacing: DS.Space.l) {
                    InspectorFindingsView(state: .loaded([]), now: InspectorFixtures.now, loadMore: {}, retry: {})
                    InspectorFindingsView(state: .loading, now: InspectorFixtures.now, loadMore: {}, retry: {})
                }
            },
            named: "findings-states", size: CGSize(width: Self.width, height: 340)
        )
    }

    @Test func lockWithADivergedEntry() async throws {
        let model = try #require(InspectorLockModel(InspectorFixtures.lockInfo, format: format))
        await snapshot(
            pane { InspectorLockView(phase: .locked(model), verify: {}, retry: {}) },
            named: "lock-full", size: CGSize(width: Self.width, height: 350)
        )
    }

    @Test func lockEmptyAndLoading() async {
        await snapshot(
            pane {
                VStack(alignment: .leading, spacing: DS.Space.l) {
                    InspectorLockView(phase: .none, verify: {}, retry: {})
                    InspectorLockView(phase: .loading, retry: {})
                }
            },
            named: "lock-states", size: CGSize(width: Self.width, height: 380)
        )
    }
}
