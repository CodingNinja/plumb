import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// The session's side of "open a finding on its evidence": reading the lines, waiting for the pages that hold them,
/// and the fallback to the nearest heading when they do not map.
@Suite("Reader session: evidence focus")
@MainActor
struct ReaderSessionEvidenceTests {
    private struct Opened {
        var session: ReaderSession
        var rig: EvidenceRig
        var backend: FixtureReaderBackend
        var positions: MemoryReadingPositionStore
    }

    /// A session over the rig, rendered in `pageCount` pages, with its source served from `lines` (default: the rig's).
    private func open(
        pages pageCount: Int = 1,
        lines: [SourceLine]? = nil,
        contentOid: String? = nil,
        sourceFails: Bool = false
    ) async throws -> Opened {
        let rig = try await EvidenceRig.make()
        let backend = try FixtureReaderBackend()
        let blocks = rig.page.blocks
        let pages: [RenderPage] = (0 ..< pageCount).map { index in
            var page = rig.page
            let size = (blocks.count + pageCount - 1) / pageCount
            page.blocks = Array(blocks[min(blocks.count, index * size) ..< min(blocks.count, (index + 1) * size)])
            page.nextCursor = index + 1 < pageCount ? String(index + 1) : nil
            if index > 0 {
                page.anchors = []
            }
            return page
        }
        await backend.onRender { params in pages[params.cursor.flatMap(Int.init) ?? 0] }
        let served = lines ?? rig.lines
        let oid = contentOid ?? rig.page.contentOid
        await backend.on("documents.source", DocumentsSourceParams.self) { _ in
            if sourceFails { throw rpcError(.unavailable, key: "error.unavailable") }
            return SourcePage(
                docUID: rig.page.docUID, contentOid: oid, lines: served, totalLines: Int64(served.count),
                sizeBytes: Int64(rig.source.utf8.count), nextCursor: nil, meta: rig.page.meta
            )
        }
        var extensions = RenderExtensions.core
        CodeBlockSupport().install(into: &extensions)
        let positions = MemoryReadingPositionStore()
        let session = ReaderSession(backend: backend, renderer: RenderService(), extensions: extensions, positions: positions, clock: FakeReaderClock())
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.longDoc)
        return Opened(session: session, rig: rig, backend: backend, positions: positions)
    }

    private func shown(_ opened: Opened) throws -> String {
        let focus = try #require(opened.session.evidenceFocus)
        let document = try #require(opened.session.document)
        let range = try #require(focus.renderedRange(in: document))
        return Array(CoreFixtures.installedText(document).utf16).slice(range)
    }

    @Test func aTargetInTheFirstPageIsShownAndTheReaderMovesToIt() async throws {
        let opened = try await open()
        let target = try EvidenceTarget(findingID: "f_1", lineStart: opened.rig.number(containing: "Second item"))
        await opened.session.focusEvidence(target)
        await opened.session.settled()
        #expect(opened.session.evidenceFocus?.phase == .show)
        #expect(try shown(opened) == "Second item")
        let range = try #require(opened.session.evidenceFocus?.sourceRange)
        #expect(opened.session.readingSourceOffset == range.lowerBound)
    }

    @Test func aTargetInALaterPageWaitsForItsPage() async throws {
        let opened = try await open(pages: 3)
        let target = try EvidenceTarget(lineStart: opened.rig.number(containing: "let beta"))
        await opened.session.focusEvidence(target)
        await opened.session.settled()
        #expect(opened.session.document?.isComplete == true)
        #expect(opened.session.evidenceFocus?.phase == .show)
        #expect(try shown(opened) == "let beta = 2")
    }

    @Test func aTargetBeyondTheEndOfTheFileMeansTheTextChanged() async throws {
        let opened = try await open()
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 400))
        await opened.session.settled()
        #expect(opened.session.evidenceFocus?.phase == .changed)
        let document = try #require(opened.session.document)
        let heading = try #require(EvidenceSpan.nearestHeading(toLine: 400, in: document))
        #expect(opened.session.readingSourceOffset == Int(heading.sourceRange.startOffset), "opens at the nearest heading")
    }

    @Test func aRouteAnchorKeepsItsOwnPositionWhenTheTextChanged() async throws {
        let opened = try await open()
        opened.session.updateReadingPosition(sourceOffset: 7)
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 400), headingFallback: false)
        await opened.session.settled()
        #expect(opened.session.evidenceFocus?.phase == .changed)
        #expect(opened.session.readingSourceOffset == 7)
    }

    @Test func blankLinesMeanTheTextChanged() async throws {
        let opened = try await open()
        let blank = try #require(opened.rig.lines.first { $0.text.isEmpty })
        await opened.session.focusEvidence(EvidenceTarget(lineStart: Int(blank.number)))
        await opened.session.settled()
        #expect(opened.session.evidenceFocus?.phase == .changed)
    }

    @Test func aFileOfAnotherVersionThanTheDisplayedTextMeansTheTextChanged() async throws {
        let opened = try await open(contentOid: "another-version")
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 3))
        await opened.session.settled()
        #expect(opened.session.evidenceFocus?.phase == .changed)
    }

    @Test func aFailedReadMarksNothingAndSaysNothing() async throws {
        let opened = try await open(sourceFails: true)
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 3))
        await opened.session.settled()
        #expect(opened.session.evidenceFocus == nil)
    }

    @Test func theMarkGoesWhenTheUserMovesOnButTheNoteStays() async throws {
        let opened = try await open()
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 3))
        await opened.session.settled()
        #expect(opened.session.evidenceFocus?.phase == .show)
        opened.session.clearEvidenceFocus()
        #expect(opened.session.evidenceFocus == nil)
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 400))
        await opened.session.settled()
        opened.session.clearEvidenceFocus()
        #expect(opened.session.evidenceFocus?.phase == .changed)
    }

    @Test func aNewRequestReplacesTheOldAndOpeningAnotherDocumentDropsIt() async throws {
        let opened = try await open()
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 3))
        let first = try #require(opened.session.evidenceFocus?.id)
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 4))
        #expect(try #require(opened.session.evidenceFocus?.id) > first)
        await opened.session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme)
        #expect(opened.session.evidenceFocus == nil)
    }

    @Test func theSourceIsReadOncePerDocumentNotPerRequest() async throws {
        let opened = try await open()
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 3))
        await opened.session.focusEvidence(EvidenceTarget(lineStart: 4))
        #expect(await opened.backend.callCount("documents.source") == 1)
    }
}
