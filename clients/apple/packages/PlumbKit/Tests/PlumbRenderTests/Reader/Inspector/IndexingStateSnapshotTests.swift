import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// b2-16: the "Still indexing" state of the inspector tabs and the reader page, in the four appearance modes. The
/// references are copied to design/Renders/indexing-states/ for review.
@MainActor
@Suite("Indexing state snapshots")
struct IndexingStateSnapshotTests {
    private static let width: CGFloat = 320
    private static let repo = "01890a5d-ac96-774b-bcce-b302099a8057"

    /// No live index: the stream ends at once, so the view keeps the progress it was given.
    private struct StillBackend: ReaderBackend {
        func documentsGet(_: DocumentsGetParams) async throws -> DocumentDetail { throw CancellationError() }
        func documentsRender(_: DocumentsRenderParams) async throws -> RenderPage { throw CancellationError() }
        func documentsSource(_: DocumentsSourceParams) async throws -> SourcePage { throw CancellationError() }
        func documentsOverlays(_: DocumentsOverlaysParams) async throws -> DocumentOverlays { throw CancellationError() }
        func documentsSectionDiff(_: DocumentsSectionDiffParams) async throws -> SectionDiff { throw CancellationError() }
        func documentsConnections(_: DocumentsConnectionsParams) async throws -> ConnectionsResult { throw CancellationError() }
        func documentsHistory(_: DocumentsHistoryParams) async throws -> HistoryResult { throw CancellationError() }
        func documentsVerification(_: DocumentsVerificationParams) async throws -> VerificationInfo { throw CancellationError() }
        func documentsVerify(_: DocumentsVerifyParams) async throws -> VerifyResult { throw CancellationError() }
        func documentsImplementation(_: DocumentsImplementationParams) async throws -> ImplementationResult { throw CancellationError() }
        func claimsGet(_: ClaimsGetParams) async throws -> ClaimDetail { throw CancellationError() }
        func codePeek(_: CodePeekParams) async throws -> CodePeek { throw CancellationError() }
        func refutationsRecord(_: RefutationsRecordParams) async throws -> JudgmentResult { throw CancellationError() }
        func findingsList(_: FindingsListParams) async throws -> FindingsListResult { throw CancellationError() }
        func findingsGet(_: FindingsGetParams) async throws -> FindingDetail { throw CancellationError() }
        func findingsSetState(_: FindingsSetStateParams) async throws -> JudgmentResult { throw CancellationError() }
        func judgmentsUndo(_: JudgmentsUndoParams) async throws -> JudgmentResult { throw CancellationError() }
        func subscribeDocumentsDetail(_: DocumentDetailTopicParams, cursor _: String?) async -> PlumbSubscription {
            PlumbSubscription { $0.finish() }
        }
    }

    private func snapshot(_ view: some View, named name: String, size: CGSize, testName: String = #function, line: UInt = #line) async {
        for mode in DSSnapshotMode.allCases {
            assertDSSnapshot(of: view, named: name, size: size, modes: [mode], testName: testName, line: line)
            await Task.yield()
        }
    }

    private func pane(@ViewBuilder _ content: () -> some View) -> some View {
        content()
            .padding(DS.Space.m)
            .frame(width: Self.width, alignment: .topLeading)
            .frame(maxHeight: .infinity, alignment: .topLeading)
            .background(Color.ds.bgContent)
    }

    private func state(_ progress: IndexProgress, _ appears: String, style: ReaderIndexingView.Style = .inspector) -> ReaderIndexingView {
        ReaderIndexingView(progress: progress, appears: appears, style: style, backend: StillBackend(), refresh: {})
    }

    @Test func inspectorTabsWhileIndexing() async {
        let counted = IndexProgress(repoID: Self.repo, phase: .parse, done: 412, total: 2300)
        let uncounted = IndexProgress(repoID: Self.repo, phase: .derive, done: 0, total: 0)
        await snapshot(
            pane {
                VStack(alignment: .leading, spacing: DS.Space.xl) {
                    state(counted, ReaderIndexingText.links)
                    Divider()
                    state(uncounted, ReaderIndexingText.findings)
                }
            },
            named: "inspector-indexing", size: CGSize(width: Self.width, height: 240)
        )
    }

    @Test func readerPageWhileIndexing() async {
        let counted = IndexProgress(repoID: Self.repo, phase: .parse, done: 1840, total: 2300)
        await snapshot(
            state(counted, ReaderIndexingText.document, style: .page)
                .padding(DS.Space.xl)
                .frame(width: 620, alignment: .topLeading)
                .frame(maxHeight: .infinity, alignment: .topLeading)
                .background(Color.ds.bgContent),
            named: "page-indexing", size: CGSize(width: 620, height: 180)
        )
    }
}
