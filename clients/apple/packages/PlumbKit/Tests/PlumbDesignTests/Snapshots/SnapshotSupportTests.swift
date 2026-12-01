import AppKit
@testable import PlumbDesign
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// PlumbSnapshotSupport itself: the four modes, the record policy and the fixtures locator, plus one reference per
/// mode for a SwiftUI and an AppKit view so the helper's output is pinned.
@Suite("Snapshot support")
@MainActor
struct SnapshotSupportTests {
    @Test func modesAreTheFourAppearances() {
        #expect(DSSnapshotMode.allCases == [.light, .dark, .increaseContrast, .reduceTransparency])
        #expect(DSSnapshotMode.light.appearanceName == .aqua)
        #expect(DSSnapshotMode.dark.appearanceName == .darkAqua)
        #expect(DSSnapshotMode.increaseContrast.appearanceName == .accessibilityHighContrastAqua)
        #expect(DSSnapshotMode.increaseContrast.overrides.increaseContrast == true)
        #expect(DSSnapshotMode.reduceTransparency.appearanceName == .aqua)
        #expect(DSSnapshotMode.reduceTransparency.overrides.reduceTransparency == true)
        #expect(DSSnapshotMode.light.overrides.reduceTransparency == false)
        // macOS 26 resolves the high-contrast appearance like aqua when it is set on a view (probed in m6b-01), so asset
        // high-contrast variants show only through dsOverrides.increaseContrast (decisions/m6b-01-snapshot-policy.md).
        #expect(DSSnapshotMode.light.appearance.name == .aqua)
        #expect(DSSnapshotMode.dark.appearance.name == .darkAqua)
    }

    @Test func recordsOnlyMissingReferencesAndOnlyWhenAsked() throws {
        #expect(try DSSnapshotRecordPolicy.record(environment: [:]).get() == .never)
        #expect(try DSSnapshotRecordPolicy.record(environment: ["SNAPSHOT_TESTING_RECORD": "missing"]).get() == .missing)
        #expect(throws: DSSnapshotRecordPolicy.RefusedRecordMode.self) {
            try DSSnapshotRecordPolicy.record(environment: ["SNAPSHOT_TESTING_RECORD": "all"]).get()
        }
        #expect(throws: DSSnapshotRecordPolicy.RefusedRecordMode.self) {
            try DSSnapshotRecordPolicy.record(environment: ["SNAPSHOT_TESTING_RECORD": "failed"]).get()
        }
    }

    @Test func environmentIsFixed() {
        #expect(DSSnapshotEnvironment.timeZone.secondsFromGMT() == 0)
        #expect(DSSnapshotEnvironment.locale.identifier == "en_US_POSIX")
        #expect(DSSnapshotEnvironment.now.formatted(.iso8601) == "2026-10-23T09:00:00Z")
        #expect(DSSnapshotEnvironment.perceptualPrecision == 0.98)
    }

    @Test func findsTheCommittedFixturesAndFailsOnMissingFiles() throws {
        let manifest = try FixturesDemo.data("manifest.json")
        #expect(String(decoding: manifest, as: UTF8.self).contains("\"as_of\": \"2026-10-23T09:00:00Z\""))
        #expect(throws: FixturesDemo.Missing.self) { try FixturesDemo.url("responses/no-such-file.json") }
    }

    @Test func swiftUIViewInFourModes() {
        assertDSSnapshot(of: Swatches(), named: "swatches", size: CGSize(width: 240, height: 96))
    }

    @Test func appKitViewInFourModes() {
        assertDSSnapshot(of: { _ in SwatchView() }, named: "nsview", size: CGSize(width: 120, height: 48))
    }
}

/// A few tokens whose four variants differ, with text, so each mode's reference is distinct.
private struct Swatches: View {
    @Environment(\.dsAppearance) private var appearance

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(spacing: DS.Space.s) {
                ForEach([Color.ds.accent, Color.ds.signalOk, Color.ds.signalAct, Color.ds.hypothesis], id: \.self) { color in
                    RoundedRectangle(cornerRadius: DS.Radius.s).fill(color).frame(width: 32, height: 32)
                }
            }
            Text(verbatim: appearance.reduceTransparency ? "Reduce Transparency" : appearance.increaseContrast ? "Increase Contrast" : "Standard")
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelPrimary)
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Color.ds.bgReader)
    }
}

/// An AppKit view drawing an asset colour, resolved through its effective appearance.
private final class SwatchView: NSView {
    override func draw(_: NSRect) {
        NSColor(Color.ds.bgReader).setFill()
        bounds.fill()
        NSColor(Color.ds.accent).setFill()
        NSRect(x: DS.Space.m, y: DS.Space.m, width: 24, height: 24).fill()
    }
}
