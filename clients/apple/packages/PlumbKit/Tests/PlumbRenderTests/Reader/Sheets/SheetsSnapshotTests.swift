import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// Both sheets' content in the four modes: with and without the working-tree warning, and the inline error.
@MainActor
@Suite("Reader sheets snapshots")
struct SheetsSnapshotTests {
    private static let verifySize = CGSize(width: 560, height: 470)
    private static let refuteSize = CGSize(width: 560, height: 470)

    private func backdrop(_ content: some View) -> some View {
        content
            .background(Color.ds.bgReader)
    }

    @Test func verifyWithoutAWarning() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session, draft: SheetFixtures.draft(withWarning: false))
        assertDSSnapshot(
            of: backdrop(VerifySheetContent(model: model, onClose: { _ in })), named: "verify-clean",
            size: CGSize(width: 560, height: 380)
        )
    }

    @Test func verifyWithTheWorkingTreeWarning() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session, draft: SheetFixtures.draft(withWarning: true))
        assertDSSnapshot(
            of: backdrop(VerifySheetContent(model: model, onClose: { _ in })), named: "verify-warning", size: Self.verifySize
        )
    }

    @Test func verifyWithAnInlineError() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session, draft: SheetFixtures.draft(withWarning: true))
        await harness.backend.failNext("documents.verify", rpcError(.unavailable, key: "error.unavailable", retryable: true))
        #expect(await model.confirm() == false)
        assertDSSnapshot(
            of: backdrop(VerifySheetContent(model: model, onClose: { _ in })), named: "verify-error",
            size: CGSize(width: 560, height: 540)
        )
    }

    @Test func refuteEmptyReason() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let model = RefuteSheetModel(session: harness.session, claimID: DemoDocs.unverifiedClaim)
        await model.load()
        assertDSSnapshot(
            of: backdrop(RefuteSheetContent(model: model, onClose: { _ in })), named: "refute-empty", size: Self.refuteSize
        )
    }

    @Test func refuteFilledWithAnError() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let model = RefuteSheetModel(session: harness.session, claimID: DemoDocs.unverifiedClaim)
        await model.load()
        model.draft?.reason = "The loop runs at 20 Hz, not 50."
        model.draft?.correctStatement = "kRateHz: 20 Hz"
        await harness.backend.failNext("refutations.record", rpcError(.conflict, key: "error.refutation.exists"))
        #expect(await model.confirm() == false)
        assertDSSnapshot(
            of: backdrop(RefuteSheetContent(model: model, onClose: { _ in })), named: "refute-error",
            size: CGSize(width: 560, height: 560)
        )
    }
}
