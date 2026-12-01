import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// Every extras kind in the reader view (callouts of all five types plus Obsidian, footnote markers and block,
/// keycaps, scripts, images as captions, details, raw HTML) in the four appearance modes.
@MainActor
@Suite("Extras snapshots")
struct ExtrasSnapshotTests {
    static let size = CGSize(width: 820, height: 1240)

    static func reader(_ document: RenderDocument, support: ExtrasSupport, extensions: RenderExtensions, mode: DSSnapshotMode) -> NSView {
        let reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: extensions)
        let overrides = mode.overrides
        reader.dsAppearance = DSAppearance(
            reduceMotion: overrides.reduceMotion ?? false,
            reduceTransparency: overrides.reduceTransparency ?? false,
            increaseContrast: overrides.increaseContrast ?? false,
            differentiateWithoutColor: overrides.differentiateWithoutColor ?? false
        )
        support.attach(to: reader)
        do {
            let prepared = try ReaderInstallableText.prepare(document, context: .standard, extensions: extensions)
            try reader.install(prepared, document: document)
        } catch {
            Issue.record(error)
        }
        return reader
    }

    @Test func extrasPageInFourModes() async throws {
        let built = ExtrasPage.make()
        let support = ExtrasSupport()
        var extensions = RenderExtensions.core
        support.install(into: &extensions)
        let document = try await RenderService().build(firstPage: built.page, context: .standard, extensions: extensions)
        for mode in DSSnapshotMode.allCases {
            assertDSSnapshot(of: { mode in Self.reader(document, support: support, extensions: extensions, mode: mode) }, named: "extras", size: Self.size, modes: [mode], testName: "extras")
            await Task.yield()
        }
    }
}
