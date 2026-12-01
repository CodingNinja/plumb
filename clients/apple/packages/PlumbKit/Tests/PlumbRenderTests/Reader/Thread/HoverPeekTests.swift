import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// A builder whose paragraphs carry the three kinds of reference a hover can be over: a code path, an internal
/// document link and a footnote marker (the way RenderService marks them: a `plumb.linkTarget` on the run).
struct LinkingRenderBuilder: RenderBuilding {
    static let codePath = "Sources/EngineTrim/TrimGovernor.swift"

    func build(firstPage page: RenderPage, context _: RenderContext, extensions _: RenderExtensions) async throws -> RenderDocument {
        try RenderDocument(firstPage: page, blocks: Self.blocks(of: page))
    }

    func append(_ page: RenderPage, to document: RenderDocument, context _: RenderContext, extensions _: RenderExtensions) async throws -> RenderDocument {
        var next = document
        try next.append(page: page, blocks: Self.blocks(of: page))
        return next
    }

    static func blocks(of page: RenderPage) -> [RenderDocument.Block] {
        var blocks = PassThroughRenderBuilder.blocks(of: page)
        guard blocks.count >= 5 else { return blocks }
        func replaced(_ index: Int, _ parts: [(String, LinkTarget?)]) {
            let old = blocks[index]
            var text = AttributedString()
            for (string, link) in parts {
                var run = AttributedString(string)
                if let link {
                    run.plumb.linkTarget = link
                }
                text += run
            }
            text += AttributedString("\n")
            text.plumb.sourceRange = old.sourceRange
            text.plumb.blockID = old.id
            blocks[index] = RenderDocument.Block(id: old.id, kind: .paragraph, sourceRange: old.sourceRange, sectionPath: old.sectionPath, text: text)
        }
        replaced(
            1,
            [
                ("Run ", nil),
                ("the governor", LinkTarget(kind: .codeMention, rawTarget: "", resolution: LinkResolution(status: .ok, path: codePath))),
                (" now", nil)
            ]
        )
        replaced(
            2,
            [
                ("Read ", nil),
                (
                    "the control doc",
                    LinkTarget(
                        kind: .link,
                        rawTarget: "control.md",
                        resolution: LinkResolution(status: .ok, docUID: DemoDocs.trimControl, path: "docs/control.md")
                    )
                ),
                (" next", nil)
            ]
        )
        replaced(3, [("A claim", nil), ("1", LinkTarget(kind: .link, rawTarget: "[^1]", resolution: LinkResolution(status: .ok, anchor: blocks[4].id)))])
        replaced(4, [("1 The footnote reads like this.", nil)])
        return blocks
    }
}

@Suite("Hover peeks")
@MainActor
struct HoverPeekTests {
    private func link(_ resolution: LinkResolution, raw: String = "x", kind: LinkTarget.Kind = .link) -> LinkTarget {
        LinkTarget(kind: kind, rawTarget: raw, resolution: resolution)
    }

    // MARK: Which reference gets a peek

    @Test func onlyResolvedReferencesGetAPeek() {
        #expect(PeekTarget.resolve(link(LinkResolution(status: .ok, path: "a.swift", symbol: "A", line: 12))) == .code(path: "a.swift", symbol: "A", line: 12))
        #expect(PeekTarget.resolve(link(LinkResolution(status: .ok, path: "a.swift"), kind: .codeMention)) == .code(path: "a.swift", symbol: nil, line: nil))
        #expect(PeekTarget.resolve(link(LinkResolution(status: .ok, docUID: "d_1", path: "docs/x.md"))) == .document(docUID: "d_1"))
        #expect(PeekTarget.resolve(link(LinkResolution(status: .okNotCheckedOut, docUID: "d_1"))) == .document(docUID: "d_1"))
        #expect(PeekTarget.resolve(link(LinkResolution(status: .missingFile, path: "gone.swift"))) == nil, "a broken reference has nothing to show")
        #expect(PeekTarget.resolve(link(LinkResolution(status: .missingSymbol, path: "a.swift", symbol: "Gone"))) == nil)
        #expect(PeekTarget.resolve(link(LinkResolution(status: .externalUnchecked, url: "https://example.com"))) == nil)
        #expect(PeekTarget.resolve(link(LinkResolution(status: .ok, path: "a.png"), kind: .image)) == nil)
        #expect(PeekTarget.resolve(link(LinkResolution(status: .ok, anchor: "timing"))) == nil, "an in-page anchor is not a peek")
    }

    @Test func aFootnoteMarkerPeeksItsDefinitionEvenThoughItIsInPage() {
        let marker = link(LinkResolution(status: .ok, anchor: "b_note"), raw: "[^note]")
        #expect(PeekTarget.resolve(marker) == .footnote(label: "note", blockID: "b_note"))
        let undefined = link(LinkResolution(status: .ok), raw: "[^note]")
        #expect(PeekTarget.resolve(undefined) == nil)
    }

    @Test func aCodeLinePeekIsABoundedWindow() {
        #expect(PeekTarget.lineRange(around: 50) == LineRange(start: 48, end: 59))
        #expect(PeekTarget.lineRange(around: 1) == LineRange(start: 1, end: 12))
    }

    // MARK: Finding the reference under the pointer

    private func linkedSession() async throws -> ReaderSession {
        let session = try ReaderSession(
            backend: FixtureReaderBackend(), renderer: LinkingRenderBuilder(), positions: MemoryReadingPositionStore(),
            clock: FakeReaderClock(), context: .standard, aiAvailable: true
        )
        await session.open(scope: DemoDocs.scope, docUID: DemoDocs.trimReadme)
        await session.settled()
        return session
    }

    @Test func aRenderedOffsetFindsTheLinkRunItIsIn() async throws {
        let session = try await linkedSession()
        let document = try #require(session.document)
        let block = document.blocks[1]
        let start = block.renderedRange.lowerBound + "Run ".utf16.count
        let hit = try #require(PeekHit.at(renderedOffset: start + 3, in: document))
        #expect(hit.range == start ..< start + "the governor".utf16.count)
        #expect(PeekTarget.resolve(hit.target) == .code(path: LinkingRenderBuilder.codePath, symbol: nil, line: nil))
        #expect(PeekHit.at(renderedOffset: block.renderedRange.lowerBound, in: document) == nil, "plain text")
        #expect(PeekHit.at(renderedOffset: start + "the governor".utf16.count, in: document) == nil, "just past the run")
        #expect(PeekHit.at(renderedOffset: 10_000_000, in: document) == nil)
    }

    // MARK: What the peek shows

    @Test func aCodePathShowsTheCurrentLinesOfTheFixture() async throws {
        let session = try await linkedSession()
        let content = await HoverPeekContent.load(.code(path: LinkingRenderBuilder.codePath, symbol: nil, line: nil), session: session)
        guard case let .code(peek) = content else { Issue.record("expected code, got \(String(describing: content))"); return }
        #expect(peek.title == "TrimGovernor.swift")
        #expect(peek.subtitle == nil)
        #expect(!peek.lines.isEmpty)
    }

    @Test func aChangedCodePeekCarriesAMiniDiffAndSaysSo() {
        let peek = HoverPeekContent.code(ThreadFixtures.codePeek(symbol: "TrimGovernor"))
        #expect(peek.title == "TrimGovernor")
        #expect(peek.subtitle == ThreadFixtures.governorPath)
        #expect(peek.changedSinceVerified)
        #expect(peek.lines.hasChanges)
        #expect(HoverPeekContent.code(ThreadFixtures.codePeek(changed: false)).changedSinceVerified == false)
    }

    @Test func aBlobThePlumbdCannotReadIsSaidHonestly() async throws {
        let session = try await linkedSession()
        let content = await HoverPeekContent.load(.code(path: "src/gateway/engine_gateway.cpp", symbol: nil, line: nil), session: session)
        #expect(content == .notice(ReaderCatalog.required("peek.notAvailable")))
    }

    @Test func aDocumentLinkShowsTheTargetsCard() async throws {
        let session = try await linkedSession()
        let content = await HoverPeekContent.load(.document(docUID: DemoDocs.trimControl), session: session)
        guard case let .document(card) = content else { Issue.record("expected a card, got \(String(describing: content))"); return }
        let detail = try #require(await session.panels?.docPeek(docUID: DemoDocs.trimControl))
        guard case let .ready(target) = detail else { Issue.record("no target"); return }
        #expect(card.title == target.header.title)
        #expect(card.meta.hasPrefix(target.path))
        #expect(card.summarySource == nil, "documents.get carries no AI summary, so no hypothesis mark")
        #expect(session.panels?.docPeeks[DemoDocs.trimControl] != nil)
    }

    @Test func aFootnoteShowsItsTextWithoutItsMarker() async throws {
        let session = try await linkedSession()
        let document = try #require(session.document)
        let note = document.blocks[4]
        let content = await HoverPeekContent.load(.footnote(label: "1", blockID: note.id), session: session)
        #expect(content == .footnote("The footnote reads like this."))
        #expect(await HoverPeekContent.load(.footnote(label: "1", blockID: "b_missing"), session: session) == nil)
    }

    @Test func aLongFootnoteIsBounded() {
        let long = String(repeating: "word ", count: 400)
        var text = AttributedString("1 \(long)")
        text.plumb.blockID = "b"
        let block = RenderDocument.Block(
            id: "b", kind: .footnoteDefinition,
            sourceRange: SourceRange(startLine: 1, startColumn: 1, endLine: 1, endColumn: 2, startOffset: 0, endOffset: 1),
            sectionPath: [], text: text
        )
        guard case let .footnote(shown) = HoverPeekContent.footnote(block: block, label: "1") else { Issue.record("expected a footnote"); return }
        #expect(shown.count <= 601)
        #expect(shown.hasSuffix("\u{2026}"))
    }

    // MARK: The popover over a real text view

    private func point(of range: NSRange, in view: NSTextView) throws -> NSPoint {
        let window = try #require(view.window)
        let screen = view.firstRect(forCharacterRange: range, actualRange: nil)
        let rect = view.convert(window.convertFromScreen(screen), from: nil)
        return NSPoint(x: rect.midX, y: rect.midY)
    }

    @Test func hoveringAReferenceShowsAPopoverAndNeverMovesTheText() async throws {
        let session = try await linkedSession()
        let document = try #require(session.document)
        let harness = TextKitHarness(size: CGSize(width: 900, height: 600))
        defer { harness.close() }
        try harness.install(document)
        harness.window.orderFront(nil)
        let controller = ReaderHoverPeekController(textView: harness.reader, session: session, delay: .milliseconds(1))
        controller.start()
        defer { controller.stop() }
        let before = harness.storage.string
        let visible = harness.reader.scrollView.documentVisibleRect

        let governor = harness.range(of: "the governor")
        try controller.hover(atViewPoint: point(of: NSRange(location: governor.location + 2, length: 1), in: harness.reader.nsTextView))
        await controller.settled()
        guard case .code = controller.presentedContent
        else { Issue.record("expected a code peek, got \(String(describing: controller.presentedContent))"); return }
        #expect(controller.isPresenting)

        let control = harness.range(of: "the control doc")
        try controller.hover(atViewPoint: point(of: NSRange(location: control.location + 2, length: 1), in: harness.reader.nsTextView))
        await controller.settled()
        guard case .document = controller.presentedContent
        else { Issue.record("expected a card, got \(String(describing: controller.presentedContent))"); return }

        let notes = (harness.storage.string as NSString).range(of: "1", options: [], range: NSRange(location: harness.range(of: "A claim").location, length: 8))
        #expect(notes.location != NSNotFound)
        try controller.hover(atViewPoint: point(of: notes, in: harness.reader.nsTextView))
        await controller.settled()
        #expect(controller.presentedContent == .footnote("The footnote reads like this."))

        controller.hover(atViewPoint: NSPoint(x: 450, y: 590))
        #expect(controller.presentedContent == nil)
        #expect(!controller.isPresenting)
        #expect(harness.storage.string == before, "the text never changes")
        #expect(harness.reader.scrollView.documentVisibleRect == visible, "and never scrolls")
    }

    @Test func nothingAppearsBeforeTheHoverDelay() async throws {
        let session = try await linkedSession()
        let document = try #require(session.document)
        let harness = TextKitHarness(size: CGSize(width: 900, height: 600))
        defer { harness.close() }
        try harness.install(document)
        let controller = ReaderHoverPeekController(textView: harness.reader, session: session, delay: .seconds(30))
        let governor = harness.range(of: "the governor")
        try controller.hover(atViewPoint: point(of: NSRange(location: governor.location + 2, length: 1), in: harness.reader.nsTextView))
        #expect(controller.presentedContent == nil)
        controller.hover(atViewPoint: NSPoint(x: 450, y: 590))
        await controller.settled()
        #expect(controller.presentedContent == nil, "leaving cancels the pending peek")
        #expect(ReaderHoverPeekController.standardDelay == .milliseconds(500))
    }
}
