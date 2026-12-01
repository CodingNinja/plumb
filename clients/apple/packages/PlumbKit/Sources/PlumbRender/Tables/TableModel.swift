import Foundation
import PlumbClient

/// The table of a render-tree `table` node, normalised for drawing and copying (APP_DESIGN §5.3.2, §10.3). It reads
/// only what the tree carries: column alignments and the daemon's per-cell `numeric` flag decide the alignment of a
/// column, never the cell text.
struct TableModel: Sendable, Hashable {
    struct Cell: Sendable, Hashable {
        var inlines: [RenderInline]
        var numeric: Bool
        /// What the cell reads as (copy as TSV, accessibility).
        var plain: String
        /// The cell as Markdown source (copy as Markdown).
        var markdown: String

        init(_ cell: RenderTableCell?) {
            inlines = cell?.inlines ?? []
            numeric = cell?.numeric ?? false
            plain = inlines.plainText
            markdown = inlines.markdown
        }
    }

    /// How a column's cells line up.
    enum ColumnAlignment: Sendable, Hashable {
        case leading
        case center
        case trailing
    }

    var alignments: [TableAlignment] { didSet { resolveColumns() } }
    var header: [Cell]
    var rows: [[Cell]] { didSet { resolveColumns() } }

    /// Per column, worked out once when the table is built (ENG-02): the cell views ask for it for every cell, and
    /// scanning the rows each time made a table O(rows² × columns) on the main thread.
    private var numericColumns: [Bool] = []
    private var resolvedAlignments: [ColumnAlignment] = []

    var columnCount: Int { header.count }

    /// Short rows are padded with empty cells and the column count is the widest of the header, the alignments and
    /// the rows, so a ragged tree still draws a rectangle.
    init(_ table: RenderTable) {
        let columns = max(table.header.count, table.alignments.count, table.rows.map(\.cells.count).max() ?? 0)
        func padded(_ cells: [RenderTableCell]) -> [Cell] {
            (0 ..< columns).map { Cell($0 < cells.count ? cells[$0] : nil) }
        }
        header = padded(table.header)
        rows = table.rows.map { padded($0.cells) }
        alignments = (0 ..< columns).map { $0 < table.alignments.count ? table.alignments[$0] : .none }
        resolveColumns()
    }

    /// One pass over the body: a column is numeric when it has a filled cell and every filled cell is flagged numeric.
    private mutating func resolveColumns() {
        var filled = [Bool](repeating: false, count: header.count)
        var allNumeric = [Bool](repeating: true, count: header.count)
        for row in rows {
            for (column, cell) in row.enumerated() where column < allNumeric.count && !cell.inlines.isEmpty {
                filled[column] = true
                if !cell.numeric { allNumeric[column] = false }
            }
        }
        numericColumns = (0 ..< header.count).map { filled[$0] && allNumeric[$0] }
        resolvedAlignments = (0 ..< header.count).map { column in
            switch column < alignments.count ? alignments[column] : .none {
            case .right: .trailing
            case .center: .center
            case .left: .leading
            default: numericColumns[column] ? .trailing : .leading
            }
        }
    }

    /// A column the daemon flags as numeric in every non-empty body cell (and at least one).
    func isNumeric(column: Int) -> Bool {
        numericColumns[column]
    }

    /// The column's alignment: an explicit `left`, `center` or `right` wins; otherwise numeric columns are right
    /// aligned and the rest leading.
    func alignment(column: Int) -> ColumnAlignment {
        resolvedAlignments[column]
    }

    // MARK: Copying

    /// The table as GFM Markdown source: header, delimiter row with the column alignments, body rows.
    var markdownSource: String {
        func line(_ cells: [String]) -> String {
            "| " + cells.joined(separator: " | ") + " |"
        }
        let delimiter = alignments.map { alignment -> String in
            switch alignment {
            case .left: ":---"
            case .right: "---:"
            case .center: ":---:"
            default: "---"
            }
        }
        var lines = [line(header.map(\.markdown)), line(delimiter)]
        lines += rows.map { line($0.map(\.markdown)) }
        return lines.joined(separator: "\n")
    }

    /// The table as tab-separated values: one line per row, header first. Tabs and line breaks inside a cell
    /// become spaces, so every row keeps its column count.
    var tsv: String {
        func clean(_ text: String) -> String {
            String(text.map { $0 == "\t" || $0.isNewline ? " " : $0 })
        }
        return ([header] + rows).map { $0.map { clean($0.plain) }.joined(separator: "\t") }.joined(separator: "\n")
    }

    // MARK: Accessibility

    /// "Table, 3 columns, 5 rows" (the header row counts as a row).
    var accessibilitySummary: String {
        String(localized: "table.summary \(columnCount) \(rows.count + 1)", table: "Tables", bundle: .module)
    }

    /// The label of a body cell: its column header, its row, then its text, so one cell reads on its own.
    func accessibilityLabel(row: Int, column: Int) -> String {
        let text = rows[row][column].plain
        let name = header[column].plain
        let value = text.isEmpty ? String(localized: "table.emptyCell", table: "Tables", bundle: .module) : text
        return String(localized: "table.cell \(name) \(row + 2) \(value)", table: "Tables", bundle: .module)
    }

    /// The label of a header cell.
    func accessibilityHeaderLabel(column: Int) -> String {
        String(localized: "table.columnHeader \(header[column].plain) \(column + 1)", table: "Tables", bundle: .module)
    }
}

extension [RenderInline] {
    /// The inlines as Markdown source, rebuilt from the tree (the tree holds no source text, only ranges). `|` is
    /// escaped because the result sits in a table cell, and breaks become `<br>`.
    var markdown: String {
        var out = ""
        for inline in self {
            switch inline.data {
            case let .text(text): out += text.text.replacingOccurrences(of: "|", with: "\\|")
            case let .emphasis(span): out += "*" + span.children.markdown + "*"
            case let .strong(span): out += "**" + span.children.markdown + "**"
            case let .strikethrough(span): out += "~~" + span.children.markdown + "~~"
            case let .code(code): out += "`" + code.text.replacingOccurrences(of: "|", with: "\\|") + "`"
            case let .link(link): out += "[" + link.children.markdown + "](" + link.rawTarget + ")"
            case let .wikilink(wikilink): out += "[[" + wikilink.rawTarget + "]]"
            case let .mention(mention): out += mention.text
            case .softBreak: out += " "
            case .hardBreak: out += "<br>"
            case let .htmlInline(html): out += html.children.markdown
            case let .image(image): out += "![" + image.alt + "](" + image.rawSrc + ")"
            case let .footnoteRef(reference): out += "[^" + reference.label + "]"
            case let .math(math): out += "$" + math.tex + "$"
            case let .htmlRaw(html): out += html.source
            case .unknown: break
            }
        }
        return out
    }
}
