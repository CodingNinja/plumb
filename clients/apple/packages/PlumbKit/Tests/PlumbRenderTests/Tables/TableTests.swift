import AppKit
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import PlumbSnapshotSupport
import SwiftUI
import Testing

@Suite("Tables")
@MainActor
struct TableTests {
    func block(_ fixture: (header: [String], rows: [[String]]), alignments: [TableAlignment]? = nil, numeric: Set<Int> = []) -> (tree: SyntheticTree, block: RenderBlock) {
        var tree = SyntheticTree()
        let block = tree.table(header: fixture.header, rows: fixture.rows, alignments: alignments, numericColumns: numeric)
        return (tree, block)
    }

    // MARK: The extension

    @Test func theExtensionBuildsOneAttachmentLine() async throws {
        var tree = SyntheticTree()
        let before = tree.quoteParagraph("Before.")
        let table = tree.table(header: TableFixtures.simple.header, rows: TableFixtures.simple.rows)
        let after = tree.quoteParagraph("After.")
        let extensions = RenderExtensions(builders: [TableExtension()], attachmentProviders: [TableAttachmentProvider(copy: { _, _ in })])
        let document = try await RenderService().build(firstPage: tree.page([before, table, after]), context: .standard, extensions: extensions)

        #expect(document.blocks.map(\.id) == [before.id, table.id, after.id])
        let built = try #require(document.block(id: table.id))
        #expect(built.kind == .table)
        #expect(String(built.text.characters) == "\u{FFFC}\n")
        let attachment = try #require(built.attachment)
        #expect(attachment.kind == .table)
        #expect(attachment.placement == .block)
        #expect(attachment.id == table.id)
        #expect(attachment.sourceRange == table.range)
        #expect(attachment.sizeHint?.width == DS.Reader.wideMeasure)
        let run = try #require(built.text.runs.first)
        #expect(run.plumb.attachment == attachment)
        #expect(run.plumb.blockKind == .table)
        #expect(run.plumb.sourceRange == table.range)
        #expect(extensions.provider(for: .table) != nil)
        #expect(document.renderedRange(for: table.range) == built.renderedRange.lowerBound ..< built.renderedRange.lowerBound + 1)
    }

    @Test func aNonTableBlockIsRefused() throws {
        var tree = SyntheticTree()
        let paragraph = tree.quoteParagraph("Not a table.")
        #expect(throws: TableExtension.BuildError.notTable(kind: paragraph.kind.rawValue)) {
            try TableExtension().build(paragraph, context: .standard, inlines: RenderInlineBuilderStub())
        }
    }

    // MARK: The model

    @Test func columnAlignmentComesFromTheTreeNeverFromText() {
        // "120" is flagged non-numeric in column 0, "n/a" flagged numeric in column 1: the flag decides.
        var tree = SyntheticTree()
        let numeric = RenderTableCell(inlines: [tree.text("n/a")], numeric: true)
        let plainDigits = RenderTableCell(inlines: [tree.text("120")], numeric: false)
        let head = RenderTableCell(inlines: [tree.text("H")], numeric: false)
        let leftNumeric = RenderTableCell(inlines: [tree.text("7")], numeric: true)
        let source = tree.table(header: [head, head, head, head, head], rows: [[plainDigits, numeric, leftNumeric, leftNumeric, leftNumeric]], alignments: [.none, .none, .left, .center, .right])
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        let model = TableModel(table)
        #expect(model.alignment(column: 0) == .leading)
        #expect(model.alignment(column: 1) == .trailing)
        #expect(model.alignment(column: 2) == .leading)
        #expect(model.alignment(column: 3) == .center)
        #expect(model.alignment(column: 4) == .trailing)
    }

    @Test func aColumnIsNumericOnlyWhenEveryFilledCellIs() {
        var tree = SyntheticTree()
        let mixed = tree.table(header: ["A", "B"], rows: [["1", "x"], ["", "2"], ["3", "4"]], numericColumns: [0, 1])
        guard case let .table(table) = mixed.data else { Issue.record("not a table"); return }
        var model = TableModel(table)
        #expect(model.isNumeric(column: 0))
        model.rows[0][0].numeric = false
        #expect(!model.isNumeric(column: 0))
    }

    @Test func aRaggedTableStillDrawsARectangle() {
        let table = RenderTable(
            alignments: [.right],
            header: [RenderTableCell(inlines: [], numeric: false)],
            rows: [RenderTableRow(cells: []), RenderTableRow(cells: [RenderTableCell(inlines: [], numeric: false), RenderTableCell(inlines: [], numeric: false), RenderTableCell(inlines: [], numeric: false)])]
        )
        let model = TableModel(table)
        #expect(model.columnCount == 3)
        #expect(model.rows.allSatisfy { $0.count == 3 })
        #expect(model.alignments.count == 3)
    }

    // MARK: Copying

    @Test func copyAsMarkdownRebuildsTheTableWithItsAlignments() {
        let (_, source) = block(TableFixtures.numeric, alignments: [.left, .right, .center, .none], numeric: [1, 2])
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        #expect(TableModel(table).markdownSource == """
        | Run | Blocks | Build ms | Share |
        | :--- | ---: | :---: | --- |
        | Short | 120 | 42.5 | 3% |
        | Long | 1,672 | 331.0 | 12% |
        | Huge | 20,400 | 1,204.25 | 100% |
        """)
    }

    @Test func copyAsMarkdownKeepsInlineMarkupAndEscapesPipes() {
        var tree = SyntheticTree()
        let cell = RenderTableCell(inlines: [tree.strong("bold"), tree.text(" a|b "), tree.code("x|y"), tree.link("docs", target: "docs/a.md", status: .ok)], numeric: false)
        let source = tree.table(header: [RenderTableCell(inlines: [tree.text("H")], numeric: false)], rows: [[cell]], alignments: [.none])
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        #expect(TableModel(table).markdownSource.hasSuffix("| **bold** a\\|b `x\\|y`[docs](docs/a.md) |"))
    }

    @Test func copyAsTSVHasOneLinePerRowAndKeepsEveryColumn() {
        var tree = SyntheticTree()
        let source = tree.table(header: ["A", "B"], rows: [["one\ttwo", ""], ["3", "4"]])
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        #expect(TableModel(table).tsv == "A\tB\none two\t\n3\t4")
    }

    @Test func theProviderCopiesTheChosenForm() throws {
        let (_, source) = block(TableFixtures.simple)
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        let model = TableModel(table)
        var copied: [(String, TableCopyKind)] = []
        let provider = TableAttachmentProvider(copy: { copied.append(($0, $1)) })
        let action = provider.copyAction(for: model)
        action(.markdown)
        action(.tsv)
        #expect(copied.map(\.1) == [.markdown, .tsv])
        #expect(copied[0].0 == model.markdownSource)
        #expect(copied[1].0 == model.tsv)
        #expect(copied[1].0.hasPrefix("Task\tOwner\tStatus\nReader tables\tMira\tIn review"))
    }

    // MARK: Cell text

    @Test func numericCellsGetTabularDigitsAndHeadersAreSemiboldSecondary() throws {
        let (_, source) = block(TableFixtures.numeric, numeric: [1])
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        let model = TableModel(table)
        let styler = TableCellStyler(context: .standard, blockID: source.id)
        func font(_ text: AttributedString) throws -> NSFont {
            let ns = try NSAttributedString(text, including: \.appKit)
            return try #require(ns.attribute(.font, at: 0, effectiveRange: nil) as? NSFont)
        }
        let numeric = try font(styler.text(model.rows[1][1], header: false, numeric: true))
        let plain = try font(styler.text(model.rows[1][0], header: false, numeric: false))
        #expect(numeric.pointSize == 13)
        #expect(numeric.fontDescriptor.object(forKey: .featureSettings) != nil)
        #expect(plain.fontDescriptor.object(forKey: .featureSettings) == nil)
        let header = styler.text(model.header[1], header: true, numeric: false)
        let ns = try NSAttributedString(header, including: \.appKit)
        let headerFont = try #require(ns.attribute(.font, at: 0, effectiveRange: nil) as? NSFont)
        #expect(headerFont.pointSize == 13)
        #expect(NSFontManager.shared.weight(of: headerFont) >= 8)
        #expect(ns.attribute(.foregroundColor, at: 0, effectiveRange: nil) as? NSColor == DSPlatformColor.ds.labelSecondary)
    }

    // MARK: Size

    @Test func aNarrowTableIsAsWideAsItsGridAndAWideOneIsCappedForScrolling() throws {
        let provider = TableAttachmentProvider(copy: { _, _ in })
        let narrow = descriptor(TableFixtures.simple)
        let narrowSize = provider.size(for: narrow, width: DS.Reader.wideMeasure, context: .standard)
        #expect(narrowSize.width > 100 && narrowSize.width < DS.Reader.wideMeasure)
        #expect(narrowSize.height > 4 * 34)

        let wide = descriptor(TableFixtures.wide())
        let wideSize = provider.size(for: wide, width: DS.Reader.wideMeasure, context: .standard)
        #expect(wideSize.width == DS.Reader.wideMeasure)
        // The grid itself is wider than the measure (so the view scrolls), at the same height at any offered width.
        let narrower = provider.size(for: wide, width: 400, context: .standard)
        #expect(narrower.width == 400)
        #expect(narrower.height == wideSize.height)
        // One header line, hairlines, and 8pt padding top and bottom of 18pt lines.
        #expect(abs(wideSize.height - (4 * (18 + 16) + 1 + 2 * DS.Metric.hairline)) < 24)
    }

    // MARK: Accessibility

    @Test func accessibilityNamesTheTableItsHeadersAndEveryCell() throws {
        let (_, source) = block(TableFixtures.simple)
        guard case let .table(table) = source.data else { Issue.record("not a table"); return }
        let model = TableModel(table)
        #expect(model.accessibilitySummary == "Table, 3 columns, 4 rows")
        #expect(model.accessibilityHeaderLabel(column: 1) == "Owner, column header, column 2")
        #expect(model.accessibilityLabel(row: 0, column: 2) == "Status, row 2: In review")
        var empty = model
        empty.rows[0][2] = TableModel.Cell(nil)
        #expect(empty.accessibilityLabel(row: 0, column: 2) == "Status, row 2: empty")
    }

    // MARK: Helpers

    func descriptor(_ fixture: (header: [String], rows: [[String]])) -> AttachmentDescriptor {
        let (_, source) = block(fixture)
        return AttachmentDescriptor(kind: .table, id: source.id, placement: .block, source: .block(source))
    }
}

/// An InlineBuilding that is never asked: the table extension reads cells itself.
struct RenderInlineBuilderStub: InlineBuilding {
    func attributedString(for _: [RenderInline], context _: RenderContext) -> AttributedString { AttributedString() }
}

// MARK: Scrolling and scale (qa-07a)

@MainActor
@Suite("Table scrolling and scale")
struct TableScrollTests {
    @Test func theTableScrollsSidewaysOnlyWhenTheGridIsWiderThanTheView() throws {
        func scroller(_ fixture: (header: [String], rows: [[String]]), width: CGFloat) throws -> TableScrollView {
            var tree = SyntheticTree()
            let source = tree.table(header: fixture.header, rows: fixture.rows)
            let descriptor = AttachmentDescriptor(kind: .table, id: source.id, placement: .block, source: .block(source))
            let provider = TableAttachmentProvider(copy: { _, _ in })
            let size = provider.size(for: descriptor, width: width, context: .standard)
            let view = try #require(provider.makeView(for: descriptor, context: .standard) as? TableScrollView)
            view.frame = CGRect(origin: .zero, size: size)
            view.layoutSubtreeIfNeeded()
            return view
        }
        #expect(try scroller(TableFixtures.wide(), width: 560).overflows)
        #expect(try !scroller(TableFixtures.simple, width: 560).overflows)
        #expect(try scroller(TableFixtures.wide(), width: 560).accessibilityLabel() == "Table, 9 columns, 4 rows")
    }

    /// 2,000 rows: the column facts are worked out once, so asking for every cell's alignment is linear. Timing only
    /// warns (PO rule); the figures print for the performance pass.
    @Test func aBigTableResolvesItsColumnsOnceNotPerCell() {
        let rows = 2000, columns = 6
        var tree = SyntheticTree()
        let header = (0 ..< columns).map { "Column \($0)" }
        let body = (0 ..< rows).map { row in (0 ..< columns).map { "\(row * $0)" } }
        let block = tree.table(header: header, rows: body, numericColumns: [1, 2, 3])
        guard case let .table(table) = block.data else { Issue.record("not a table"); return }

        let clock = ContinuousClock()
        var model: TableModel?
        let build = clock.measure { model = TableModel(table) }
        var trailing = 0
        let ask = clock.measure {
            for _ in 0 ..< rows {
                for column in 0 ..< columns where model?.alignment(column: column) == .trailing || model?.isNumeric(column: column) == true { trailing += 1 }
            }
        }
        #expect(trailing == rows * 3)
        func ms(_ duration: Duration) -> Double { Double(duration.components.seconds) * 1000 + Double(duration.components.attoseconds) / 1e15 }
        print("table 2000x6: build \(ms(build)) ms, alignment+numeric for every cell \(ms(ask)) ms (load \(PerfWarn.loadAverage()))")
        PerfWarn.check("table.2000-rows.column-facts", measured: ms(build) + ms(ask), budget: 100)
    }
}
