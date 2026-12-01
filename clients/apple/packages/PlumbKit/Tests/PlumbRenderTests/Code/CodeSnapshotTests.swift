import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// Code blocks in the reader view: Swift, Go and a language without a grammar, with and without line numbers, wrapped
/// and with "wrap code lines" off, in the four appearance modes.
@MainActor
@Suite("Code snapshots")
struct CodeSnapshotTests {
    static let size = CGSize(width: 960, height: 300)

    static func reader(_ rig: CodeRig, context: RenderContext, numbers: Bool, mode: DSSnapshotMode) -> NSView {
        let reader = ReaderTextView(frame: CGRect(origin: .zero, size: size), extensions: rig.extensions)
        let overrides = mode.overrides
        reader.dsAppearance = DSAppearance(
            reduceMotion: overrides.reduceMotion ?? false,
            reduceTransparency: overrides.reduceTransparency ?? false,
            increaseContrast: overrides.increaseContrast ?? false,
            differentiateWithoutColor: overrides.differentiateWithoutColor ?? false
        )
        _ = rig.support.attach(to: reader)
        do {
            let prepared = try ReaderInstallableText.prepare(rig.document, context: context, extensions: rig.extensions)
            try reader.install(prepared, document: rig.document)
            if numbers {
                reader.setOverlays([rig.claim])
            }
        } catch {
            Issue.record(error)
        }
        return reader
    }

    private func snapshot(
        _ fixture: CodeFixtures.Fixture,
        named name: String,
        wrap: Bool = false,
        formatted: Bool? = nil,
        scroll: CGFloat = 0,
        numbers: Bool = false,
        line: UInt = #line
    ) async throws {
        var context = RenderContext(wrapCode: wrap)
        if let formatted { context.codeFormat = [CodeRig.codeID(fixture): formatted] }
        let rig = try await CodeRig.make(fixture, context: context)
        rig.support.catalog.setScroll(scroll, for: rig.codeID)
        // One mode at a time with a yield between: the main actor serves its queue in order, and a long synchronous
        // run here would starve the wall-clock waits of other tests (ReaderTextViewTests' scroll-stop wait is 3 s).
        for mode in DSSnapshotMode.allCases {
            assertDSSnapshot(of: { mode in Self.reader(rig, context: context, numbers: numbers, mode: mode) }, named: name, size: Self.size, modes: [mode], testName: "code", line: line)
            await Task.yield()
        }
    }

    @Test func swift() async throws {
        try await snapshot(CodeFixtures.swift, named: "swift")
    }

    @Test func swiftWithLineNumbers() async throws {
        try await snapshot(CodeFixtures.swift, named: "swift-numbers", numbers: true)
    }

    @Test func go() async throws {
        try await snapshot(CodeFixtures.go, named: "go")
    }

    @Test func unknownLanguage() async throws {
        try await snapshot(CodeFixtures.unknown, named: "unknown")
    }

    @Test func unknownLanguageWithLineNumbers() async throws {
        try await snapshot(CodeFixtures.unknown, named: "unknown-numbers", numbers: true)
    }

    @Test func longLinesWrapped() async throws {
        try await snapshot(CodeFixtures.longLine, named: "long-wrapped", wrap: true)
    }

    @Test func longLinesWithWrapOff() async throws {
        try await snapshot(CodeFixtures.longLine, named: "long-nowrap", wrap: false)
    }

    @Test func longLinesScrolledSidewaysFadeAtBothEdges() async throws {
        try await snapshot(CodeFixtures.longLine, named: "long-scrolled", wrap: false, scroll: 220)
    }

    @Test func compactJSONShowsFormatted() async throws {
        try await snapshot(CodeReaderTests.wide, named: "json-formatted", formatted: true)
    }

    @Test func compactJSONWrappedAtTokenBoundaries() async throws {
        try await snapshot(CodeReaderTests.wide, named: "json-wrapped", wrap: true, formatted: false)
    }
}
