import AppKit
import PlumbDesign
import SwiftUI

/// The narrow column: Mail's message list for a collection. A native `List` with selection, so highlight, focus ring,
/// ↑↓ and VoiceOver come from the system. It has no title of its own (the breadcrumb says where you are), and its top
/// line says why the rows are what they are (section 8), never replacing them.
///
/// Click or ↑↓ shows that item in the detail at once (`pick`). Home and End select the first and last, typing a name
/// selects the first row that starts with it, → moves into the detail and ⇧Tab returns.
struct DrillColumn<Row: DrillRowContent>: View {
    let collection: DrillCollection
    let rows: [Row]
    /// The key of the open item (`drill.item`), nil when it is not in the list.
    let selection: String?
    let state: DrillListState
    let rowHeight: CGFloat
    /// Raised by the container when focus should go to the selected row (after going in).
    let focusToken: Int
    /// Notes the column's scroll position (a reference, so scrolling never redraws the screen).
    let scrollBox: DrillScrollBox
    let pick: (String) -> Void
    /// The page's context menu for a row (nil: none), and a hidden view behind the row for a popover to point at
    /// (Change Icon…). Both are the page's; the column only places them.
    var rowMenu: ((Row) -> AnyView)?
    var rowAnchor: ((Row) -> AnyView)?

    @FocusState private var focused: Bool
    @Environment(\.dsAppearance) private var appearance
    @State private var typed = ""
    @State private var lastTyped = Date.distantPast

    private var binding: Binding<String?> {
        Binding(get: { selection }, set: { new in
            if let new, new != selection { pick(new) }
        })
    }

    var body: some View {
        VStack(spacing: 0) {
            if !isReady {
                DrillStateLine(collection: collection, state: state)
                Divider()
            }
            ScrollViewReader { proxy in
                List(selection: binding) {
                    ForEach(rows, id: \.key) { row in
                        DrillRow(row: row, collection: collection, isSelected: row.key == selection, height: rowHeight)
                            .background { if let rowAnchor { rowAnchor(row) } }
                            .contextMenu { if let rowMenu { rowMenu(row) } }
                            .tag(row.key)
                            .listRowInsets(EdgeInsets(top: 0, leading: DrillMetrics.rowInset, bottom: 0, trailing: DrillMetrics.rowInset))
                            .listRowSeparator(.hidden)
                    }
                }
                .listStyle(.plain)
                .environment(\.defaultMinListRowHeight, rowHeight)
                .contentMargins(.vertical, DrillMetrics.listInset, for: .scrollContent)
                .scrollContentBackground(.hidden)
                .focused($focused)
                .onScrollGeometryChange(for: CGFloat.self) { $0.contentOffset.y } action: { _, new in scrollBox.offset = new }
                .onAppear {
                    if let selection { proxy.scrollTo(selection, anchor: .center) }
                }
                .onChange(of: selection) { _, new in
                    if let new { proxy.scrollTo(new) }
                }
                .onChange(of: focusToken) { focused = true }
                .onKeyPress(.rightArrow) {
                    NSApp.keyWindow?.selectNextKeyView(nil)
                    return .handled
                }
                .onKeyPress(.home) { select(index: 0, proxy) }
                .onKeyPress(.end) { select(index: rows.count - 1, proxy) }
                .onKeyPress(characters: .alphanumerics, phases: .down) { press in typeSelect(press.characters, proxy) }
            }
        }
        .background {
            if appearance.reduceTransparency {
                Color.ds.bgRaised
            } else {
                Rectangle().fill(.regularMaterial)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(DrillText.columnLabel(collection, count: rows.count)))
    }

    private var isReady: Bool {
        if case .ready = state { return true }
        return false
    }

    private func select(index: Int, _ proxy: ScrollViewProxy) -> KeyPress.Result {
        guard rows.indices.contains(index) else { return .ignored }
        pick(rows[index].key)
        proxy.scrollTo(rows[index].key)
        return .handled
    }

    /// Type-select: letters typed within a second of each other build a prefix, and the first row starting with it is
    /// picked. No timer: the time since the last key decides whether it starts over.
    private func typeSelect(_ characters: String, _ proxy: ScrollViewProxy) -> KeyPress.Result {
        let now = Date()
        typed = now.timeIntervalSince(lastTyped) > 1 ? characters : typed + characters
        lastTyped = now
        guard let match = rows.first(where: { $0.title.localizedCaseInsensitiveHasPrefix(typed) }) else { return .handled }
        pick(match.key)
        proxy.scrollTo(match.key)
        return .handled
    }
}

/// The column's scroll offset, read by the flight when it goes back. A plain reference: nothing observes it.
@MainActor final class DrillScrollBox {
    var offset: CGFloat = 0
}

extension String {
    fileprivate func localizedCaseInsensitiveHasPrefix(_ prefix: String) -> Bool {
        range(of: prefix, options: [.anchored, .caseInsensitive, .diacriticInsensitive], locale: .current) != nil
    }
}

/// The top line above the rows: what the list is doing and the next step, in the words of the shared states.
struct DrillStateLine: View {
    let collection: DrillCollection
    let state: DrillListState

    var body: some View {
        Group {
            switch state {
            case .ready:
                EmptyView()
            case .loading:
                HStack(spacing: DS.Space.s) {
                    ProgressView().controlSize(.small)
                    Text(DrillText.loading(collection))
                }
            case let .stillReading(progress):
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(DrillText.reading(collection))
                    if let progress {
                        ProgressView(value: min(max(progress, 0), 1)).accessibilityLabel(Text(DrillText.readingProgress))
                    } else {
                        ProgressView().controlSize(.small).accessibilityLabel(Text(DrillText.readingProgress))
                    }
                }
            case let .failed(retry):
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(DrillText.failed(collection))
                    Button(action: retry) { Text(DrillText.retry) }
                        .buttonStyle(.link).help(Text(DrillText.retryHelp))
                }
            case let .offline(reconnect):
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    Text(DrillText.offline)
                    Button(action: reconnect) { Text(DrillText.reconnect) }
                        .buttonStyle(.link).help(Text(DrillText.reconnectHelp))
                }
            case let .filtered(shown, total, showAll):
                HStack(spacing: DS.Space.xs) {
                    Text(DrillText.filtered(shown: shown, total: total))
                    Text(verbatim: "·").accessibilityHidden(true)
                    Button(action: showAll) { Text(DrillText.showAll) }
                        .buttonStyle(.link).help(Text(DrillText.showAllHelp(collection)))
                }
            }
        }
        .font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, DS.Space.m).padding(.vertical, DS.Space.s)
        .accessibilityElement(children: .combine)
    }
}

/// The edge between the column and the page: a hairline with a wider grip to drag. VoiceOver adjusts it up and down.
struct DrillColumnDivider: View {
    @Binding var width: CGFloat
    let range: ClosedRange<CGFloat>
    @State private var startWidth: CGFloat?

    private func set(_ value: CGFloat) { width = min(max(value, range.lowerBound), range.upperBound) }

    var body: some View {
        Rectangle().fill(Color.ds.separator).frame(width: 1)
            .overlay {
                Color.clear.frame(width: DS.Space.s).contentShape(Rectangle())
                    .pointerStyle(.columnResize)
                    .help(Text(DrillText.dividerHelp))
                    .gesture(
                        DragGesture(minimumDistance: 1, coordinateSpace: .global)
                            .onChanged { drag in
                                let start = startWidth ?? width
                                startWidth = start
                                set(start + drag.translation.width)
                            }
                            .onEnded { _ in startWidth = nil }
                    )
            }
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(DrillText.dividerLabel))
            .accessibilityHint(Text(DrillText.dividerHint))
            .accessibilityValue(Text(Int(width), format: .number))
            .accessibilityAdjustableAction { direction in
                switch direction {
                case .increment: set(width + 20)
                case .decrement: set(width - 20)
                @unknown default: break
                }
            }
    }
}
