import AppKit
import Foundation
import PlumbClient
@testable import PlumbRender
import Testing

/// qa-07a2: what a reader notices about tables, code and find (design/quality-audit.md ENG-02, 03, 07, 09, 20, RDR-10).
@MainActor
@Suite("Reader engine: tables, copy, find (qa-07a2)")
struct ReaderEngineTextTests {
    // MARK: RDR-10

    @Test func aClaimNotCheckedYetStaysWhenAIIsOffUnlessAIMadeIt() {
        let off = GutterAIFilter(aiEnabled: false)
        let deterministic = RenderOverlay(id: "d", state: .claim(.aiUnchecked), sourceRange: 0 ..< 1, basis: .observed)
        let hypothesis = RenderOverlay(id: "h", state: .claim(.aiUnchecked), sourceRange: 0 ..< 1, basis: .hypothesis)
        #expect(off.admits(deterministic))
        #expect(!off.admits(hypothesis))
    }

    // MARK: ENG-20

    @Test func findReadsPastTheInvisibleCodeWrapMarkers() {
        let marker = String(CodeWrap.breakCharacter)
        let installed = "call(a,\(marker)b);\(marker)next"
        let hidden = ReaderTextView.wrapMarkers(in: installed)
        #expect(hidden == [7, 11])
        let find = ReaderFindText(text: installed, tables: [], hidden: hidden)
        #expect(find.string == "call(a,b);next")
        let match = try? #require(find.matches(of: "a,b").first)
        #expect(match == NSRange(location: 5, length: 3))
        // The match covers the marker in the installed text, so the highlight spans what the reader shows.
        #expect(find.real(forVirtual: NSRange(location: 5, length: 3)) == NSRange(location: 5, length: 4))
        #expect(find.matches(of: ";next").count == 1)
        #expect(find.virtual(forReal: NSRange(location: 8, length: 1)) == NSRange(location: 7, length: 1))
    }

    @Test func theReaderFindsWrappedCodeAcrossACommaWithNoSpace() async throws {
        var tree = SyntheticTree()
        let code = tree.code(language: "go", "call(alpha,beta,gamma)\n")
        let support = CodeBlockSupport()
        var extensions = RenderExtensions(builders: [], attachmentProviders: [])
        support.install(into: &extensions)
        let document = try await RenderService().build(firstPage: tree.page([code]), context: Self.wrapping, extensions: extensions)
        let harness = TextKitHarness(size: CGSize(width: 900, height: 400), extensions: extensions)
        defer { harness.close() }
        try harness.install(document, context: Self.wrapping)
        #expect(harness.storage.string.contains(String(CodeWrap.breakCharacter)), "wrapping inserts the markers")
        #expect(harness.reader.findMatchCount(for: "alpha,beta") == 1)
    }

    // MARK: ENG-07

    private func readerWithTable(rows: [[String]] = TableFixtures.simple.rows) async throws -> TextKitHarness {
        var tree = SyntheticTree()
        let before = tree.quoteParagraph("Before the table.")
        let table = tree.table(header: TableFixtures.simple.header, rows: rows)
        let after = tree.quoteParagraph("After the table.")
        let extensions = RenderExtensions(builders: [TableExtension()], attachmentProviders: [TableAttachmentProvider(copy: { _, _ in })])
        let document = try await RenderService().build(firstPage: tree.page([before, table, after]), context: .standard, extensions: extensions)
        let harness = TextKitHarness(size: CGSize(width: 900, height: 700), extensions: extensions)
        try harness.install(document)
        return harness
    }

    @Test func copyingAcrossATableWritesItsCellsNotAPlaceholder() async throws {
        let harness = try await readerWithTable()
        defer { harness.close() }
        let view = harness.reader.nsTextView
        view.selectAll(nil)
        let board = NSPasteboard(name: NSPasteboard.Name("qa-07a2.copy.\(UUID().uuidString)"))
        defer { board.releaseGlobally() }
        #expect(view.writeSelection(to: board, types: [.string, .rtf]))
        let text = try #require(board.string(forType: .string))
        #expect(!text.contains("\u{FFFC}"))
        #expect(text.contains("Before the table."))
        #expect(text.contains("Task\tOwner\tStatus\nReader tables\tMira\tIn review"))
        #expect(text.contains("After the table."))
    }

    @Test func diagramsAndFormulasCopyAsTheirSource() {
        var tree = SyntheticTree()
        let table = tree.table(header: ["A"], rows: [["1"]])
        let descriptor = AttachmentDescriptor(kind: .table, id: table.id, placement: .block, source: .block(table), sizeHint: nil)
        let attachment = ReaderTextAttachment(descriptor: descriptor, provider: TableAttachmentProvider(copy: { _, _ in }), renderContext: .standard)
        #expect(ReaderNSTextView.copyText(of: attachment) == "A\n1")
        let text = NSMutableAttributedString(string: "x \u{FFFC} y")
        text.addAttribute(.attachment, value: attachment, range: NSRange(location: 2, length: 1))
        #expect(ReaderNSTextView.copyText(of: text) == "x A\n1 y")
    }

    // MARK: ENG-02: big tables

    private static func bigRows(_ count: Int) -> [[String]] {
        (0 ..< count).map { ["Row \($0)", "Owner \($0 % 7)", "Status \($0 % 3)"] }
    }

    @Test func aBigTableIsMeasuredOffTheMainActorAndNeverJumps() async throws {
        var tree = SyntheticTree()
        let table = tree.table(header: TableFixtures.simple.header, rows: Self.bigRows(5000))
        let provider = TableAttachmentProvider(copy: { _, _ in })
        let extensions = RenderExtensions(builders: [TableExtension()], attachmentProviders: [provider])
        let clock = ContinuousClock()
        let buildStart = clock.now
        let document = try await RenderService().build(firstPage: tree.page([table]), context: .standard, extensions: extensions)
        let buildTime = clock.now - buildStart
        let descriptor = try #require(document.blocks.first?.attachment)
        let hint = try #require(descriptor.sizeHint)
        // On the main actor the provider only picks up the build's layout.
        let sizeStart = clock.now
        let size = provider.size(for: descriptor, width: 10000, context: .standard)
        let sizeTime = clock.now - sizeStart
        #expect(size == hint, "the size TextKit first lays out is the final one, so nothing below the table moves")
        #expect(hint.height > 5000 * 18)
        warnIfSlow("size of a 5,000-row table on the main actor", sizeTime, budget: .milliseconds(16))
        warnIfSlow("build (measure) of a 5,000-row table off the main actor", buildTime, budget: .milliseconds(1500))
        let view = try #require(provider.makeView(for: descriptor, context: .standard) as? TableScrollView)
        #expect(view.documentView is TableRowsView)
        #expect(view.documentView?.frame.size == hint)
    }

    @Test func aBigTableInTheReaderInstallsWithoutStalling() async throws {
        let clock = ContinuousClock()
        let harness = try await readerWithTable(rows: Self.bigRows(3000))
        defer { harness.close() }
        let start = clock.now
        harness.reader.nsTextView.scroll(CGPoint(x: 0, y: 30000))
        harness.settle()
        warnIfSlow("scroll into a 3,000-row table", clock.now - start, budget: .milliseconds(50))
        let rows = TextKitHarness.descendants(of: harness.reader.nsTextView, as: TableRowsView.self)
        #expect(rows.count == 1)
        #expect(harness.reader.findMatchCount(for: "Row 2999") == 1, "find still reaches every row")
    }

    @Test func aSmallTableKeepsTheSelectableGrid() throws {
        var tree = SyntheticTree()
        let table = tree.table(header: TableFixtures.simple.header, rows: TableFixtures.simple.rows)
        let descriptor = AttachmentDescriptor(kind: .table, id: table.id, placement: .block, source: .block(table), sizeHint: nil)
        let provider = TableAttachmentProvider(copy: { _, _ in })
        let view = try #require(provider.makeView(for: descriptor, context: .standard) as? TableScrollView)
        #expect(!(view.documentView is TableRowsView))
    }

    @Test func theDrawnBodyFindsRowsCellsAndLinks() {
        var tree = SyntheticTree()
        let link = tree.link("live doc", target: "docs/live.md", status: .ok)
        let rows = Self.bigRows(250).map { $0.map { RenderTableCell(inlines: [tree.text($0)], numeric: false) } }
            + [[RenderTableCell(inlines: [link], numeric: false), RenderTableCell(inlines: [], numeric: false), RenderTableCell(inlines: [], numeric: false)]]
        let header = ["A", "B", "C"].map { RenderTableCell(inlines: [tree.text($0)], numeric: false) }
        let block = tree.table(header: header, rows: rows, alignments: [.none, .none, .none])
        guard case let .table(table) = block.data else { return }
        let model = TableModel(table)
        let layout = TableLayout(model: model, context: .standard, blockID: block.id)
        #expect(layout.rowY.count == 252)
        #expect(layout.rows(from: 0, to: 1) == 0 ..< 1)
        let middle = layout.rowY[100] + 1
        #expect(layout.rows(from: middle, to: middle + 1) == 100 ..< 101)
        #expect(layout.cell(at: CGPoint(x: layout.columnX[1] + 2, y: middle))?.column == 1)
        var followed: [LinkTarget] = []
        let view = TableRowsView(layout: layout, model: model, onCopy: { _ in }) { followed.append($0) }
        let linkRect = layout.textRect(row: 251, column: 0)
        let linkCell = layout.cells[251][0]
        #expect(TableCellText.links(in: linkCell).count == 1, "the styled cell keeps its link run: \(linkCell)")
        let hit = view.link(at: CGPoint(x: linkRect.minX + 4, y: linkRect.minY + 6))
        #expect(hit?.target.rawTarget == "docs/live.md")
        #expect(view.link(at: CGPoint(x: layout.textRect(row: 5, column: 0).minX + 4, y: layout.textRect(row: 5, column: 0).midY)) == nil)
        let scroll = TableScrollView(body: view, summary: model.accessibilitySummary, naturalSize: layout.size)
        scroll.exposeAsTable(model) { layout }
        #expect(scroll.accessibilityRole() == .table)
        #expect(scroll.accessibilityRowCount() == 252)
        #expect(scroll.accessibilityColumnCount() == 3)
    }

    // MARK: ENG-19

    @Test func voiceOverReadsATableByRowAndColumn() throws {
        var tree = SyntheticTree()
        let table = tree.table(header: TableFixtures.simple.header, rows: TableFixtures.simple.rows)
        let descriptor = AttachmentDescriptor(kind: .table, id: table.id, placement: .block, source: .block(table), sizeHint: nil)
        let provider = TableAttachmentProvider(copy: { _, _ in })
        let view = try #require(provider.makeView(for: descriptor, context: .standard) as? TableScrollView)
        view.frame = CGRect(x: 0, y: 0, width: 800, height: 300)
        #expect(view.accessibilityRole() == .table)
        #expect(view.accessibilityLabel() == "Table, 3 columns, 4 rows")
        #expect(view.accessibilityRowCount() == 4)
        let headers = try #require(view.accessibilityColumnHeaderUIElements() as? [NSAccessibilityElement])
        #expect(headers.count == 3)
        #expect(headers.first?.accessibilityRole() == .cell)
        let cell = try #require(view.accessibilityCell(forColumn: 1, row: 1) as? NSAccessibilityElement)
        #expect(cell.accessibilityLabel()?.contains("Mira") == true)
        #expect(cell.accessibilityLabel()?.contains("Owner") == true)
        #expect(cell.accessibilityColumnIndexRange() == NSRange(location: 1, length: 1))
        let rows = try #require(view.accessibilityRows() as? [NSAccessibilityElement])
        #expect(rows.count == 4)
        #expect(rows[1].accessibilityChildren()?.count == 3)
    }

    // MARK: ENG-14

    @Test func differentiateWithoutColourAddsAShapeToDiffAndTheCurrentHit() {
        let added = ReaderOverlayStyle.attributes(for: .diffHighlight(.added), differentiate: true)
        let removed = ReaderOverlayStyle.attributes(for: .diffHighlight(.removed), differentiate: true)
        let changed = ReaderOverlayStyle.attributes(for: .diffHighlight(.changed), differentiate: true)
        #expect(added?[.underlineStyle] as? Int == NSUnderlineStyle.single.rawValue)
        #expect(removed?[.strikethroughStyle] as? Int == NSUnderlineStyle.single.rawValue)
        #expect((changed?[.underlineStyle] as? Int).map { $0 & NSUnderlineStyle.patternDash.rawValue != 0 } == true)
        #expect(ReaderOverlayStyle.attributes(for: .searchHit(current: true), differentiate: true)?[.underlineStyle] != nil)
        #expect(ReaderOverlayStyle.attributes(for: .searchHit(current: false), differentiate: true)?[.underlineStyle] == nil)
        #expect(ReaderOverlayStyle.attributes(for: .diffHighlight(.added), differentiate: false)?[.underlineStyle] == nil)
    }

    @Test func tintsResolveForTheAppearanceTheyAreDrawnIn() throws {
        let tint = ReaderOverlayStyle.tint(.systemRed, 0.5)
        var light: NSColor?, dark: NSColor?
        try #require(NSAppearance(named: .aqua)).performAsCurrentDrawingAppearance { light = tint.usingColorSpace(.sRGB) }
        try #require(NSAppearance(named: .darkAqua)).performAsCurrentDrawingAppearance { dark = tint.usingColorSpace(.sRGB) }
        #expect(light?.alphaComponent == 0.5)
        #expect(light != dark)
    }

    // MARK: ENG-09

    @Test func cellLinksCarryAnAddressTheTableCanRoute() throws {
        let url = try #require(TableCellText.url(row: 3, column: 1, index: 0))
        #expect(TableCellText.parse(url)! == (3, 1, 0))
        #expect(TableCellText.parse(URL(string: "https://example.com")!) == nil)
    }

    private static var wrapping: RenderContext {
        var context = RenderContext.standard
        context.wrapCode = true
        return context
    }

    private func warnIfSlow(_ what: String, _ elapsed: Duration, budget: Duration) {
        guard elapsed > budget else { return }
        let load = ProcessInfo.processInfo.activeProcessorCount
        print("PERF-WARN qa-07a2: \(what) took \(elapsed), budget \(budget) (\(load) cores; machine load not measured)")
    }
}
