import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// Source and Changes modes in the reader view, in the four appearance modes: a small document, the first chunk of a
/// large one, and the changes of a verified and of an unverified document.
@MainActor
@Suite("Reader modes snapshots")
struct ReaderModesSnapshotTests {
    static let size = CGSize(width: 960, height: 420)

    static func reader(_ document: RenderDocument, mode: DSSnapshotMode) -> NSView {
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
    }

    private func snapshot(_ document: RenderDocument, named name: String, line: UInt = #line) async {
        // One mode at a time with a yield between, so wall-clock waits of other main-actor tests are not starved.
        for mode in DSSnapshotMode.allCases {
            assertDSSnapshot(of: { mode in Self.reader(document, mode: mode) }, named: name, size: Self.size, modes: [mode], testName: "modes", line: line)
            await Task.yield()
        }
    }

    @Test func sourceOfASmallDocument() async throws {
        let rig = try await ModesRig.make()
        try await snapshot(rig.builder().firstDocument(lines: rig.lines, hasMore: false), named: "source-small")
    }

    @Test func sourceFirstChunkOfALargeDocument() async throws {
        let harness = try ReaderHarness()
        let backend = try FixtureReaderBackend()
        let page = try await backend.documentsRender(DocumentsRenderParams(scope: DemoDocs.scope, docUID: DemoDocs.longDoc))
        let support = CodeBlockSupport()
        var extensions = RenderExtensions.core
        support.install(into: &extensions)
        let rendered = try await RenderService().build(firstPage: page, context: .standard, extensions: extensions)
        await harness.open(DemoDocs.longDoc)
        let model = try SourceModeModel(panels: #require(harness.session.panels), rendered: rendered, context: .standard)
        await model.load()
        let document = try #require(model.document)
        #expect(document.blocks.count == 2000)
        #expect(!document.isComplete)
        await snapshot(document, named: "source-large-first-chunk")
    }

    @Test func changesSinceVerified() async throws {
        let rig = try await ModesRig.make()
        let builder = ChangesModeBuilder(context: .standard, rendered: rig.document)
        try await snapshot(builder.document(changes: ChangesModeTests.changes(rig), info: ChangesModeTests.verified), named: "changes-verified")
    }

    @Test func changesFallBackToThePreviousCommit() async throws {
        let rig = try await ModesRig.make()
        let builder = ChangesModeBuilder(context: .standard, rendered: rig.document)
        try await snapshot(builder.document(changes: ChangesModeTests.changes(rig), info: ChangesModeTests.fellBack), named: "changes-unverified")
    }

    @Test func changesWithNothingChanged() async throws {
        let rig = try await ModesRig.make()
        let builder = ChangesModeBuilder(context: .standard, rendered: rig.document)
        try await snapshot(builder.document(changes: [], info: ChangesModeTests.verified), named: "changes-empty")
    }

    @Test func theReaderInstallsASourcePageAndAppendsTheNextWithoutMovingTheFirst() async throws {
        let rig = try await ModesRig.make()
        let builder = rig.builder()
        let first = try builder.firstDocument(lines: Array(rig.lines.prefix(8)), hasMore: true)
        let harness = TextKitHarness(size: Self.size)
        defer { harness.close() }
        try await harness.reader.install(first, context: .standard)
        let storage = harness.storage
        let before = storage.string
        let full = try builder.appending(lines: Array(rig.lines.dropFirst(8)), to: first, hasMore: false)
        try await harness.reader.install(full, context: .standard)
        #expect(harness.storage === storage, "the same text storage grew: nothing was replaced")
        #expect(harness.storage.string.hasPrefix(before))
        #expect(harness.reader.installedBlocks == rig.lines.count)
        #expect(harness.storage.length == full.renderedLength)
    }
}
