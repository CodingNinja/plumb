import PlumbClient
import PlumbDesign
import SwiftUI

/// The words of the Ideas overview that no shared table has (`Resources/Ideas.xcstrings`; the English is the fallback of a
/// catalog that was not compiled).
enum IdeasText {
    static func string(_ key: String, _ english: String) -> String {
        Bundle.module.localizedString(forKey: key, value: english, table: "Ideas")
    }
}

/// The Ideas overview: every idea as a card across the whole window, in groups (status, system or where it came from),
/// what is worth a second look first. Click, Return or VoiceOver's default action opens the idea (the card becomes its
/// page and the other ideas slim down to a narrow column, `DrillContainer`); the arrow keys move between cards. The
/// overview stays in the tree while an idea is open, so Back returns to the same place and the idea that was open has
/// the keyboard.
struct IdeasGalleryView<Menu: View>: View {
    let groups: [KnowledgeGroup<IdeaRow>]
    let cards: [Int: IdeaCardContent]
    let register: WordRegister
    @Binding var selection: Int?
    /// The group's heading help (what the status means); empty when there is none.
    let groupHelp: (String) -> String
    /// The context menu of a card (the same commands as the old list's row).
    @ViewBuilder let menu: (IdeaRow) -> Menu
    /// Opens an idea (click, Return, VoiceOver's default action).
    let open: (ListEntry<IdeaRow>) -> Void
    /// Opens the idea's source (⌘Return, ⌥Return) in the given place.
    let openSource: (IdeaRow, DocumentOpening.Placement) -> Void
    /// Where the scroll position is kept while an idea is open.
    var memory: DrillReturnMemory?
    /// The card to bring into view and give the keyboard when Back returns (the idea that was open, or the one picked last).
    var reveal: DrillReveal?
    /// A hidden label for VoiceOver: "Ideas".
    var label: String

    @FocusState private var focus: Int?
    @State private var columns = 2
    @State private var position: Int?

    private static var spacing: CGFloat { DS.Space.l }
    private static var minimumWidth: CGFloat { 280 }

    private var grid: [GridItem] {
        [GridItem(.adaptive(minimum: Self.minimumWidth, maximum: 460), spacing: Self.spacing, alignment: .top)]
    }

    private var flat: [ListEntry<IdeaRow>] { groups.flatMap(\.entries) }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: Self.spacing, pinnedViews: []) {
                    ForEach(groups) { group in
                        VStack(alignment: .leading, spacing: DS.Space.s) {
                            header(group)
                            LazyVGrid(columns: grid, alignment: .leading, spacing: Self.spacing) {
                                ForEach(group.entries) { entry in card(entry) }
                            }
                            .scrollTargetLayout()
                        }
                    }
                }
                .padding(Self.spacing)
            }
            .scrollPosition(id: $position, anchor: .top)
            .background(Color.ds.bgContent)
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width in
                columns = max(1, Int((width - Self.spacing) / (Self.minimumWidth + Self.spacing)))
            }
            .onKeyPress(keys: [.leftArrow, .rightArrow, .upArrow, .downArrow], phases: [.down, .repeat]) { press in
                guard press.modifiers.isDisjoint(with: [.command, .option, .control]) else { return .ignored }
                move(press.key, proxy)
                return .handled
            }
            .onKeyPress(.return, phases: .down) { press in
                guard let id = focus ?? selection, let entry = flat.first(where: { $0.id == id }) else { return .ignored }
                if press.modifiers.contains(.command) {
                    openSource(entry.row, .init(.newTab, inBackground: false))
                } else if press.modifiers.contains(.option) {
                    openSource(entry.row, .init(.newWindow))
                } else {
                    open(entry)
                }
                return .handled
            }
            .onChange(of: focus) { _, id in
                if let id, selection != id { selection = id }
            }
            .onChange(of: position) { _, id in memory?.overviewAnchor = id.flatMap { id in flat.first { $0.id == id }?.row.key } }
            .onChange(of: reveal) { _, reveal in
                // Back from an idea: bring its card into view with no animation, and give it the keyboard.
                guard let reveal, let entry = flat.first(where: { $0.row.key == reveal.key }) else { return }
                var transaction = Transaction()
                transaction.disablesAnimations = true
                withTransaction(transaction) { proxy.scrollTo(entry.id, anchor: .center) }
                selection = entry.id
                focus = entry.id
            }
            .task {
                // Back after a relaunch returns to the card that was open.
                guard let key = memory?.overviewAnchor, let entry = flat.first(where: { $0.row.key == key }) else { return }
                var transaction = Transaction()
                transaction.disablesAnimations = true
                withTransaction(transaction) { proxy.scrollTo(entry.id, anchor: .top) }
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(verbatim: label))
        }
    }

    private func header(_ group: KnowledgeGroup<IdeaRow>) -> some View {
        HStack(spacing: DS.Space.s) {
            Text(verbatim: group.title).font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelSecondary)
            Text(group.entries.count, format: .number).monospacedDigit().font(Font.ds.sectionLabel).foregroundStyle(Color.ds.labelTertiary)
            Spacer(minLength: 0)
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
        .help(groupHelp(group.id))
    }

    private func card(_ entry: ListEntry<IdeaRow>) -> some View {
        IdeaCard(
            key: entry.row.key, card: cards[entry.id] ?? IdeaCardContent.make(entry.row, register: register), register: register,
            isSelected: selection == entry.id && focus != entry.id
        )
        .focusable()
        .focused($focus, equals: entry.id)
        .onTapGesture { choose(entry) }
        .contextMenu { menu(entry.row) }
        .id(entry.id)
        .accessibilityAction(.default) { choose(entry) }
    }

    /// Goes into the idea: its page takes the window.
    private func choose(_ entry: ListEntry<IdeaRow>) {
        selection = entry.id
        focus = entry.id
        open(entry)
    }

    /// Arrow keys: left and right go to the neighbour; up and down go one row of cards, across groups.
    private func move(_ key: KeyEquivalent, _ proxy: ScrollViewProxy) {
        guard let current = focus ?? selection,
              let g = groups.firstIndex(where: { $0.entries.contains { $0.id == current } }),
              let i = groups[g].entries.firstIndex(where: { $0.id == current })
        else {
            if let first = flat.first { go(first.id, proxy) }
            return
        }
        let count = groups[g].entries.count
        let column = i % columns
        var target: ListEntry<IdeaRow>?
        switch key {
        case .leftArrow: target = i > 0 ? groups[g].entries[i - 1] : (g > 0 ? groups[g - 1].entries.last : nil)
        case .rightArrow: target = i + 1 < count ? groups[g].entries[i + 1] : (g + 1 < groups.count ? groups[g + 1].entries.first : nil)
        case .upArrow:
            if i - columns >= 0 {
                target = groups[g].entries[i - columns]
            } else if g > 0 {
                let above = groups[g - 1].entries
                let lastRowStart = ((above.count - 1) / columns) * columns
                target = above[min(above.count - 1, lastRowStart + column)]
            }
        default:
            if i + columns < count {
                target = groups[g].entries[i + columns]
            } else if i / columns < (count - 1) / columns {
                target = groups[g].entries.last
            } else if g + 1 < groups.count {
                let below = groups[g + 1].entries
                target = below[min(below.count - 1, column)]
            }
        }
        if let target { go(target.id, proxy) }
    }

    private func go(_ id: Int, _ proxy: ScrollViewProxy) {
        selection = id
        focus = id
        proxy.scrollTo(id)
    }
}
