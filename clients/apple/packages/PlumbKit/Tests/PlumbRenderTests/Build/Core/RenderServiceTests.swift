import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import Testing

/// RenderService over fixtures-demo render trees: extension dispatch and the dimmed fallback, contexts, paging,
/// determinism, the LRU and build time.
@Suite("RenderService")
struct RenderServiceTests {

    // MARK: Extensions and fallback

    /// A test extension for code blocks: one run of the code text in body type.
    struct CodeStub: RenderExtension {
        var blockKinds: Set<RenderBlockKind> { [.code] }
        var returnedID: String?

        func build(_ block: RenderBlock, context _: RenderContext, inlines _: any InlineBuilding) throws -> RenderDocument.Block {
            guard case let .code(code) = block.data else { throw CodeStubError() }
            var text = AttributedString("EXT:" + code.language + "\n")
            text.plumb.sourceRange = block.range
            return RenderDocument.Block(id: returnedID ?? block.id, kind: .code, sourceRange: block.range, sectionPath: block.sectionPath, text: text)
        }
    }

    struct CodeStubError: Error {}

    @Test func kindsWithoutAnExtensionShowTheirSourceDimmed() async throws {
        let built = CoreBlocksPage.make()
        let document = try await RenderService().build(firstPage: built.page, context: .standard, extensions: .none)
        let text = try BuiltText(#require(document.block(id: built.ids["code"] ?? "")))
        #expect(text.string == "let answer = 42\n")
        #expect(text.color(at: "let answer") == DSName.secondary)
        #expect(try #require(text.font(at: "let answer")).isMonospaced)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockKindAttribute.self, at: "let answer") == .code)
    }

    @Test func installedExtensionsBuildTheirKinds() async throws {
        let built = CoreBlocksPage.make()
        let document = try await RenderService().build(firstPage: built.page, context: .standard, extensions: RenderExtensions(builders: [CodeStub()]))
        let block = try #require(document.block(id: built.ids["code"] ?? ""))
        #expect(String(block.text.characters) == "EXT:swift\n")
        #expect(block.text.runs.allSatisfy { $0[AttributeScopes.PlumbAttributes.BlockIDAttribute.self] == block.id }, "RenderService stamps the block id")
        #expect(block.text.runs.allSatisfy { $0[AttributeScopes.PlumbAttributes.BlockKindAttribute.self] == .code })
    }

    @Test func aDifferentExtensionSetDoesNotServeTheOldCachedDocument() async throws {
        let built = CoreBlocksPage.make()
        let service = RenderService()
        let before = try await service.build(firstPage: built.page, context: .standard, extensions: .none)
        #expect(String(try #require(before.block(id: built.ids["code"] ?? "")).text.characters) == "let answer = 42\n")
        let after = try await service.build(firstPage: built.page, context: .standard, extensions: RenderExtensions(builders: [CodeStub()]))
        #expect(String(try #require(after.block(id: built.ids["code"] ?? "")).text.characters) == "EXT:swift\n")
        let again = try await service.build(firstPage: built.page, context: .standard, extensions: RenderExtensions(builders: [CodeStub()]))
        #expect(again == after)
    }

    @Test func extensionBlocksInsideQuotesAndListItemsGetTheirDepthAndIndent() async throws {
        var tree = SyntheticTree()
        let quote = tree.quote { t in [t.code(language: "swift", "x")] }
        var list = tree.list([.init(text: "item")])
        guard case var .list(data) = list.data else { throw CodeStubError() }
        data.items[0].children.append(tree.code(language: "swift", "y"))
        list.data = .list(data)
        let page = tree.page([quote, list])
        let service = RenderService()
        let extensions = RenderExtensions(builders: [CodeStub()])
        let document = try await service.build(firstPage: page, context: .standard, extensions: extensions)
        let quoted = try BuiltText(#require(document.block(id: quote.id)))
        #expect(quoted.plumb(AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self, at: "EXT:swift") == 1)
        #expect(try #require(quoted.paragraph(at: "EXT:swift")).headIndent > 0)
        let listed = try BuiltText(#require(document.block(id: list.id)))
        #expect(try #require(listed.paragraph(at: "EXT:swift")).headIndent > 0)
        #expect(listed.plumb(AttributeScopes.PlumbAttributes.QuoteDepthAttribute.self, at: "EXT:swift") == nil)
    }

    @Test func anExtensionReturningAnotherBlockIDIsAnError() async throws {
        let built = CoreBlocksPage.make()
        let service = RenderService()
        await #expect(throws: RenderBuildError.self) {
            try await service.build(firstPage: built.page, context: .standard, extensions: RenderExtensions(builders: [CodeStub(returnedID: "b_other")]))
        }
    }

    @Test func extensionsGetTheCoreInlineRuns() throws {
        var tree = SyntheticTree()
        let inlines = [tree.text("see "), tree.link("guide", target: "docs/guide.md", status: .missingAnchor)]
        let text = try BuiltText(RenderInlineBuilder().attributedString(for: inlines, context: .standard))
        #expect(text.string == "see guide")
        #expect(text.color(at: "guide") == DSName.systemAccent)
        #expect(text.underline(at: "guide")?.color == DSName.act)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.SourceRangeAttribute.self, at: "see") == inlines[0].range)
        #expect(text.plumb(AttributeScopes.PlumbAttributes.BlockIDAttribute.self, at: "see") == nil, "the extension's block id is stamped later")
    }

    @Test func anUnrecognizedKindSaysSoHonestly() async throws {
        let json = """
        {"doc_uid":"d_x","content_oid":"c_x","renderer_version":"r1","anchors":[],"total_blocks":1,
         "_meta":{"snapshot_id":"s1","generation":1,"indexed_at":"2026-10-23T09:00:00Z","stale":false},
         "blocks":[{"id":"b_new","kind":"hologram","section_path":[],"data":{},
           "range":{"start_line":1,"start_column":1,"end_line":1,"end_column":5,"start_offset":0,"end_offset":4}}]}
        """
        let page = try PlumbCoding.makeDecoder().decode(RenderPage.self, from: Data(json.utf8))
        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: .none)
        let text = try BuiltText(#require(document.blocks.first))
        #expect(text.string == "This version of Plumb doesn't show hologram blocks.\n")
        #expect(text.color(at: "This version") == DSName.secondary)
        #expect(document.blocks.first?.kind == .unrecognized("hologram"))
    }

    // MARK: fixtures-demo

    @Test func readerElementsBuildsEveryKindWithRealRanges() async throws {
        let page = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        let source = try Array(FixturesDemo.data(CoreFixtures.readerElementsSource))
        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: .core)
        #expect(document.blocks.map(\.id) == page.blocks.map(\.id))
        let installed = document.installedUTF16
        var checked = 0
        for block in TreeWalk.blocks(page.blocks) {
            for (inline, text) in TreeWalk.verbatim(TreeWalk.inlines(of: block)) {
                let span = Int(inline.range.startOffset) ..< Int(inline.range.endOffset)
                guard String(decoding: source[span], as: UTF8.self) == text else { continue }
                let rendered = try #require(document.renderedRange(for: inline.range), "\(text)")
                #expect(String(decoding: installed[rendered], as: UTF16.self) == text)
                checked += 1
            }
        }
        #expect(checked > 50)
        // Every broken living reference in the tree is one FindingDot overlay.
        let broken = TreeWalk.blocks(page.blocks).flatMap { TreeWalk.all(TreeWalk.inlines(of: $0)) }.filter { inline in
            switch inline.data {
            case let .link(link): LivingReferenceState(link.resolution.status) == .broken
            case let .code(code): code.mention.map { LivingReferenceState($0.resolution.status) == .broken } ?? false
            case let .wikilink(wikilink): LivingReferenceState(wikilink.resolution.status) == .broken
            case let .mention(mention): LivingReferenceState(mention.resolution.status) == .broken
            default: false
            }
        }
        #expect(!broken.isEmpty)
        #expect(document.livingReferenceOverlays.count == broken.count)
    }

    @Test func readerElementsHeadingsAndExternalLinks() async throws {
        let page = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        let document = try await RenderService().build(firstPage: page, context: RenderContext(documentTitle: "Reader elements"), extensions: .core)
        let first = try #require(document.blocks.first)
        #expect(String(first.text.characters) == "Reader elements (demo fixture)\n", "the H1 differs from the title, so it stays")
        #expect(first.text.runs.first?[AttributeScopes.PlumbAttributes.AnchorAttribute.self] == "reader-elements-demo-fixture")
        let targets = document.blocks.flatMap { $0.text.runs.compactMap { $0[AttributeScopes.PlumbAttributes.LinkTargetAttribute.self] } }
        #expect(targets.contains { $0.resolution.status == .externalUnchecked && $0.livingReference == .unchecked })
        #expect(targets.contains { $0.kind == .wikilink })
        #expect(targets.contains { $0.kind == .codeMention && $0.resolution.status == .missingSymbol })
    }

    @Test func longDocPagesAppendInOrder() async throws {
        let pages = try CoreFixtures.longDocPages.map(CoreFixtures.page)
        let service = RenderService()
        var document = try await service.build(firstPage: pages[0], context: .standard, extensions: .core)
        #expect(!document.isComplete)
        let firstPageBlocks = document.blocks.count
        for page in pages.dropFirst() {
            document = try await service.append(page, to: document, context: .standard, extensions: .core)
        }
        #expect(document.isComplete)
        #expect(document.blocks.count == Int(pages[0].totalBlocks))
        #expect(document.blocks.prefix(firstPageBlocks).map(\.id) == pages[0].blocks.map(\.id), "the first page stays first")
        let source = try Array(FixturesDemo.data(CoreFixtures.longDocSource))
        let installed = document.installedUTF16
        for page in [pages[0], pages[5]] {
            for block in TreeWalk.blocks(page.blocks) {
                for (inline, text) in TreeWalk.verbatim(TreeWalk.inlines(of: block)) {
                    let span = Int(inline.range.startOffset) ..< Int(inline.range.endOffset)
                    #expect(String(decoding: source[span], as: UTF8.self) == text)
                    let rendered = try #require(document.renderedRange(for: inline.range))
                    #expect(String(decoding: installed[rendered], as: UTF16.self) == text)
                }
            }
        }
        // Paging again returns the cached, fully appended document.
        let again = try await service.build(firstPage: pages[0], context: .standard, extensions: .core)
        #expect(again == document)
    }

    // MARK: Contexts

    @Test(arguments: [CGFloat(13), 15, 21])
    func baseSizesScaleTheWholeTypeScale(_ base: CGFloat) async throws {
        let built = CoreBlocksPage.make()
        let document = try await RenderService().build(firstPage: built.page, context: RenderContext(baseSize: base), extensions: .core)
        let body = try BuiltText(#require(document.block(id: built.ids["inlines"] ?? "")))
        let scale = base / 15
        #expect(try abs(#require(body.font(at: "Body with")).pointSize - 15 * scale) < 0.01)
        #expect(try abs(#require(body.paragraph(at: "Body with")).minimumLineHeight - 24 * scale) < 0.01)
        #expect(try abs(#require(body.font(at: "inline code")).pointSize - 15 * scale * 0.88) < 0.01)
        let h2 = try BuiltText(#require(document.block(id: built.ids["h2"] ?? "")))
        #expect(try abs(#require(h2.font(at: "Lists")).pointSize - 21 * scale) < 0.01)
        let bullets = try BuiltText(#require(document.block(id: built.ids["bullets"] ?? "")))
        #expect(try abs(#require(bullets.paragraph(at: "Nested bullet")).firstLineHeadIndent - 22 * scale) < 0.01)
    }

    @Test func editorialBodyIsNewYork() async throws {
        let built = CoreBlocksPage.make()
        let document = try await RenderService().build(firstPage: built.page, context: RenderContext(style: .editorial), extensions: .core)
        let body = try BuiltText(#require(document.block(id: built.ids["inlines"] ?? "")))
        let font = try #require(body.font(at: "Body with"))
        #expect(font.fontName.contains("NewYork"))
        #expect(font.pointSize == 16)
        #expect(body.paragraph(at: "Body with")?.minimumLineHeight == 26)
        #expect(try #require(body.font(at: "inline code")).isMonospaced)
    }

    // MARK: Determinism and cache

    @Test func theSameInputBuildsAnIdenticalDocument() async throws {
        let page = try CoreFixtures.page(CoreFixtures.readerElementsPage)
        let one = try await RenderService().build(firstPage: page, context: .standard, extensions: .core)
        let two = try await RenderService().build(firstPage: page, context: .standard, extensions: .core)
        #expect(one == two)
        #expect(one.livingReferenceOverlays == two.livingReferenceOverlays)
        #expect(try NSAttributedString(one.blocks[3].text, including: \.plumb) == NSAttributedString(two.blocks[3].text, including: \.plumb))
    }

    @Test func theCacheKeepsTheTwentyFourMostRecentlyUsed() async throws {
        let built = CoreBlocksPage.make()
        let service = RenderService()
        let pages = (0 ..< 25).map { index in built.tree.page(built.page.blocks, snapshotID: "s_\(index)") }
        for page in pages.prefix(24) {
            _ = try await service.build(firstPage: page, context: .standard, extensions: .core)
        }
        #expect(await service.cachedKeys.count == RenderService.defaultCapacity)
        // Touch the oldest so the second oldest is evicted next.
        #expect(await service.cachedDocument(id: RenderDocument.ID(page: pages[0]), context: .standard) != nil)
        _ = try await service.build(firstPage: pages[24], context: .standard, extensions: .core)
        let keys = await service.cachedKeys
        #expect(keys.count == 24)
        #expect(!keys.contains { $0.id.snapshotID == "s_1" }, "the least recently used is evicted")
        #expect(keys.contains { $0.id.snapshotID == "s_0" })
        #expect(keys.last?.id.snapshotID == "s_24")
    }

    @Test func theContextIsPartOfTheKey() async throws {
        let built = CoreBlocksPage.make()
        let service = RenderService()
        let small = try await service.build(firstPage: built.page, context: RenderContext(baseSize: 13), extensions: .core)
        let large = try await service.build(firstPage: built.page, context: RenderContext(baseSize: 21), extensions: .core)
        #expect(small != large)
        #expect(await service.cachedKeys.count == 2)
        let titled = try await service.build(firstPage: built.page, context: RenderContext(baseSize: 13, documentTitle: "Core blocks"), extensions: .core)
        #expect(titled != small)
        #expect(await service.cachedKeys.count == 3)
    }

    @Test func cacheEvictionOrder() {
        var cache = RenderDocumentCache(capacity: 2)
        let built = CoreBlocksPage.make()
        let documents = (0 ..< 3).compactMap { index in
            try? RenderDocument(firstPage: built.tree.page([], snapshotID: "s_\(index)"), blocks: [])
        }
        let keys = documents.map { RenderDocumentCache.Key(id: $0.id, context: .standard) }
        cache.insert(documents[0], for: keys[0])
        cache.insert(documents[1], for: keys[1])
        #expect(cache.document(for: keys[0]) != nil)
        cache.insert(documents[2], for: keys[2])
        #expect(cache.order == [keys[0], keys[2]])
        #expect(!cache.contains(keys[1]))
    }

    // MARK: Build time

    @Test func buildTimeOfAFiveThousandLineTree() async throws {
        var tree = SyntheticTree()
        var blocks: [RenderBlock] = []
        while tree.source.reduce(into: 0, { count, character in count += character == "\n" ? 1 : 0 }) < 5000 {
            let section = blocks.count / 40
            blocks.append(tree.heading(2, "Section \(section) heading", anchor: "section-\(section)-\(blocks.count)"))
            for _ in 0 ..< 6 {
                blocks.append(tree.paragraph { t in
                    [t.text("A body line with "), t.emphasis("emphasis"), t.text(", "), t.code("code"), t.text(" and a "),
                     t.link("link", target: "docs/guide.md", status: .ok), t.text(" that wraps the measure once or twice."), t.softBreak(),
                     t.text("A second line in the same paragraph.")]
                })
            }
            blocks.append(tree.list([.init(text: "An item"), .init(task: .done, text: "A done task", children: [.init(text: "A nested item")])]))
        }
        let page = tree.page(blocks)
        let clock = ContinuousClock()
        let start = clock.now
        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: .core)
        let elapsed = clock.now - start
        #expect(document.blocks.count == blocks.count)
        // Where the time goes: the tree walk into runs, then RenderDocument's source map over those runs.
        let walkStart = clock.now
        let built = try RenderTreeBuilder(sheet: RenderStyleSheet(context: .standard), extensions: .core, anchors: AnchorTable([])).blocks(for: page)
        let walk = clock.now - walkStart
        let mapStart = clock.now
        _ = try RenderDocument(firstPage: page, blocks: built)
        let map = clock.now - mapStart
        print(
            "RenderService: tree walk \(walk.formatted(.units(allowed: [.milliseconds], fractionalPart: .show(length: 1)))), source map \(map.formatted(.units(allowed: [.milliseconds], fractionalPart: .show(length: 1))))"
        )
        // The budget (first paint <= 150 ms) is asserted by the TextKit view's performance test (m6b-05).
        print(
            "RenderService: built \(blocks.count) blocks (\(tree.source.utf8.count) bytes, 5,000+ lines) in \(elapsed.formatted(.units(allowed: [.milliseconds], fractionalPart: .show(length: 1))))"
        )
    }
}
