import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// The sheets keep their buttons in view: a header, a scrolling content area and a fixed footer, the whole sheet capped
/// to its parent window (lead-72).
@MainActor
@Suite("Reader sheet layout")
struct SheetLayoutTests {
    /// Hosts `view` the way a sheet is sized (to its fitting size) and returns where its parts landed.
    private func layout(of view: some View, maxHeight: CGFloat) async -> SheetLayoutReport {
        let box = ReportBox()
        let root = AnyView(
            view
                .readerSheetMaxHeight(maxHeight)
                .environment(\.sheetLayoutProbe) { box.report = $0 }
                .environment(\.dsOverrides, DSSnapshotMode.light.overrides)
        )
        let hosting = NSHostingView(rootView: root)
        let size = hosting.fittingSize
        let window = NSWindow(contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size), styleMask: [.borderless], backing: .buffered, defer: false)
        window.isReleasedWhenClosed = false
        window.contentView = hosting
        window.orderBack(nil)
        defer { window.close() }
        hosting.frame = CGRect(origin: .zero, size: size)
        hosting.layoutSubtreeIfNeeded()
        _ = await waitUntil("the sheet reports its layout") { box.report.footer != .zero && box.report.sheet != .zero }
        #expect(abs(hosting.bounds.height - box.report.sheet.height) < 1, "hosting \(hosting.bounds.height) sheet \(box.report.sheet.height)")
        return box.report
    }

    private final class ReportBox {
        var report = SheetLayoutReport()
    }

    private func assertFooterInside(_ report: SheetLayoutReport) {
        let sheet = report.sheet.insetBy(dx: -0.5, dy: -0.5)
        #expect(sheet.contains(report.footer), "the footer \(report.footer) is outside the sheet \(report.sheet)")
        #expect(report.footer.minY >= report.content.maxY - 0.5, "the footer \(report.footer) overlaps the list \(report.content)")
    }

    @Test func sixtyDependenciesScrollAndTheFooterStaysInsideTheSheet() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session, draft: SheetFixtures.draft(dependencyCount: 60))
        let report = await layout(of: VerifySheetContent(model: model, onClose: { _ in }), maxHeight: 500)
        #expect(report.sheet.height <= 500, "the sheet is \(report.sheet.height) pt, the cap is 500")
        #expect(report.sheet.height > 440, "sixty rows fill the capped sheet: \(report.sheet.height)")
        #expect(report.content.height < 400, "the list is the part that scrolls: \(report.content.height)")
        assertFooterInside(report)
    }

    @Test func aSmallSheetFitsItsContentAndKeepsItsFooter() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let model = VerifySheetModel(session: harness.session, draft: SheetFixtures.draft(withWarning: false))
        let report = await layout(of: VerifySheetContent(model: model, onClose: { _ in }), maxHeight: 900)
        #expect(report.sheet.height < 600, "a short list does not stretch to the cap: \(report.sheet.height)")
        assertFooterInside(report)
    }

    @Test func theRefuteSheetKeepsItsFooterInsideACappedSheet() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let model = RefuteSheetModel(session: harness.session, claimID: DemoDocs.unverifiedClaim)
        await model.load()
        let report = await layout(of: RefuteSheetContent(model: model, onClose: { _ in }), maxHeight: 360)
        #expect(report.sheet.height <= 360, "the sheet is \(report.sheet.height) pt, the cap is 360")
        assertFooterInside(report)
    }
}
