import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// The core-blocks page in the reader view (column, gutter space, quote bars, the rule, hosted task markers, bg.reader)
/// at a wide and a narrow window, in the four appearance modes.
@MainActor
@Suite("Reader snapshots")
struct ReaderSnapshotTests {
    @Test(arguments: [CGFloat(1440), 960])
    func coreBlocksInTheReader(_ width: CGFloat) async throws {
        let document = try await ReaderTypographyTests.coreDocument()
        let size = CGSize(width: width, height: 1000)
        assertDSSnapshot(of: { mode in
            let reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: .core)
            let overrides = mode.overrides
            reader.dsAppearance = DSAppearance(
                reduceMotion: overrides.reduceMotion ?? false,
                reduceTransparency: overrides.reduceTransparency ?? false,
                increaseContrast: overrides.increaseContrast ?? false,
                differentiateWithoutColor: overrides.differentiateWithoutColor ?? false
            )
            do {
                let prepared = try ReaderInstallableText.prepare(document, context: .standard, extensions: .core)
                try reader.install(prepared, document: document)
            } catch {
                Issue.record(error)
            }
            return reader
        }, named: "core-blocks-\(Int(width))", size: size)
    }
}
