import Foundation
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

@Suite("Catalog")
@MainActor
struct CatalogTests {
    @Test func previewValuesAreInternallyConsistent() {
        #expect(DSPreviewValues.documentRows.count == 3)
        #expect(DSPreviewValues.finding(hypothesis: DSPreviewValues.hypothesis).isRenderable)
        #expect(DSPreviewValues.drifting.agreesWithReportedScore && DSPreviewValues.fresh.agreesWithReportedScore)
    }

    @Test func catalogHostsInAWindowSizedView() {
        let hosting = NSHostingView(rootView: DSCatalogView())
        hosting.frame = CGRect(x: 0, y: 0, width: 900, height: 700)
        hosting.layoutSubtreeIfNeeded()
        #expect(hosting.fittingSize.width > 0)
    }

    /// Smoke: every section of the catalog lays out together and draws (light).
    @Test func catalogSmoke() {
        let view = DSCatalogContent().frame(width: 1000, alignment: .topLeading).background(Color.ds.bgContent)
        assertDSSnapshot(of: view, named: "catalog", size: CGSize(width: 1000, height: 5200), modes: [.light])
    }
}
