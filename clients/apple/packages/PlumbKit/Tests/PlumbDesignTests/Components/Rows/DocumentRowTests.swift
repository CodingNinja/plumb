import Foundation
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

private let now = Date(timeIntervalSince1970: 1_792_746_000)

private func model(
    title: String = "CAN Architecture",
    authority: DSAuthority = .sourceOfTruth,
    freshness: DSFreshnessBand = .drifting,
    findings: Int = 2,
    severity: DSSeverity? = .high,
    uncommitted: Bool = false,
    unread: Bool = false,
    branch: String? = nil
) -> DocumentRowModel {
    DocumentRowModel(
        title: title, path: "docs/architecture/can.md", intentTitle: "Architecture", family: .reference, symbol: .architecture,
        authority: authority, freshness: freshness, findingCount: findings, topSeverity: severity,
        modified: now.addingTimeInterval(-21 * 86400), isUncommitted: uncommitted, isUnread: unread, otherBranch: branch
    )
}

@Suite("DocumentRow: logic")
@MainActor
struct DocumentRowTests {
    @Test func spokenSentenceFollowsTheSpec() {
        #expect(model().spokenLabel(now: now)
            == "CAN Architecture, architecture document, source of truth, may be out of date, 2 findings (fix soon), modified 3 weeks ago, docs/architecture/can.md")
    }

    @Test func spokenSentenceUsesTypedCountsAndLeavesOutWhatDoesNotApply() {
        let one = model(authority: .current, freshness: .unknown, findings: 1, severity: .critical)
        #expect(one.spokenLabel(now: now) == "CAN Architecture, architecture document, 1 finding (fix now), modified 3 weeks ago, docs/architecture/can.md")
        let quiet = model(authority: .current, freshness: .exempt, findings: 0, severity: nil)
        #expect(quiet.spokenLabel(now: now) == "CAN Architecture, architecture document, modified 3 weeks ago, docs/architecture/can.md")
        let flagged = model(authority: .superseded, freshness: .stale, findings: 0, severity: nil, uncommitted: true, unread: true, branch: "feature/x")
        #expect(flagged.spokenLabel(now: now)
            == "CAN Architecture, architecture document, unread, superseded, needs a look, has uncommitted changes, modified 3 weeks ago, on branch feature/x, docs/architecture/can.md")
    }

    @Test func ageBuckets() {
        func age(_ seconds: Double) -> DocumentAge { DocumentAge(from: now.addingTimeInterval(-seconds), to: now) }
        #expect(age(30) == .now)
        #expect(age(5 * 60) == .ago(5, .minute))
        #expect(age(2 * 3600) == .ago(2, .hour))
        #expect(age(3 * 86400) == .ago(3, .day))
        #expect(age(21 * 86400) == .ago(3, .week))
        #expect(age(95 * 86400) == .ago(3, .month))
        #expect(age(800 * 86400) == .ago(2, .year))
        #expect(age(-100) == .now)
        #expect(age(21 * 86400).compact == "3w")
        #expect(age(2 * 3600).spaced == "2 h")
        #expect(age(86400).spoken == "1 day ago")
        #expect(age(7200).spoken == "2 hours ago")
        #expect(age(30).spoken == "just now")
    }

    @Test func heightsAndColumns() {
        #expect(DocumentRow.height(compact: false) == 44)
        #expect(DocumentRow.height(compact: true) == 28)
        #expect([DocumentRow.Column.authority, DocumentRow.Column.finding, DocumentRow.Column.freshness, DocumentRow.Column.age] == [112, 32, 20, 28])
    }

    @Test func supersededIsDetectedFromAuthority() {
        #expect(model(authority: .superseded).isSuperseded)
        #expect(!model(authority: .historical).isSuperseded)
    }
}

@Suite("DocumentRow: snapshots")
@MainActor
struct DocumentRowSnapshotTests {
    private func list(_ rows: [AnyView], height: CGFloat) -> some View {
        VStack(spacing: 0) { ForEach(Array(rows.enumerated()), id: \.offset) { $0.element } }
            .padding(.vertical, DS.Space.s)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .background(Color.ds.bgContent)
    }

    @Test func everyStateAt44() {
        let rows: [AnyView] = [
            AnyView(DocumentRow(model(), now: now)),
            AnyView(DocumentRow(model(title: "Hovered row"), now: now).forcingHover()),
            AnyView(DocumentRow(model(title: "Selected row"), selection: .active, now: now)),
            AnyView(DocumentRow(model(title: "Selected, window inactive"), selection: .inactive, now: now)),
            AnyView(DocumentRow(model(title: "Uncommitted changes", uncommitted: true), now: now)),
            AnyView(DocumentRow(model(title: "Unread document", unread: true), now: now)),
            AnyView(DocumentRow(model(title: "Superseded document", authority: .superseded), now: now)),
            AnyView(DocumentRow(model(title: "On another branch", branch: "feature/can"), now: now)),
            AnyView(DocumentRow(model(title: "Quiet current document", authority: .current, freshness: .fresh, findings: 0, severity: nil), now: now)),
        ]
        assertDSSnapshot(of: list(rows, height: 420), named: "rows-44", size: CGSize(width: 600, height: 420))
    }

    @Test func compactAt28() {
        let rows: [AnyView] = [
            AnyView(DocumentRow(model(), compact: true, now: now)),
            AnyView(DocumentRow(model(title: "Hovered row"), compact: true, now: now).forcingHover()),
            AnyView(DocumentRow(model(title: "Selected row"), selection: .active, compact: true, now: now)),
            AnyView(DocumentRow(model(title: "Selected, window inactive"), selection: .inactive, compact: true, now: now)),
            AnyView(DocumentRow(model(title: "Unread document", unread: true), compact: true, now: now)),
            AnyView(DocumentRow(model(title: "Superseded document", authority: .superseded), compact: true, now: now)),
            AnyView(DocumentRow(model(title: "On another branch", branch: "feature/can"), compact: true, now: now)),
        ]
        assertDSSnapshot(of: list(rows, height: 230), named: "rows-28", size: CGSize(width: 600, height: 230))
    }
}
