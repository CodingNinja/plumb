import SwiftUI

/// One category of a `CategoryBar`: Mail's Primary, Transactions, Updates.
public struct CategoryItem: Identifiable, Hashable, Sendable {
    public let id: String
    /// Shown beside the symbol while selected; the accessibility label and tooltip otherwise.
    public let title: String
    /// An SF Symbol name.
    public let symbol: String
    /// How many items it holds; read by VoiceOver, not drawn.
    public let count: Int?
    /// What the category holds, in a plain line: the tooltip and the VoiceOver hint. Without it the title is the tooltip.
    public let help: String?

    public init(id: String, title: String, symbol: String, count: Int? = nil, help: String? = nil) {
        self.id = id
        self.title = title
        self.symbol = symbol
        self.count = count
        self.help = help
    }
}

/// A row of wide capsule buttons that narrows a list to one category, as Mail does above its message list (macOS 26):
/// the selected capsule is filled with the accent colour, the others sit in a quiet glass fill, and every capsule says
/// its name (ui-01). System Liquid Glass button styles, so Reduce Transparency and Increase Contrast are the system's.
/// Tab-like for VoiceOver ("Decisions, 3 of 6, selected"), and Left and Right Arrow move the selection while a capsule
/// has focus.
///
/// The bar fits the room it has and never runs off the pane's edge (stk-03): full-size capsules with symbol and name;
/// if they do not fit, smaller capsules; then the names without the symbols (the words are what explain, so they are
/// the last thing to go); and in a very narrow pane the capsules wrap onto another line.
public struct CategoryBar: View {
    private let items: [CategoryItem]
    @Binding private var selection: String

    @Environment(\.motionPolicy) private var motionPolicy
    @FocusState private var focus: String?
    /// The room the capsules have (the bar's width less its padding); nil until the bar has been laid out once.
    @State private var room: CGFloat?
    /// The one-line rows' natural widths, from `CategoryBarMeasure`: large with symbols, regular with symbols, regular
    /// names only. Nil until measured.
    @State private var rowWidths: [CGFloat?] = [nil, nil, nil]

    public init(_ items: [CategoryItem], selection: Binding<String>) {
        self.items = items
        _selection = selection
    }

    /// The first form whose one line fits the room (0 to 2), else 3: the wrapping capsules.
    ///
    /// The bar used to be a `ViewThatFits` over all four forms (pf-10b). It kept four copies of every capsule and, on
    /// each size pass, measured them again; a count changing during indexing redid that for every form, and AppKit's
    /// zero-width pass for the window's minimum size tried all four. Now one form is on screen, the three line widths
    /// come from a hidden copy that only changes when the names, symbols or selection do, and the bar's minimum width
    /// is zero, so the window's size passes measure one row.
    static func form(room: CGFloat?, rowWidths: [CGFloat?]) -> Int {
        guard let room else { return 0 }
        for (index, width) in rowWidths.enumerated() {
            guard let width else { return index }
            if width <= room { return index }
        }
        return rowWidths.count
    }

    public var body: some View {
        GlassEffectContainer(spacing: 8) {
            bar
                .padding(.horizontal, 2)
                .padding(.vertical, 2)
        }
        .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { room = $0 - 4 }
        .background(alignment: .topLeading) {
            CategoryBarMeasure(capsules: items.map { CategoryBarMeasure.Capsule(title: $0.title, symbol: $0.symbol, isSelected: $0.id == selection) }) {
                if rowWidths[$0] != $1 { rowWidths[$0] = $1 }
            }
            .equatable()
        }
        .onKeyPress(.leftArrow) { move(-1) }
        .onKeyPress(.rightArrow) { move(1) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ShellText.components("categorybar.a11y")))
    }

    @ViewBuilder private var bar: some View {
        switch Self.form(room: room, rowWidths: rowWidths) {
        case 0: row(.large, symbols: true)
        case 1: row(.regular, symbols: true)
        case 2: row(.regular, symbols: false)
        default: CategoryFlow(spacing: 8) { capsules(.regular, symbols: false) }
        }
    }

    /// One line of capsules at its natural width.
    private func row(_ size: ControlSize, symbols: Bool) -> some View {
        HStack(spacing: 8) { capsules(size, symbols: symbols) }
            .fixedSize(horizontal: true, vertical: false)
    }

    @ViewBuilder private func capsules(_ size: ControlSize, symbols: Bool) -> some View {
        ForEach(items) { item in capsule(item, size: size, symbols: symbols) }
    }

    private func capsule(_ item: CategoryItem, size: ControlSize, symbols: Bool) -> some View {
        let isSelected = item.id == selection
        return CategoryCapsule(title: item.title, symbol: item.symbol, size: size, symbols: symbols, isSelected: isSelected) {
            select(item.id)
        }
        .focused($focus, equals: item.id)
        .help(Text(verbatim: item.help.map { "\(item.title): \($0)" } ?? item.title))
        .accessibilityLabel(Text(verbatim: spoken(item)))
        .accessibilityHint(Text(verbatim: item.help ?? ""))
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
    }

    /// "Decisions, 3 of 6" (VoiceOver adds "selected" from the trait), with the item count when there is one.
    private func spoken(_ item: CategoryItem) -> String {
        let position = (items.firstIndex(of: item) ?? 0) + 1
        let place = String(localized: ShellText.components("categorybar.position \(item.title) \(position) \(items.count)"))
        guard let count = item.count else { return place }
        return place + ", " + String(localized: ShellText.components("categorybar.count \(count)"))
    }

    private func select(_ id: String) {
        guard id != selection else { return }
        if motionPolicy.reduces {
            selection = id
        } else {
            withAnimation(.snappy(duration: 0.2)) { selection = id }
        }
    }

    private func move(_ step: Int) -> KeyPress.Result {
        guard let current = focus ?? Optional(selection), let index = items.firstIndex(where: { $0.id == current }) else { return .ignored }
        let next = index + step
        guard items.indices.contains(next) else { return .handled }
        select(items[next].id)
        focus = items[next].id
        return .handled
    }
}

/// One capsule of the bar: the button, its label and its glass. Shared by the bar and its hidden measuring copy, so
/// both are exactly the same width.
private struct CategoryCapsule: View {
    let title: String
    let symbol: String
    let size: ControlSize
    let symbols: Bool
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            // Every capsule says its own name (as Mail's category bar and Finder's tabs do): an icon alone needs a tooltip
            // to be understood, and the person using Plumb cannot ask what it means. In a narrow pane the symbol goes first.
            if symbols {
                Label { Text(verbatim: title) } icon: { Image(systemName: symbol) }
                    .labelStyle(.titleAndIcon)
            } else {
                Text(verbatim: title).lineLimit(1)
            }
        }
        .buttonBorderShape(.capsule)
        .controlSize(size)
        .modifier(CapsuleStyle(isSelected: isSelected))
    }
}

/// The bar's three one-line forms, hidden, each at its natural width, reported to the bar so it can pick the first that
/// fits. Equatable on what changes a width (names, symbols, selection), so a count changing does not measure it again.
private struct CategoryBarMeasure: View, Equatable {
    struct Capsule: Equatable, Sendable {
        let title: String
        let symbol: String
        let isSelected: Bool
    }

    let capsules: [Capsule]
    let report: (Int, CGFloat) -> Void

    nonisolated static func == (lhs: Self, rhs: Self) -> Bool { lhs.capsules == rhs.capsules }

    var body: some View {
        ZStack(alignment: .topLeading) {
            form(0, .large, symbols: true)
            form(1, .regular, symbols: true)
            form(2, .regular, symbols: false)
        }
        .hidden()
        .disabled(true)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    private func form(_ index: Int, _ size: ControlSize, symbols: Bool) -> some View {
        HStack(spacing: 8) {
            ForEach(capsules.indices, id: \.self) { i in
                let capsule = capsules[i]
                CategoryCapsule(title: capsule.title, symbol: capsule.symbol, size: size, symbols: symbols, isSelected: capsule.isSelected) {}
            }
        }
        .fixedSize()
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { report(index, $0) }
    }
}

/// Lays capsules out left to right and starts a new line when the next one would cross the right edge, as words wrap.
/// The category bar's last resort in a very narrow pane, so no capsule is ever cut off.
struct CategoryFlow: Layout {
    var spacing: CGFloat = 8

    /// Where each capsule goes, in order. A capsule wider than the whole width gets a line of its own.
    static func frames(sizes: [CGSize], width: CGFloat, spacing: CGFloat) -> [CGRect] {
        var frames: [CGRect] = []
        var x: CGFloat = 0
        var y: CGFloat = 0
        var lineHeight: CGFloat = 0
        for size in sizes {
            if x > 0, x + size.width > width {
                x = 0
                y += lineHeight + spacing
                lineHeight = 0
            }
            frames.append(CGRect(origin: CGPoint(x: x, y: y), size: size))
            x += size.width + spacing
            lineHeight = max(lineHeight, size.height)
        }
        return frames
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let frames = Self.frames(sizes: subviews.map { $0.sizeThatFits(.unspecified) }, width: proposal.width ?? .infinity, spacing: spacing)
        let used = frames.map(\.maxX).max() ?? 0
        return CGSize(width: min(proposal.width ?? used, used), height: frames.map(\.maxY).max() ?? 0)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let frames = Self.frames(sizes: subviews.map { $0.sizeThatFits(.unspecified) }, width: bounds.width, spacing: spacing)
        for (subview, frame) in zip(subviews, frames) {
            subview.place(
                at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY),
                proposal: ProposedViewSize(width: min(frame.width, bounds.width), height: frame.height))
        }
    }
}

private struct CapsuleStyle: ViewModifier {
    let isSelected: Bool

    func body(content: Content) -> some View {
        if isSelected {
            content.buttonStyle(.glassProminent)
        } else {
            content.buttonStyle(.glass)
        }
    }
}

/// A list screen's large title with a one-line subtitle (counts), and room at the trailing edge for the filter and
/// "more" buttons, as above Mail's message list.
public struct ListHeader<Trailing: View>: View {
    private let title: Text
    private let subtitle: Text?
    private let trailing: Trailing

    public init(title: Text, subtitle: Text? = nil, @ViewBuilder trailing: () -> Trailing) {
        self.title = title
        self.subtitle = subtitle
        self.trailing = trailing()
    }

    /// Title and buttons on one line when they fit; in a narrow pane the buttons move under the title (and wrap if even
    /// that is too narrow), so neither the page's name nor a button's word is ever cut to "..." (stk-03).
    ///
    /// One `ListHeaderLayout` arranges both ways from a single copy of each part (pf-10b). It used to be a
    /// `ViewThatFits` over two copies of the header, each with its own mark key, and measuring those nested candidates
    /// on every size pass of the window took over a second of main-thread time per pass on a list page.
    public var body: some View {
        ListHeaderLayout {
            heading.layoutValue(key: ListHeaderPart.self, value: .heading)
            // The unused space beside the title: "What the marks mean" (ui-02), nothing when hidden or no marks. It
            // shortens itself to the room left, so it never decides whether the buttons fit beside the title.
            MarkKeyBar().frame(minWidth: 0, idealWidth: 0, maxWidth: .infinity, alignment: .trailing)
                .layoutValue(key: ListHeaderPart.self, value: .markKey)
            buttons(CategoryFlow(spacing: 8) { trailing }).layoutValue(key: ListHeaderPart.self, value: .buttons)
        }
    }

    private var heading: some View {
        VStack(alignment: .leading, spacing: 2) {
            title.font(.largeTitle.bold()).lineLimit(1)
            if let subtitle {
                subtitle.font(.subheadline).foregroundStyle(.secondary).lineLimit(1).contentTransition(.numericText())
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }

    /// Text beside each icon: "Filter", "View options", "Sort by". Each also keeps its tooltip and VoiceOver label.
    private func buttons(_ content: some View) -> some View {
        content
            .buttonStyle(.bordered)
            .buttonBorderShape(.capsule)
            .labelStyle(.titleAndIcon)
    }
}

public extension ListHeader where Trailing == EmptyView {
    init(title: Text, subtitle: Text? = nil) {
        self.init(title: title, subtitle: subtitle) { EmptyView() }
    }
}

/// Which part of a `ListHeader` a subview is, for `ListHeaderLayout`.
enum ListHeaderPart: LayoutValueKey {
    case heading, markKey, buttons
    static let defaultValue = ListHeaderPart.buttons
}

/// A `ListHeader`'s arrangement. On one line: the title at its natural width, then the mark key in the room left,
/// then the buttons on one line at the trailing edge, centred vertically, 12 pt apart with at least 12 pt of space
/// after the title (as `HStack(spacing: 12) { title; Spacer(minLength: 12); key; buttons }`). When that line is wider
/// than the room: title, buttons (wrapping) and key stacked at the leading edge, 10 pt apart. A width of nil asks for
/// the one-line size, as `ViewThatFits` did for its first choice.
///
/// Each part is measured once per proposal, and the title and buttons only at their natural size to decide.
struct ListHeaderLayout: Layout {
    static let gap: CGFloat = 12
    static let lineSpacing: CGFloat = 10

    /// The one-line width before the mark key takes any room: every part's natural width, the gaps between the parts
    /// and the space after the title. The mark key's natural width is zero: it only fills what is left.
    static func oneLineWidth(heading: CGFloat, buttons: CGFloat?, hasMarkKey: Bool) -> CGFloat {
        let parts = 1 + (hasMarkKey ? 1 : 0) + (buttons == nil ? 0 : 1)
        // The title's trailing space is one more part: a gap either side of it, at least `gap` wide.
        return heading + (buttons ?? 0) + gap + CGFloat(parts) * gap
    }

    /// Whether the parts fit on one line in `width` (nil: as much room as they like).
    static func fitsOneLine(width: CGFloat?, heading: CGFloat, buttons: CGFloat?, hasMarkKey: Bool) -> Bool {
        guard let width else { return true }
        return oneLineWidth(heading: heading, buttons: buttons, hasMarkKey: hasMarkKey) <= width
    }

    private struct Parts {
        var heading: LayoutSubview?
        var markKey: LayoutSubview?
        var buttons: LayoutSubview?

        init(_ subviews: Subviews) {
            for subview in subviews {
                switch subview[ListHeaderPart.self] {
                case .heading: heading = subview
                case .markKey: markKey = subview
                case .buttons: buttons = subview
                }
            }
        }

        /// In stacked order: title, buttons, key.
        var stacked: [LayoutSubview] { [heading, buttons, markKey].compactMap { $0 } }
    }

    private struct Arrangement {
        var size: CGSize
        /// Each part's origin and size, relative to the header's top leading corner.
        var frames: [(LayoutSubview, CGRect)]
    }

    private func arrange(_ proposal: ProposedViewSize, _ subviews: Subviews) -> Arrangement {
        let parts = Parts(subviews)
        let headingSize = parts.heading?.sizeThatFits(.unspecified) ?? .zero
        let buttonsSize = parts.buttons?.sizeThatFits(.unspecified)
        let oneLine = Self.fitsOneLine(
            width: proposal.width, heading: headingSize.width, buttons: buttonsSize?.width, hasMarkKey: parts.markKey != nil
        )
        return oneLine ? arrangeOnOneLine(proposal, parts, headingSize, buttonsSize) : arrangeStacked(proposal, parts)
    }

    private func arrangeOnOneLine(_ proposal: ProposedViewSize, _ parts: Parts, _ headingSize: CGSize, _ buttonsSize: CGSize?) -> Arrangement {
        let natural = Self.oneLineWidth(heading: headingSize.width, buttons: buttonsSize?.width, hasMarkKey: parts.markKey != nil)
        let width = max(proposal.width ?? natural, natural)
        var sized: [(LayoutSubview, CGSize)] = []
        if let heading = parts.heading { sized.append((heading, headingSize)) }
        var keyX: CGFloat?
        if let markKey = parts.markKey {
            let room = max(0, width - natural)
            sized.append((markKey, markKey.sizeThatFits(ProposedViewSize(width: room, height: proposal.height))))
            keyX = headingSize.width + 3 * Self.gap
        }
        if let buttons = parts.buttons, let buttonsSize { sized.append((buttons, buttonsSize)) }
        let height = sized.map { $0.1.height }.max() ?? 0
        var frames: [(LayoutSubview, CGRect)] = []
        for (subview, size) in sized {
            let x: CGFloat = switch subview[ListHeaderPart.self] {
            case .heading: 0
            case .markKey: keyX ?? 0
            case .buttons: width - size.width
            }
            frames.append((subview, CGRect(x: x, y: (height - size.height) / 2, width: size.width, height: size.height)))
        }
        return Arrangement(size: CGSize(width: width, height: height), frames: frames)
    }

    private func arrangeStacked(_ proposal: ProposedViewSize, _ parts: Parts) -> Arrangement {
        let across = ProposedViewSize(width: proposal.width, height: nil)
        var y: CGFloat = 0
        var width: CGFloat = 0
        var frames: [(LayoutSubview, CGRect)] = []
        for subview in parts.stacked {
            let size = subview.sizeThatFits(across)
            if !frames.isEmpty { y += Self.lineSpacing }
            frames.append((subview, CGRect(origin: CGPoint(x: 0, y: y), size: size)))
            y += size.height
            width = max(width, size.width)
        }
        return Arrangement(size: CGSize(width: width, height: y), frames: frames)
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        arrange(proposal, subviews).size
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let arrangement = arrange(ProposedViewSize(width: bounds.width, height: proposal.height), subviews)
        for (subview, frame) in arrangement.frames {
            subview.place(
                at: CGPoint(x: bounds.minX + frame.minX, y: bounds.minY + frame.minY),
                proposal: ProposedViewSize(frame.size)
            )
        }
    }
}
