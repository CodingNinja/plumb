import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// The two models over the session's panels and the fixtures-demo reader set.
@MainActor
@Suite("Reader mode models")
struct ReaderModeModelTests {
    private func sourceModel(_ harness: ReaderHarness, note: String? = nil) throws -> SourceModeModel {
        try SourceModeModel(panels: #require(harness.session.panels), rendered: harness.session.document, context: .standard, note: note)
    }

    @Test func theFirstPageOfALargeFileOpensAtOnceAndLaterPagesAppendBelow() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let model = try sourceModel(harness)
        await model.load()
        let first = try #require(model.document)
        #expect(first.blocks.count == 2000)
        #expect(model.hasMore)
        #expect(model.totalLines == 5206)
        #expect(!first.isComplete)
        let generation = model.generation
        let firstTexts = first.blocks.prefix(50).map(\.text)
        await model.loadMore()
        let second = try #require(model.document)
        #expect(second.blocks.count == 4000)
        #expect(model.generation == generation, "appending a page is not a replacement")
        #expect(Array(second.blocks.prefix(50).map(\.text)) == Array(firstTexts))
        await model.loadMore()
        #expect(model.document?.blocks.count == 5206)
        #expect(model.document?.isComplete == true)
        #expect(!model.hasMore)
        #expect(await harness.backend.calls.filter { $0.method == "documents.source" }.map(\.cursor) == [nil, "2000", "4000"])
    }

    @Test func aPositionFarDownLoadsPagesUntilItsLineIsThere() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let model = try sourceModel(harness)
        await model.load()
        let target = try Int(#require(harness.session.panels).source.items[1500].startOffset)
        #expect(model.renderedOffset(forSourceOffset: target) != nil)
        let far = 150_000
        await model.ensureLoaded(sourceOffset: far)
        #expect((model.document?.blocks.count ?? 0) >= 2000)
        if let last = model.document?.blocks.last, model.hasMore {
            #expect(Int(last.sourceRange.endOffset) >= far)
        }
    }

    @Test func aNewTextSizeBuildsTheDocumentAgainAndCountsAsAReplacement() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let model = try sourceModel(harness)
        await model.load()
        let before = model.generation
        await model.rebuild(context: RenderContext().withBaseSize(19))
        #expect(model.generation == before + 1)
        #expect(model.document?.blocks.count == 2000)
        #expect(await harness.backend.callCount("documents.source") == 1, "the lines are not fetched again")
    }

    @Test func aFileOfAnotherVersionStartsOverInsteadOfMixingPages() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let plain = try FixtureReaderBackend()
        await harness.backend.on("documents.source", DocumentsSourceParams.self) { params in
            var page = try await plain.documentsSource(params)
            if params.cursor != nil {
                page.contentOid = "another"
            }
            return page
        }
        let model = try sourceModel(harness)
        await model.load()
        await model.loadMore()
        #expect(model.error?.kind == .staleSnapshot)
        #expect(model.document == nil || model.document?.blocks.count == 2000)
    }

    @Test func theNoteIsKeptForTheTooLargeCase() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.overTwoMB)
        #expect(harness.session.state == .tooLarge)
        let model = try sourceModel(harness, note: harness.session.tooLargeNote)
        #expect(model.note == "This file is over 2 MB, so Plumb shows its source and loads it as you scroll.")
        await model.load()
        #expect(model.document != nil)
        #expect(harness.session.availableModes == [.source])
    }

    @Test func changesLoadAgainstTheVerifiedBaseline() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let model = try ChangesModeModel(panels: #require(harness.session.panels), rendered: #require(harness.session.document), context: .standard)
        await model.load()
        #expect(model.document != nil)
        #expect(model.changes.count == 1)
        #expect(model.note == nil)
        #expect(!model.isEmpty)
        #expect(model.info?.base == .verified)
        await model.load()
        #expect(await harness.backend.callCount("documents.sectionDiff") == 1, "loaded once until the baseline moves")
    }

    @Test func anUnverifiedDocumentFallsBackToThePreviousCommitWithANote() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.longDoc)
        let model = try ChangesModeModel(panels: #require(harness.session.panels), rendered: #require(harness.session.document), context: .standard)
        await model.load()
        #expect(model.info?.fellBack == true)
        #expect(model.note?.contains("previous commit") == true)
        #expect(model.document?.block(id: "chg-note") != nil)
    }

    @Test func aVerifyMovesTheBaselineAndTheDiffLoadsAgain() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        let model = try ChangesModeModel(panels: #require(harness.session.panels), rendered: #require(harness.session.document), context: .standard)
        await model.load()
        #expect(model.changes.count == 1)
        try await harness.session.verify(dependencyIDs: [], against: "abc")
        await model.load()
        #expect(await harness.backend.callCount("documents.sectionDiff") == 2)
    }

    @Test func aFailedDiffShowsTheErrorAndNoDocument() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.ratesDoc)
        await harness.backend.failNext("documents.sectionDiff", rpcError(.unavailable, key: "error.unavailable", retryable: true))
        let model = try ChangesModeModel(panels: #require(harness.session.panels), rendered: #require(harness.session.document), context: .standard)
        await model.load()
        #expect(model.error != nil)
        #expect(model.document == nil)
        await model.load()
        #expect(model.error == nil)
        #expect(model.document != nil)
    }
}
