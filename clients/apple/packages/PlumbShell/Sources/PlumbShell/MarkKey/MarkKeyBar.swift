import PlumbDesign
import SwiftUI

/// "What the marks mean" (ui-02): the glyphs the page on screen draws, each followed by its meaning in plain words, on
/// one quiet line in the page header. Mounted by the header of each page; it draws nothing when the page has no marks
/// or the key is hidden (see `MarkKeyPreferences`). A line too narrow for every mark shows the first few and "N more",
/// which opens the full list with each mark's tooltip sentence. Nothing animates, so Reduce Motion needs no special
/// case; Increase Contrast darkens the words. VoiceOver reads it as one line: "Mark key: Needs a look, ...".
public struct MarkKeyBar: View {
    /// True when the key sits alone on a row (Timeline, Folder) and wants its own padding.
    private let hasOwnRow: Bool

    @Environment(\.markKeyMarks) private var marks
    @Environment(\.colorSchemeContrast) private var contrast
    @AppStorage(MarkKeyPreferences.choiceKey) private var choice = ""
    @AppStorage(MarkKeyPreferences.activeSecondsKey) private var activeSeconds = 0.0
    @State private var showsAll = false
    /// The room the line has; nil until it has been laid out once.
    @State private var room: CGFloat?
    /// The candidate rows' natural widths (see `MarkKeyLineMeasure`), for the marks they were measured with.
    @State private var measured = MarkKeyLineWidths()

    public init(hasOwnRow: Bool = false) {
        self.hasOwnRow = hasOwnRow
    }

    private var isShown: Bool {
        !marks.isEmpty && MarkKeyPreferences.isShown(choice: choice, activeSeconds: activeSeconds)
    }

    public var body: some View {
        if isShown {
            HStack(spacing: 10) {
                line
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(Text(ShellText.markKey("markkey.a11y \(marks.map(\.title).joined(separator: ", "))")))
                    .accessibilityAction(named: Text(ShellText.markKey("markkey.title"))) { showsAll = true }
                hideButton
            }
            .font(.caption)
            .popover(isPresented: $showsAll, arrowEdge: .bottom) { allMarks }
            .padding(.horizontal, hasOwnRow ? 20 : 0)
            .padding(.vertical, hasOwnRow ? 8 : 0)
        }
    }

    /// Every mark that fits, then "N more" (6, 3 or 1 marks, or the title alone when not even one fits).
    ///
    /// The line used to be a `ViewThatFits` over all five forms (pf-10b), which kept five copies of the marks and
    /// measured them again on every size pass of the window. Now one form is on screen, chosen from the room the line
    /// has and the forms' widths, which a hidden copy measures only when the marks change.
    private var line: some View {
        let counts = Self.rowCounts(marks.count)
        let widths = measured.marks == marks ? measured.widths : []
        let chosen = CategoryBar.form(room: room, rowWidths: counts.indices.map { widths.indices.contains($0) ? widths[$0] : nil })
        return Group {
            if chosen < counts.count {
                row(counts[chosen])
            } else {
                moreButton(ShellText.markKey("markkey.title"))
            }
        }
        .frame(minWidth: 0, idealWidth: widths.first ?? nil, maxWidth: .infinity, alignment: .trailing)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { room = $0 }
        .background(alignment: .topLeading) {
            MarkKeyLineMeasure(marks: marks, counts: counts, row: { row($0) }) { index, width in
                if measured.marks != marks { measured = MarkKeyLineWidths(marks: marks, widths: Array(repeating: nil, count: counts.count)) }
                if measured.widths.indices.contains(index), measured.widths[index] != width { measured.widths[index] = width }
            }
            .equatable()
        }
    }

    /// The marks each candidate row shows: all of them, then 6, 3 and 1 when there are more than that.
    static func rowCounts(_ total: Int) -> [Int] {
        [total] + [6, 3, 1].filter { $0 < total }
    }

    private func row(_ count: Int) -> some View {
        HStack(spacing: 14) {
            ForEach(marks.prefix(count)) { mark in entry(mark) }
            if count < marks.count { moreButton(ShellText.markKey("markkey.more \(marks.count - count)")) }
        }
        .fixedSize(horizontal: true, vertical: false)
    }

    private var wordsStyle: HierarchicalShapeStyle { contrast == .increased ? .primary : .secondary }

    private func entry(_ mark: PlumbMark) -> some View {
        HStack(spacing: 4) {
            mark.glyph
            Text(verbatim: mark.title).foregroundStyle(wordsStyle).lineLimit(1)
        }
        .help(Text(verbatim: mark.keyTooltip))
    }

    private func moreButton(_ title: LocalizedStringResource) -> some View {
        Button { showsAll = true } label: { Text(title).foregroundStyle(wordsStyle).lineLimit(1) }
            .buttonStyle(.plain)
            .help(Text(ShellText.markKey("markkey.more.help")))
    }

    private var hideButton: some View {
        Button(action: hide) { Text(ShellText.markKey("markkey.hide")).foregroundStyle(wordsStyle) }
            .buttonStyle(.plain)
            .fixedSize()
            .help(Text(ShellText.markKey("markkey.hide.help")))
    }

    private func hide() {
        showsAll = false
        choice = MarkKeyPreferences.hidden
        AccessibilityNotification.Announcement(ShellText.markKeyString("markkey.hidden.announce")).post()
    }

    /// The full list: each glyph, its words, and the sentence its tooltip says.
    private var allMarks: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(ShellText.markKey("markkey.title")).font(.headline).accessibilityAddTraits(.isHeader)
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    ForEach(marks) { mark in
                        HStack(alignment: .firstTextBaseline, spacing: 10) {
                            mark.glyph.frame(width: 22, alignment: .center)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(verbatim: mark.title).font(.callout.weight(.medium))
                                Text(verbatim: mark.tooltip).font(.callout).foregroundStyle(wordsStyle)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        .accessibilityElement(children: .ignore)
                        .accessibilityLabel(Text(verbatim: mark.title))
                        .accessibilityHint(Text(verbatim: mark.tooltip))
                    }
                }
            }
            .frame(maxHeight: 360)
            Divider()
            Text(ShellText.markKey("markkey.popover.footer")).font(.caption).foregroundStyle(wordsStyle)
                .fixedSize(horizontal: false, vertical: true)
            Button(action: hide) { Text(ShellText.markKey("markkey.popover.hide")) }
        }
        .padding(16)
        .frame(width: 360)
    }
}

/// What `MarkKeyLineMeasure` last reported, and for which marks.
private struct MarkKeyLineWidths {
    var marks: [PlumbMark] = []
    var widths: [CGFloat?] = []
}

/// The mark key's candidate rows, hidden, each at its natural width, reported to the bar so it can show the first that
/// fits. Equatable on the marks, so nothing else (a count, a resize) measures them again.
private struct MarkKeyLineMeasure<Row: View>: View, Equatable {
    let marks: [PlumbMark]
    let counts: [Int]
    let row: (Int) -> Row
    let report: (Int, CGFloat) -> Void

    nonisolated static func == (lhs: Self, rhs: Self) -> Bool { lhs.marks == rhs.marks && lhs.counts == rhs.counts }

    var body: some View {
        ZStack(alignment: .topLeading) {
            ForEach(counts.indices, id: \.self) { index in
                row(counts[index])
                    .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { report(index, $0) }
            }
        }
        .hidden()
        .disabled(true)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}

/// View > Show Mark Key (⌥⌘K) and Help > Show Mark Key: one toggle in both menus. Always there, so the key can be brought
/// back after it has hidden by itself or been hidden by hand. Not dimmed on a page with no marks: it says what it
/// will do from then on, and the key appears on the next page that has marks.
public struct MarkKeyMenuItems: View {
    @AppStorage(MarkKeyPreferences.choiceKey) private var choice = ""
    @AppStorage(MarkKeyPreferences.activeSecondsKey) private var activeSeconds = 0.0
    private let withShortcut: Bool

    public init(withShortcut: Bool = true) {
        self.withShortcut = withShortcut
    }

    public var body: some View {
        let toggle = Toggle(isOn: Binding(
            get: { MarkKeyPreferences.isShown(choice: choice, activeSeconds: activeSeconds) },
            set: { choice = $0 ? MarkKeyPreferences.shown : MarkKeyPreferences.hidden }
        )) { Text(ShellText.markKey("markkey.menu.show")) }
        .help(Text(ShellText.markKey("markkey.menu.help")))
        if withShortcut {
            toggle.keyboardShortcut("k", modifiers: [.command, .option])
        } else {
            toggle
        }
    }
}
