import AppKit
import Foundation
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// A page with every marker state (the seven claim states, a finding, a broken reference, a stack with "+2", and a
/// sentence pinned on a later line), with the Claims lens off and on, in the four appearance modes.
@MainActor
@Suite("Gutter snapshots")
struct GutterSnapshotTests {
    @Test(arguments: [false, true])
    func everyMarkerState(_ lens: Bool) async throws {
        let fixture = try await GutterFixture.make()
        let size = CGSize(width: 960, height: 900)
        assertDSSnapshot(of: { mode in
            let reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: .core)
            let overrides = mode.overrides
            reader.dsAppearance = DSAppearance(
                reduceMotion: overrides.reduceMotion ?? false,
                reduceTransparency: overrides.reduceTransparency ?? false,
                increaseContrast: overrides.increaseContrast ?? false,
                differentiateWithoutColor: overrides.differentiateWithoutColor ?? false
            )
            let gutter = ReaderGutter()
            gutter.attach(to: reader)
            do {
                let prepared = try ReaderInstallableText.prepare(fixture.document, context: .standard, extensions: reader.extensions)
                try reader.install(prepared, document: fixture.document)
            } catch {
                Issue.record(error)
            }
            gutter.show(fixture.everyMarker)
            gutter.isClaimsLensOn = lens
            return reader
        }, named: lens ? "gutter-lens-on" : "gutter-lens-off", size: size)
    }
}
