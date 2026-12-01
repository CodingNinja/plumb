import PlumbDesign
import SwiftUI

/// The Gallery view of Systems: one card per system in an adaptive grid. Click or Return goes into the system (the card
/// becomes its page and the other systems slim down to a narrow column on the left, `DrillContainer`); the arrow keys
/// move between cards; the cards follow the Sort By order (what needs a look comes first by default). The gallery stays
/// in the tree while a system is open, so Back returns to the same place and the card that was open has the keyboard.
struct SystemsGalleryView<Menu: View, Anchor: View>: View {
    @Environment(\.wordRegister) private var register
    let cards: [SystemCardContent]
    @Binding var selection: Int?
    /// The context menu of a card (the same commands as a row of the list).
    @ViewBuilder let menu: (Int) -> Menu
    /// Goes into a system (click, Return, VoiceOver's default action).
    let open: (Int) -> Void
    /// The icon beside a card's name.
    let icon: (SystemCardContent) -> String
    /// A hidden view behind a card for the Change Icon popover to point at.
    @ViewBuilder let anchor: (SystemCardContent) -> Anchor
    /// Where the scroll position is kept while a system is open.
    var memory: DrillReturnMemory?
    /// The card to bring into view and give the keyboard when Back returns (the system that was open, or the one picked last).
    var reveal: DrillReveal?

    @FocusState private var focus: Int?
    @State private var columns = 2
    @State private var position: Int?

    init(
        cards: [SystemCardContent], selection: Binding<Int?>, icon: @escaping (SystemCardContent) -> String,
        memory: DrillReturnMemory? = nil, reveal: DrillReveal? = nil, open: @escaping (Int) -> Void,
        @ViewBuilder menu: @escaping (Int) -> Menu, @ViewBuilder anchor: @escaping (SystemCardContent) -> Anchor
    ) {
        self.cards = cards
        _selection = selection
        self.icon = icon
        self.memory = memory
        self.reveal = reveal
        self.open = open
        self.menu = menu
        self.anchor = anchor
        _position = State(initialValue: memory?.overviewAnchor.flatMap { key in cards.first { $0.key == key }?.id })
    }

    private static var spacing: CGFloat { DS.Space.l }
    private static var minimumWidth: CGFloat { 220 }

    private var grid: [GridItem] {
        [GridItem(.adaptive(minimum: Self.minimumWidth, maximum: 340), spacing: Self.spacing, alignment: .top)]
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVGrid(columns: grid, alignment: .leading, spacing: Self.spacing) {
                    ForEach(cards) { card in
                        SystemCard(card: card, isSelected: selection == card.id && focus != card.id, icon: icon(card))
                            .background { anchor(card) }
                            .focusable()
                            .focused($focus, equals: card.id)
                            .onTapGesture { choose(card.id) }
                            .contextMenu { menu(card.id) }
                            .help(card.foldersHelp)
                            .id(card.id)
                            .accessibilityAction(.default) { choose(card.id) }
                    }
                }
                .scrollTargetLayout()
                .padding(Self.spacing)
            }
            .scrollPosition(id: $position, anchor: .top)
            .background(Color.ds.bgContent)
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width in
                columns = max(1, Int((width - 2 * Self.spacing + Self.spacing) / (Self.minimumWidth + Self.spacing)))
            }
            .onKeyPress(keys: [.leftArrow, .rightArrow, .upArrow, .downArrow], phases: [.down, .repeat]) { press in
                guard press.modifiers.isDisjoint(with: [.command, .option, .control]) else { return .ignored }
                guard let current = focus ?? selection, let index = cards.firstIndex(where: { $0.id == current }) else {
                    if let first = cards.first { move(to: first.id, proxy) }
                    return .handled
                }
                let target: Int = switch press.key {
                case .leftArrow: index - 1
                case .rightArrow: index + 1
                case .upArrow: index - columns
                default: index + columns
                }
                if cards.indices.contains(target) { move(to: cards[target].id, proxy) }
                return .handled
            }
            .onKeyPress(.return, phases: .down) { _ in
                guard let id = focus ?? selection else { return .ignored }
                choose(id)
                return .handled
            }
            .onChange(of: focus) { _, id in
                if let id, selection != id { selection = id }
            }
            .onChange(of: position) { _, id in memory?.overviewAnchor = id.flatMap { id in cards.first { $0.id == id }?.key } }
            .onChange(of: reveal) { _, reveal in
                // Back from a system: bring its card into view with no animation, and give it the keyboard.
                guard let reveal, let card = cards.first(where: { $0.key == reveal.key }) else { return }
                var transaction = Transaction()
                transaction.disablesAnimations = true
                withTransaction(transaction) { proxy.scrollTo(card.id, anchor: .center) }
                selection = card.id
                focus = card.id
            }
            .accessibilityElement(children: .contain)
            .accessibilityLabel(Text(PageNames.title(of: .systems, register: register)))
        }
    }

    /// Goes into the system: its page takes the window.
    private func choose(_ id: Int) {
        selection = id
        focus = id
        open(id)
    }

    private func move(to id: Int, _ proxy: ScrollViewProxy) {
        selection = id
        focus = id
        proxy.scrollTo(id)
    }
}

/// The Map view until the dependency data exists: one calm note, no fake picture (design/ideas.systems-redesign.md).
struct SystemsMapNotBuilt: View {
    @Environment(\.wordRegister) private var register
    var body: some View {
        ContentUnavailableView {
            Label { Text(SystemsGalleryText.resource("systems.map.title")) } icon: { Image(systemName: SystemsViewMode.map.symbolName) }
        } description: {
            Text(SystemsGalleryText.resource(register == .plain ? "systems.plain.map.message" : "systems.map.message"))
        }
        .symbolRenderingMode(.hierarchical)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.ds.bgContent)
        .help(Text(SystemsGalleryText.resource(register == .plain ? "systems.plain.map.help" : "systems.map.help")))
    }
}
