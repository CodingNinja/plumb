import PlumbClient
import PlumbDesign
import SwiftUI

/// The Decisions overview: every decision as a full-width card, in the groups the person chose (by system, status, source
/// or year). Click or Return goes into a decision (Space stays Quick Look, as in Finder; its card becomes its page, and the others slim down to the narrow
/// column); the arrow keys move between cards. Back returns to the card that was open, or the one last picked in the
/// column (`reveal`). The overview stays in the tree while a decision is open, so it keeps its scroll position.
/// Replaced decisions can sit stacked behind the decision that replaced them (`DecisionStacks`); a stack's button spreads
/// it out in place, and the arrow keys move only between the cards that show.
struct DecisionsOverview<Menu: View>: View {
    let groups: [DecisionStackGroup]
    let cards: [Int: DecisionCardContent]
    let register: WordRegister
    /// The card that is selected (focused, or last opened).
    @Binding var selection: Int?
    /// The card to scroll into view and give the keyboard when the overview comes back.
    let reveal: DrillReveal?
    /// Goes into a decision (click, Return, VoiceOver's default action).
    let open: (ListEntry<DecisionRow>) -> Void
    @ViewBuilder let menu: (ListEntry<DecisionRow>) -> Menu

    @FocusState private var focus: Int?
    @State private var columns = 2
    /// The stacks spread out by their own button (by the id of their top card).
    @State private var expanded: Set<Int> = []

    private static var spacing: CGFloat { DS.Space.l }
    private static var minimumWidth: CGFloat { 300 }

    private var grid: [GridItem] {
        [GridItem(.adaptive(minimum: Self.minimumWidth, maximum: 480), spacing: Self.spacing, alignment: .top)]
    }

    /// The first card of each decision key is the one that flies; a second card with the same key (two documents state the
    /// same decision) sits still, so the flight has one source per key.
    private var flyingIDs: Set<Int> {
        var seen = Set<String>()
        var ids = Set<Int>()
        for entry in visible.lazy.flatMap({ $0 }).map(\.entry) where seen.insert(entry.row.key).inserted { ids.insert(entry.id) }
        return ids
    }

    /// One card that shows: a stack's top (with how many are behind it), or a replaced decision of a spread-out stack.
    struct Shown: Identifiable {
        let entry: ListEntry<DecisionRow>
        /// How many replaced decisions are behind it; 0 for a card with none, or one inside a spread-out stack.
        let behind: Int
        let expanded: Bool
        var id: Int { entry.id }
    }

    /// The cards that show, group by group.
    private var visible: [[Shown]] {
        groups.map { group in
            group.stacks.flatMap { stack -> [Shown] in
                let open = expanded.contains(stack.id)
                let top = Shown(entry: stack.top, behind: stack.under.count, expanded: open)
                return open ? [top] + stack.under.map { Shown(entry: $0, behind: 0, expanded: false) } : [top]
            }
        }
    }

    private var allEntries: some Sequence<ListEntry<DecisionRow>> {
        groups.lazy.flatMap(\.stacks).flatMap { [$0.top] + $0.under }
    }

    var body: some View {
        let flying = flyingIDs
        let shown = visible
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: DS.Space.xl) {
                    ForEach(Array(groups.enumerated()), id: \.element.id) { index, group in
                        VStack(alignment: .leading, spacing: DS.Space.m) {
                            header(group)
                            LazyVGrid(columns: grid, alignment: .leading, spacing: Self.spacing) {
                                ForEach(shown[index]) { item in card(item, flying: flying.contains(item.id)) }
                            }
                        }
                    }
                }
                .padding(Self.spacing)
            }
            .background(Color.ds.bgContent)
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width in
                columns = Self.columnCount(width: width)
            }
            .onKeyPress(keys: [.leftArrow, .rightArrow, .upArrow, .downArrow], phases: [.down, .repeat]) { press in
                guard press.modifiers.isDisjoint(with: [.command, .option, .control]) else { return .ignored }
                let ids = visible.map { $0.map(\.id) }
                guard let current = focus ?? selection, ids.joined().contains(current) else {
                    if let first = ids.joined().first { move(to: first, proxy) }
                    return .handled
                }
                let step: Step = switch press.key {
                case .leftArrow: .left
                case .rightArrow: .right
                case .upArrow: .up
                default: .down
                }
                if let target = Self.neighbour(of: current, step: step, in: ids, columns: columns) { move(to: target, proxy) }
                return .handled
            }
            .onKeyPress(keys: [.return], phases: .down) { press in
                guard press.modifiers.isDisjoint(with: [.command, .option]) else { return .ignored }
                guard let id = focus ?? selection, let entry = entry(id) else { return .ignored }
                open(entry)
                return .handled
            }
            .onChange(of: focus) { _, id in
                if let id, selection != id { selection = id }
            }
            .onChange(of: reveal) { _, reveal in
                // Back: the card that was open (or last picked in the column) comes into view and has the keyboard again.
                guard let reveal, let entry = allEntries.first(where: { $0.row.key == reveal.key }) else { return }
                // A replaced decision opened from its page's "Replaces" comes back with its stack spread out, so it shows.
                if let stack = groups.lazy.flatMap(\.stacks).first(where: { $0.under.contains(entry) }) { expanded.insert(stack.id) }
                selection = entry.id
                proxy.scrollTo(entry.id, anchor: .center)
                focus = entry.id
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(PageNames.title(of: .decisions, register: register)))
        }
    }

    private func header(_ group: DecisionStackGroup) -> some View {
        HStack(spacing: DS.Space.s) {
            Text(verbatim: group.title).font(Font.ds.bodyEmph).foregroundStyle(Color.ds.labelPrimary)
            Text(group.count, format: .number).monospacedDigit().foregroundStyle(Color.ds.labelSecondary)
            if group.stackedCount > 0 {
                Text(verbatim: "· " + DecisionStackWords.stacked(group.stackedCount)).foregroundStyle(Color.ds.labelSecondary)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
        .help(group.id == DecisionsViewState.possibleID
            ? KnowledgeText.w("word.group.possibleDecisions.help", "Suggested by on-device AI from the text of your documents. Nobody has confirmed them.") : "")
    }

    @ViewBuilder private func card(_ item: Shown, flying: Bool) -> some View {
        let entry = item.entry
        let content = cards[entry.id] ?? DecisionCardContent.make(entry.row, register: register)
        DecisionStackCard(
            card: content, isSelected: selection == entry.id && focus != entry.id, flightKey: flying ? entry.row.key : nil,
            behind: item.behind, expanded: item.expanded
        ) {
            if expanded.contains(entry.id) { expanded.remove(entry.id) } else { expanded.insert(entry.id) }
        }
            .focusable()
            .focused($focus, equals: entry.id)
            .onTapGesture { choose(entry) }
            .contextMenu { menu(entry) }
            .id(entry.id)
            .accessibilityAction(.default) { choose(entry) }
    }

    private func entry(_ id: Int) -> ListEntry<DecisionRow>? {
        allEntries.first { $0.id == id }
    }

    private func choose(_ entry: ListEntry<DecisionRow>) {
        selection = entry.id
        focus = entry.id
        open(entry)
    }

    private func move(to id: Int, _ proxy: ScrollViewProxy) {
        selection = id
        focus = id
        proxy.scrollTo(id)
    }

    // MARK: Arrow keys

    enum Step { case left, right, up, down }

    /// How many cards fit across `width` (the adaptive grid's own count, so Up and Down land on the card above or below).
    static func columnCount(width: CGFloat) -> Int {
        max(1, Int((width - 2 * spacing + spacing) / (minimumWidth + spacing)))
    }

    /// The card an arrow key moves to. Left and Right walk the cards in order, across groups. Up and Down keep the column
    /// inside a group, and at a group's edge move to the same column of the next (or previous) group. Nil at the ends.
    static func neighbour(of id: Int, step: Step, in groups: [[Int]], columns: Int) -> Int? {
        let flat = Array(groups.joined())
        guard let index = flat.firstIndex(of: id) else { return nil }
        switch step {
        case .left: return index > 0 ? flat[index - 1] : nil
        case .right: return index + 1 < flat.count ? flat[index + 1] : nil
        case .up, .down:
            guard let g = groups.firstIndex(where: { $0.contains(id) }), let i = groups[g].firstIndex(of: id) else { return nil }
            let column = i % columns
            let target = step == .down ? i + columns : i - columns
            if groups[g].indices.contains(target) { return groups[g][target] }
            if step == .down {
                guard let next = groups[(g + 1)...].first(where: { !$0.isEmpty }) else { return nil }
                return next[min(column, next.count - 1)]
            }
            guard let previous = groups[..<g].last(where: { !$0.isEmpty }) else { return nil }
            let lastRow = (previous.count - 1) / columns * columns
            return previous[min(lastRow + column, previous.count - 1)]
        }
    }
}
