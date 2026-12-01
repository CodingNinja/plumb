#if os(macOS)
    import AppKit
    import PlumbDesign
    import SwiftUI

    /// The table's grid, at its natural width: header row in Semibold label.secondary under a 1pt separator.strong
    /// rule, hairlines between rows, 8/12 cell padding, no zebra (APP_DESIGN §5.3.2). Numeric columns are right
    /// aligned with tabular digits, from the model, never from the cell text.
    struct TableGrid: View {
        let model: TableModel
        let styler: TableCellStyler
        /// A link in a cell was clicked: row (-1 for the header), column, and which link of the cell.
        var onLink: ((Int, Int, Int) -> Void)?

        var body: some View {
            Grid(alignment: .leading, horizontalSpacing: 0, verticalSpacing: 0) {
                GridRow {
                    ForEach(0 ..< model.columnCount, id: \.self) { column in
                        cell(model.header[column], row: -1, column: column)
                            .accessibilityLabel(model.accessibilityHeaderLabel(column: column))
                            .accessibilityAddTraits(.isHeader)
                    }
                }
                Color.ds.separatorStrong.frame(height: TableMetrics.headerRule)
                ForEach(0 ..< model.rows.count, id: \.self) { row in
                    GridRow {
                        ForEach(0 ..< model.columnCount, id: \.self) { column in
                            cell(model.rows[row][column], row: row, column: column)
                                .accessibilityLabel(model.accessibilityLabel(row: row, column: column))
                        }
                    }
                    if row < model.rows.count - 1 {
                        Color.ds.separator.frame(height: DS.Metric.hairline)
                    }
                }
            }
            .fixedSize()
            // Cell text can be selected and copied, as in Notes (audit ENG-09).
            .textSelection(.enabled)
            .environment(\.openURL, OpenURLAction { url in
                guard let link = TableCellText.parse(url) else { return .systemAction }
                onLink?(link.row, link.column, link.index)
                return .handled
            })
        }

        private func cell(_ cell: TableModel.Cell, row: Int, column: Int) -> some View {
            let header = row < 0
            let alignment = model.alignment(column: column)
            let numeric = !header && model.isNumeric(column: column)
            return Text(styler.text(cell, header: header, numeric: numeric, row: row, column: column))
                .multilineTextAlignment(alignment.textAlignment)
                .lineSpacing(styler.lineSpacing)
                .frame(maxWidth: TableMetrics.maxCellWidth, minHeight: styler.lineHeight, alignment: alignment.frameAlignment)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.vertical, TableMetrics.verticalPadding)
                .padding(.horizontal, TableMetrics.horizontalPadding)
                .frame(maxWidth: .infinity, alignment: alignment.frameAlignment)
        }
    }

    /// What the table's scroll view holds: the grid and a context menu that copies the table as Markdown or as TSV.
    /// The horizontal scrolling is `TableScrollView`'s (an AppKit scroll view, so the reader can route vertical and
    /// diagonal gestures to the page; SwiftUI's `ScrollView` swallowed them: audit ENG-01).
    struct TableContent: View {
        let model: TableModel
        let styler: TableCellStyler
        let onCopy: (TableCopyKind) -> Void
        var onLink: ((Int, Int, Int) -> Void)?

        var body: some View {
            TableGrid(model: model, styler: styler, onLink: onLink)
                .contextMenu {
                    Button(String(localized: "table.copyMarkdown", table: "Tables", bundle: .module)) { onCopy(.markdown) }
                    Button(String(localized: "table.copyTSV", table: "Tables", bundle: .module)) { onCopy(.tsv) }
                }
        }
    }

    extension TableModel.ColumnAlignment {
        var frameAlignment: Alignment {
            switch self {
            case .leading: .leading
            case .center: .center
            case .trailing: .trailing
            }
        }

        var textAlignment: TextAlignment {
            switch self {
            case .leading: .leading
            case .center: .center
            case .trailing: .trailing
            }
        }
    }
#endif
