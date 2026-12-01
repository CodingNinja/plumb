import PlumbClient
@testable import PlumbRender

extension SyntheticTree {
    /// A GFM table over the synthetic source. `numeric` marks cells (by body row, column) the daemon flags numeric.
    mutating func table(
        header: [String],
        rows: [[String]],
        alignments: [TableAlignment]? = nil,
        numericColumns: Set<Int> = []
    ) -> RenderBlock {
        let start = here
        func cells(_ texts: [String], body: Bool) -> [RenderTableCell] {
            var out: [RenderTableCell] = []
            markup("| ")
            for (column, text) in texts.enumerated() {
                out.append(RenderTableCell(inlines: text.isEmpty ? [] : [self.text(text)], numeric: body && numericColumns.contains(column) && !text.isEmpty))
                markup(" | ")
            }
            markup("\n")
            return out
        }
        let head = cells(header, body: false)
        markup("| " + header.map { _ in "---" }.joined(separator: " | ") + " |\n")
        let body = rows.map { RenderTableRow(cells: cells($0, body: true)) }
        let range = span(from: start)
        markup("\n")
        let table = RenderTable(alignments: alignments ?? header.map { _ in .none }, header: head, rows: body)
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .table(table))
    }

    /// A block whose cell holds the given inlines (for emphasis, code and links inside cells).
    mutating func table(header: [RenderTableCell], rows: [[RenderTableCell]], alignments: [TableAlignment]) -> RenderBlock {
        let start = here
        markup("| table |\n\n")
        let range = span(from: start)
        let table = RenderTable(alignments: alignments, header: header, rows: rows.map { RenderTableRow(cells: $0) })
        return RenderBlock(id: id(), range: range, sectionPath: [], data: .table(table))
    }
}

enum TableFixtures {
    static let simple: (header: [String], rows: [[String]]) = (
        ["Task", "Owner", "Status"],
        [["Reader tables", "Mira", "In review"], ["Mermaid cache", "Jon", "Done"], ["Footnotes", "Mira", "Planned"]]
    )

    static let numeric: (header: [String], rows: [[String]]) = (
        ["Run", "Blocks", "Build ms", "Share"],
        [["Short", "120", "42.5", "3%"], ["Long", "1,672", "331.0", "12%"], ["Huge", "20,400", "1,204.25", "100%"]]
    )

    static func wide() -> (header: [String], rows: [[String]]) {
        let header = (1 ... 9).map { "Column \($0)" }
        let rows = (1 ... 3).map { row in (1 ... 9).map { "Row \(row) cell \($0) with some text" } }
        return (header, rows)
    }
}
